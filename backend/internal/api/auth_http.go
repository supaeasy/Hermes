package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"hermes/internal/auth"
)

type identityKey struct{}

func userID(r *http.Request) string {
	u, _ := r.Context().Value(identityKey{}).(auth.Identity)
	return u.ID
}
func identity(r *http.Request) auth.Identity {
	u, _ := r.Context().Value(identityKey{}).(auth.Identity)
	return u
}

type authHTTP struct {
	origins  map[string]struct{}
	db       *sql.DB
	secure   bool
	cookie   string
	mu       sync.Mutex
	attempts map[string][]time.Time
	dummy    string

	// adminHomeOnly leaves administrators only the rights of a reader
	// outside the home network.
	adminHomeOnly bool
}

// client returns the address of the browser and whether it is in the home
// network. HTTPS always ends at a reverse proxy, whose own entry is the last
// in X-Forwarded-For. Earlier entries come from the browser and prove nothing.
func (h *authHTTP) client(r *http.Request) (address string, home bool) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)

	if !h.secure {
		return host, auth.PrivateNetworkIP(host)
	}

	if !auth.PrivateNetworkIP(host) {
		return host, false
	}

	entries := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	ip := net.ParseIP(strings.TrimSpace(entries[len(entries)-1]))

	if ip == nil {
		return host, false
	}

	return ip.String(), auth.PrivateNetworkIP(ip.String())
}

// restricted reports whether an administrator is outside the home network.
// Tailscale Serve is open to invited guests, so it counts as outside. It sets the
// header itself, and a visitor who adds one only loses rights.
func (h *authHTTP) restricted(r *http.Request, role string) bool {
	if !h.adminHomeOnly || role != "admin" {
		return false
	}

	_, home := h.client(r)

	return !home || r.Header.Get("Tailscale-User-Login") != ""
}

// Register exposes public authentication routes and a deny-by-default private API.
func (a *API) Register(mux *http.ServeMux) {
	private := http.NewServeMux()
	a.registerPrivate(private)
	configured := os.Getenv("HERMES_PUBLIC_ORIGIN")
	if configured == "" {
		configured = "https://localhost"
	}
	secure := os.Getenv("HERMES_DEV_HTTP") != "1" && !auth.PrivateHTTPEnabled()
	valid := true
	origins := make(map[string]struct{})
	for _, origin := range strings.Split(configured, ",") {
		origin = strings.TrimRight(strings.TrimSpace(origin), "/")
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || !((secure && u.Scheme == "https") || (!secure && u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()))) {
			valid = false
			break
		}
		origins[origin] = struct{}{}
	}
	if auth.PrivateHTTPEnabled() {
		var privateErr error
		origins, privateErr = auth.PrivateHTTPOrigins()
		valid = privateErr == nil
	}
	if !valid {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			writeError(w, 503, "Invalid authentication configuration")
		})
		return
	}
	h := &authHTTP{db: a.db, origins: origins, secure: secure, cookie: "__Host-hermes", attempts: make(map[string][]time.Time)}
	h.adminHomeOnly = os.Getenv("HERMES_ADMIN_HOME_ONLY") == "1"
	if h.adminHomeOnly {
		log.Println("Administrators have their rights only in the home network")
	}
	if auth.PrivateHTTPEnabled() {
		h.cookie = "hermes_private"
	} else if !secure {
		h.cookie = "hermes_dev"
	}
	var err error
	h.dummy, err = auth.HashPassword("unavailable-account-password")
	if err != nil {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { writeError(w, 503, "Authentication unavailable") })
		return
	}
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/auth/status", func(w http.ResponseWriter, r *http.Request) {
		var n int
		if err := a.db.QueryRow(`SELECT count(*) FROM auth_setup`).Scan(&n); err != nil {
			writeError(w, 503, "Authentication unavailable")
			return
		}
		writeJSON(w, 200, map[string]bool{"setupRequired": n == 0})
	})
	mux.HandleFunc("POST /api/auth/login", h.login)
	mux.Handle("/", h.protect(private))
}

func (h *authHTTP) token(r *http.Request) string {
	c, e := r.Cookie(h.cookie)
	if e != nil {
		return ""
	}
	return c.Value
}
func (h *authHTTP) setCookie(w http.ResponseWriter, token string) {
	max := int(auth.AbsoluteLifetime.Seconds())
	if token == "" {
		max = -1
	}
	http.SetCookie(w, &http.Cookie{Name: h.cookie, Value: token, Path: "/", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode, MaxAge: max})
}
func (h *authHTTP) originOK(r *http.Request) bool {
	_, ok := h.origins[r.Header.Get("Origin")]
	return ok
}
func decodeAuth(w http.ResponseWriter, r *http.Request, v any) bool {
	if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		writeError(w, 415, "JSON required")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		writeError(w, 400, "Invalid request")
		return false
	}
	return true
}

