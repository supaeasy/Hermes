package api

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hermes/internal/auth"
	"hermes/internal/database"
)

// Behind a proxy every visitor has own attempts, refusals are logged, and
// administrators have no special rights outside the home network.
func TestSignInBehindProxy(t *testing.T) {
	t.Setenv("HERMES_PUBLIC_ORIGIN", "https://hermes.test, https://guests.test/")
	t.Setenv("HERMES_DEV_HTTP", "")
	t.Setenv("HERMES_ADMIN_HOME_ONLY", "1")

	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	hash, err := auth.HashPassword("synthetic-password")
	if err != nil {
		t.Fatal(err)
	}

	if err := database.CreateFirstAdministrator(db, "admin", "owner", hash); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES ('reader', 'reader', ?, 'reader')`,
		hash); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	New(db).Register(mux)

	const proxy, home, away = "172.17.0.1:5000", "192.168.1.50", "203.0.113.7"

	request := func(method, path, body, peer, forwarded string, session *http.Cookie, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = peer
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://hermes.test")
		r.Header.Set("X-Hermes-CSRF", csrf)

		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}

		if session != nil {
			r.AddCookie(session)
		}

		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)

		return w
	}

	login := func(name, password, peer, forwarded string) *httptest.ResponseRecorder {
		return request("POST", "/api/auth/login",
			`{"username":"`+name+`","password":"`+password+`"}`, peer, forwarded, nil, "")
	}

	for name, test := range map[string]struct {
		user, peer, forwarded string
		want                  int
	}{
		"administrator at home":              {"owner", proxy, home, 200},
		"administrator with Tailscale":       {"owner", proxy, "100.70.20.10", 200},
		"administrator away":                 {"owner", proxy, away, 401},
		"administrator with a made-up entry": {"owner", proxy, home + ", " + away, 401},
		"administrator without the header":   {"owner", proxy, "", 401},
		"administrator past the proxy":       {"owner", away + ":5000", home, 401},
		"reader away":                        {"reader", proxy, "203.0.113.8", 200},
	} {
		if w := login(test.user, "synthetic-password", test.peer, test.forwarded); w.Code != test.want {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}

	// A session from home stays usable away, but only for reading.
	w := login("owner", "synthetic-password", proxy, home)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("no session: %d %s", w.Code, w.Body)
	}

	session := cookies[0]
	csrf := auth.SessionCSRF(session.Value)

	for _, test := range []struct {
		method, path, body, from string
		status                   int
		want                     string
	}{
		{"GET", "/api/auth/me", "", home, 200, `"role":"admin"`},
		{"GET", "/api/auth/me", "", away, 200, `"role":"reader"`},
		{"GET", "/api/admin/users", "", home, 200, "owner"},
		{"GET", "/api/admin/users", "", away, 403, "Administrator required"},
		{"GET", "/api/covers/status", "", away, 403, "Administrator required"},
		{"DELETE", "/api/books/any?last=true", "", away, 403, "Administrator required"},
		{"DELETE", "/api/books/any?last=true", "", home, 404, "not found"},
		{"PUT", "/api/account/password", "{}", away, 403, "home network"},
		{"GET", "/api/books", "", away, 200, `"total":0`},
	} {
		w := request(test.method, test.path, test.body, proxy, test.from, session, csrf)
		if w.Code != test.status || !strings.Contains(w.Body.String(), test.want) {
			t.Errorf("%s %s from %s: %d %s", test.method, test.path, test.from, w.Code, w.Body)
		}
	}

	// Guests use a second address through Tailscale Serve, which names them. It
	// signs readers in, but gives no administrator rights.
	for _, test := range []struct {
		user, origin, guest string
		want                int
	}{
		{"reader", "https://guests.test", "guest@example.test", 200},
		{"owner", "https://guests.test", "guest@example.test", 401},
		{"owner", "https://hermes.test", "guest@example.test", 401},
		{"owner", "https://hermes.test", "", 200},
		{"reader", "https://other.test", "guest@example.test", 403},
	} {
		r := httptest.NewRequest("POST", "/api/auth/login",
			strings.NewReader(`{"username":"`+test.user+`","password":"synthetic-password"}`))
		r.RemoteAddr = proxy
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", test.origin)
		r.Header.Set("X-Forwarded-For", "100.70.20.11")

		if test.guest != "" {
			r.Header.Set("Tailscale-User-Login", test.guest)
		}

		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)

		if w.Code != test.want {
			t.Errorf("%s from %s as %q: %d %s", test.user, test.origin, test.guest, w.Code, w.Body)
		}
	}

	// One visitor cannot use up the attempts of another one.
	const attacker = "198.51.100.9"
	for i := range 11 {
		want := 401
		if i == 10 {
			want = 429
		}

		if w := login("not-an-account", "wrong-password", proxy, attacker); w.Code != want {
			t.Fatalf("attempt %d: %d", i+1, w.Code)
		}
	}

	if w := login("reader", "synthetic-password", proxy, "203.0.113.20"); w.Code != 200 {
		t.Fatalf("another visitor is locked out: %d", w.Code)
	}

	// Addresses of one IPv6 network count together.
	for i := range 11 {
		w = login("reader", "wrong-password", proxy, "2001:db8:1:2::"+string(rune('1'+i%9)))
	}
	if w.Code != 429 {
		t.Fatalf("IPv6 network: %d", w.Code)
	}

	for _, want := range []string{
		"refused for owner from " + away + ": administrators only from the home network",
		"refused for an unknown account from " + attacker + ": wrong name or password",
		attacker + " has used all attempts",
	} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("not logged: %s", want)
		}
	}

	if strings.Contains(logged.String(), "not-an-account") || strings.Contains(logged.String(), "wrong-password") {
		t.Error("the log holds what was typed")
	}
}
