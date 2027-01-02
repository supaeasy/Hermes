package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"hermes/internal/auth"
	"hermes/internal/database"
)

func TestAuthenticatedBoundary(t *testing.T) {
	t.Setenv("HERMES_PUBLIC_ORIGIN", "https://hermes.test")
	t.Setenv("HERMES_DEV_HTTP", "")
	db, err := database.Open(filepath.Join(t.TempDir(), "fixture.db"))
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
	if _, err := db.Exec(`INSERT INTO users(id,username,password_hash,role) VALUES('reader','reader',?,'reader'); INSERT INTO books(id,title,path,relative_path,format,size,modified,page_count) VALUES('fixture','Fixture','/fixture.cbz','fixture.cbz','cbz',1,1,10)`, hash); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	New(db).Register(mux)
	request := func(method, path string, data any, cookie *http.Cookie, csrf, origin string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(data)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Hermes-CSRF", csrf)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/api/books", "/api/books/fixture/page/1", "/api/books/fixture/cover", "/api/books/fixture/artwork", "/api/libraries", "/api/universes", "/api/timelines", "/api/admin/users", "/api/unknown"} {
		if w := request("GET", path, nil, nil, "", ""); w.Code != 401 {
			t.Fatalf("private %s: %d", path, w.Code)
		}
	}
	login := func(name string) (*http.Cookie, string) {
		w := request("POST", "/api/auth/login", map[string]string{"username": name, "password": "synthetic-password"}, nil, "", "https://hermes.test")
		if w.Code != 200 {
			t.Fatalf("login %d %s", w.Code, w.Body)
		}
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
			t.Fatal("insecure cookie")
		}
		var body struct {
			CSRF string `json:"csrf"`
		}
		json.Unmarshal(w.Body.Bytes(), &body)
		return cookies[0], body.CSRF
	}
	admin, ac := login("owner")
	reader, rc := login("reader")
	if w := request("POST", "/api/admin/users", map[string]string{"username": "new-reader", "password": "synthetic-password", "role": "reader"}, admin, ac, "https://hermes.test"); w.Code != 201 {
		t.Fatalf("account creation %d %s", w.Code, w.Body)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM user_reading_progress p JOIN users u ON u.id=p.user_id WHERE u.username='new-reader'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("new account inherited progress")
	}
	if w := request("PUT", "/api/account/preferences", map[string]string{"hermes.appearance.theme.v1": "midnight"}, reader, rc, "https://hermes.test"); w.Code != 200 {
		t.Fatal("preferences not saved")
	}
	if w := request("GET", "/api/account/preferences", nil, admin, "", ""); w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte("midnight")) {
		t.Fatal("preferences crossed accounts")
	}
	// Another device that changes the language does not know the theme.
	if w := request("PUT", "/api/account/preferences", map[string]string{"hermes.language": "de"}, reader, rc, "https://hermes.test"); w.Code != 200 {
		t.Fatal("preferences not saved")
	}
	if w := request("GET", "/api/account/preferences", nil, reader, "", ""); !bytes.Contains(w.Body.Bytes(), []byte("midnight")) || !bytes.Contains(w.Body.Bytes(), []byte(`"hermes.language":"de"`)) {
		t.Fatalf("one device replaced the preferences of another: %s", w.Body)
	}
	if w := request("PUT", "/api/books/fixture/progress", map[string]any{"currentPage": 5}, reader, "", "https://hermes.test"); w.Code != 403 {
		t.Fatal("missing csrf accepted")
	}
	if w := request("PUT", "/api/books/fixture/progress", map[string]any{"currentPage": 5}, reader, rc, "https://evil.test"); w.Code != 403 {
		t.Fatal("foreign origin accepted")
	}
	if w := request("PUT", "/api/books/fixture/progress", map[string]any{"currentPage": 5}, reader, rc, "https://hermes.test"); w.Code != 200 {
		t.Fatalf("progress %d %s", w.Code, w.Body)
	}
	p, _ := database.GetProgressForUser("reader", db, "fixture")
	if p.CurrentPage != 5 {
		t.Fatal("reader progress missing")
	}
	p, _ = database.GetProgressForUser("admin", db, "fixture")
	if p.CurrentPage != 1 {
		t.Fatal("cross account progress")
	}
	w := request("GET", "/api/books", nil, admin, "", "")
	if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte(`"currentPage":5`)) {
		t.Fatalf("list isolation %d %s", w.Code, w.Body)
	}
	for _, path := range []string{"/api/admin/users", "/api/covers/status"} {
		if w := request("GET", path, nil, reader, "", ""); w.Code != 403 {
			t.Fatalf("reader admin access %s", path)
		}
	}
	if w := request("POST", "/api/universes", map[string]string{}, reader, rc, "https://hermes.test"); w.Code != 403 {
		t.Fatal("reader shared edit")
	}
	if w := request("PUT", "/api/admin/users/admin", map[string]any{"role": "reader", "disabled": false}, admin, ac, "https://hermes.test"); w.Code != 409 {
		t.Fatal("last admin demotion accepted")
	}
	if w := request("POST", "/api/auth/logout", nil, reader, rc, "https://hermes.test"); w.Code != 200 {
		t.Fatal("logout failed")
	}
	if w := request("GET", "/api/books", nil, reader, "", ""); w.Code != 401 {
		t.Fatal("revoked cookie accepted")
	}
	for i := 0; i < 12; i++ {
		w = request("POST", "/api/auth/login", map[string]string{"username": "absent", "password": "synthetic-password"}, nil, "", "https://hermes.test")
	}
	if w.Code != 429 {
		t.Fatal("rate limit missing")
	}
}