// allow limits password checks per visitor to ten in a minute.
func (h *authHTTP) allow(r *http.Request) bool {
	address, _ := h.client(r)
	host := address

	// One IPv6 connection has a whole /64 network of addresses.
	if ip := net.ParseIP(address); ip != nil && ip.To4() == nil {
		host = ip.Mask(net.CIDRMask(64, 128)).String()
	}

	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, v := range h.attempts {
		if len(v) == 0 || now.Sub(v[len(v)-1]) > time.Minute {
			delete(h.attempts, k)
		}
	}
	if len(h.attempts) > 4096 {
		return false
	}
	v := h.attempts[host]
	var fresh []time.Time
	for _, t := range v {
		if now.Sub(t) < time.Minute {
			fresh = append(fresh, t)
		}
	}
	if len(fresh) >= 10 {
		return false
	}
	h.attempts[host] = append(fresh, now)

	if len(fresh) == 9 {
		log.Printf("Sign-in: %s has used all attempts for this minute", address)
	}

	return true
}
func (h *authHTTP) login(w http.ResponseWriter, r *http.Request) {
	if !h.originOK(r) {
		writeError(w, 403, "Origin rejected")
		return
	}
	if !h.allow(r) {
		w.Header().Set("Retry-After", "60")
		writeError(w, 429, "Try again later")
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeAuth(w, r, &in) {
		return
	}
	var u auth.Identity
	var encoded string
	var disabled bool
	err := h.db.QueryRow(`SELECT id,username,role,password_hash,disabled FROM users WHERE username=?`, strings.TrimSpace(in.Username)).Scan(&u.ID, &u.Username, &u.Role, &encoded, &disabled)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, 503, "Authentication unavailable")
		return
	}
	if err != nil {
		encoded = h.dummy
	}
	ok, verifyErr := auth.VerifyPassword(encoded, in.Password)
	if verifyErr != nil {
		writeError(w, 429, "Try again later")
		return
	}

	outside := h.restricted(r, u.Role)

	// The answer never tells that only the network was wrong.
	if !ok || err != nil || disabled || outside {
		address, _ := h.client(r)

		// A name without an account may be a password in the wrong field.
		name := "an unknown account"
		if err == nil {
			name = u.Username
		}

		reason := "wrong name or password"
		if ok && disabled {
			reason = "account disabled"
		} else if ok && outside {
			reason = "administrators only from the home network"
		}

		log.Printf("Sign-in refused for %s from %s: %s", name, address, reason)
		writeError(w, 401, "Invalid username or password")
		return
	}
	token, csrf, err := auth.NewSessionForPassword(h.db, u.ID, encoded, time.Now())
	if err != nil {
		writeError(w, 503, "Authentication unavailable")
		return
	}
	if old := h.token(r); old != "" {
		if err := auth.RevokeSession(h.db, old); err != nil {
			auth.RevokeSession(h.db, token)
			writeError(w, 503, "Authentication unavailable")
			return
		}
	}
	h.setCookie(w, token)
	writeJSON(w, 200, map[string]any{"user": u, "csrf": csrf})
}
func (h *authHTTP) protect(next *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		token := h.token(r)
		u, err := auth.LookupSession(h.db, token, time.Now())
		if err != nil {
			if errors.Is(err, auth.ErrSession) {
				writeError(w, 401, "Sign in required")
			} else {
				writeError(w, 503, "Authentication unavailable")
			}
			return
		}
		outside := h.restricted(r, u.Role)
		if outside {
			u.Role = "reader"
		}
		r = r.WithContext(context.WithValue(r.Context(), identityKey{}, u))
		if expected := r.Header.Get("X-Hermes-Account"); expected != "" && expected != u.ID {
			writeError(w, 401, "Account changed; sign in again")
			return
		}
		unsafe := r.Method != "GET" && r.Method != "HEAD"
		if unsafe && (!h.originOK(r) || !auth.CheckCSRF(h.db, token, r.Header.Get("X-Hermes-CSRF"))) {
			writeError(w, 403, "Request verification failed")
			return
		}
		if r.URL.Path == "/api/auth/me" && r.Method == "GET" {
			writeJSON(w, 200, map[string]any{"user": u, "csrf": auth.SessionCSRF(token)})
			return
		}
		if r.URL.Path == "/api/auth/logout" && r.Method == "POST" {
			if auth.RevokeSession(h.db, token) != nil {
				writeError(w, 503, "Unable to sign out")
				return
			}
			h.setCookie(w, "")
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		if outside && r.URL.Path == "/api/account/password" {
			writeError(w, 403, "Administrators can change their password only from the home network")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/account") || strings.HasPrefix(r.URL.Path, "/api/admin/") {
			h.account(w, r)
			return
		}
		_, pattern := next.Handler(r)
		readerWrite := pattern == "PUT /api/books/{id}/progress" || pattern == "DELETE /api/books/{id}/progress" || pattern == "POST /api/books/{id}/complete" || pattern == "POST /api/books/{id}/prepare" || pattern == "POST /api/books/{id}/cover/status"
		readerWrite = readerWrite || pattern == "POST /api/catalog/orders/{id}/journey" || pattern == "PUT /api/journeys/{id}/state"
		readerWrite = readerWrite || pattern == "POST /api/books/{id}/issues/prepare"
		readerWrite = readerWrite || pattern == "PUT /api/journeys/{id}/resume/{step}"
		readerWrite = readerWrite || pattern == "PUT /api/books/{id}/favourite" || pattern == "DELETE /api/books/{id}/favourite"
		if u.Role != "admin" && ((unsafe && !readerWrite) || strings.HasPrefix(r.URL.Path, "/api/covers/") || strings.HasPrefix(r.URL.Path, "/api/databases")) {
			writeError(w, 403, "Administrator required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
