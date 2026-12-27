package auth

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

func PrivateHTTPEnabled() bool {
	return os.Getenv("HERMES_PRIVATE_HTTP") == "1"
}

// PrivateNetworkIP reports whether an address belongs to a home network or a
// Tailscale network.
func PrivateNetworkIP(value string) bool {
	ip := net.ParseIP(value)
	if ip == nil {
		return false
	}

	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}

	// Tailscale IPv4 address range: 100.64.0.0/10.
	_, network, _ := net.ParseCIDR("100.64.0.0/10")
	return network.Contains(ip)
}

func PrivateHTTPOrigins() (map[string]struct{}, error) {
	if os.Getenv("HERMES_DEV_HTTP") == "1" {
		return nil, fmt.Errorf(
			"private HTTP and development HTTP cannot be combined",
		)
	}

	primary := strings.TrimSpace(
		os.Getenv("HERMES_PUBLIC_ORIGIN"),
	)

	if primary == "" {
		return nil, fmt.Errorf(
			"private HTTP requires an explicit public origin",
		)
	}

	values := []string{primary}

	if extra := os.Getenv("HERMES_HTTP_ORIGINS"); extra != "" {
		values = append(values, strings.Split(extra, ",")...)
	}

	if len(values) > 8 {
		return nil, fmt.Errorf("too many HTTP origins")
	}

	result := make(map[string]struct{})

	for _, value := range values {
		value = strings.TrimRight(strings.TrimSpace(value), "/")

		u, err := url.Parse(value)

		if err != nil || u.Scheme != "http" ||
			u.Host == "" || u.Path != "" ||
			u.RawQuery != "" || u.ForceQuery ||
			u.Fragment != "" || u.User != nil ||
			u.Opaque != "" ||
			strings.HasSuffix(u.Host, ":") ||
			!PrivateNetworkIP(u.Hostname()) {

			return nil, fmt.Errorf(
				"private HTTP requires explicit private IP origins",
			)
		}

		result[value] = struct{}{}
	}

	return result, nil
}

func GuardPrivateHTTP(
	next http.Handler,
	origins map[string]struct{},
) http.Handler {
	hosts := make(map[string]struct{})

	for origin := range origins {
		u, err := url.Parse(origin)
		if err == nil {
			hosts[u.Host] = struct{}{}
		}
	}

	return http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		peer, _, err := net.SplitHostPort(r.RemoteAddr)

		_, allowedHost := hosts[r.Host]

		if err != nil ||
			!PrivateNetworkIP(peer) ||
			!allowedHost {

			http.Error(w, "Private network access required", 403)
			return
		}

		next.ServeHTTP(w, r)
	})
}
