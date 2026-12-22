package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hermes/internal/auth"
	"hermes/internal/database"
)

func TestCatalogCoverRequestsNeedAdministrator(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HERMES_CACHE_DIR", cache)
	t.Setenv("HERMES_PUBLIC_ORIGIN", "https://hermes.test")
	t.Setenv("HERMES_DEV_HTTP", "")

	db, err := database.Open(filepath.Join(t.TempDir(), "covers.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := database.CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,username,password_hash,role) VALUES('reader','reader','fixture','reader')`); err != nil {
		t.Fatal(err)
	}

	owner, _, err := auth.NewSession(db, "owner", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	reader, _, err := auth.NewSession(db, "reader", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(cache, "catalog-covers"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "catalog-covers", "7.jpg"), []byte("\xff\xd8\xff"), 0o640); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	New(db).Register(mux)

	get := func(path, token string) int {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: "__Host-hermes", Value: token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}

	for _, tc := range []struct {
		path, token string
		status      int
	}{
		{"/api/catalog/issues/8/cover", reader, 403},
		{"/api/catalog/issues/7/cover?cached=1", reader, 200},
		{"/api/catalog/issues/8/cover?cached=1", reader, 404},
		// Without cover recognition the owner cannot load new covers either.
		{"/api/catalog/issues/8/cover", owner, 409},
	} {
		if got := get(tc.path, tc.token); got != tc.status {
			t.Errorf("%s: status %d, want %d", tc.path, got, tc.status)
		}
	}
}
