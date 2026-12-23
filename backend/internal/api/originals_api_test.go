package api

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hermes/internal/auth"
	"hermes/internal/coverid"
	"hermes/internal/database"
	"hermes/internal/offline"
)

func TestOriginalsEnteredByHand(t *testing.T) {
	t.Setenv("HERMES_PUBLIC_ORIGIN", "https://hermes.test")
	t.Setenv("HERMES_DEV_HTTP", "")

	path := filepath.Join(t.TempDir(), "catalog.db")

	catalog, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := catalog.Exec(`
CREATE TABLE metadata_info (key TEXT PRIMARY KEY, value TEXT);
INSERT INTO metadata_info VALUES ('schema_version', '1'),
    ('snapshot_date', '2026-12-15'), ('source', 'Grand Comics Database');
CREATE TABLE publishers (id INTEGER PRIMARY KEY, name TEXT);
INSERT INTO publishers VALUES (1, 'Image');
CREATE TABLE series (id INTEGER PRIMARY KEY, name TEXT, publisher_id INTEGER,
    year_began INTEGER, language_id INTEGER, publishing_format TEXT);
INSERT INTO series VALUES (1, 'Spawn', 1, 1992, 25, '');
CREATE TABLE issues (id INTEGER PRIMARY KEY, series_id INTEGER, number TEXT, title TEXT,
    key_date TEXT, valid_isbn TEXT, variant_of_id INTEGER, sort_code INTEGER);
INSERT INTO issues VALUES (1, 1, '1', '', '1992-05-00', '', NULL, 1), (2, 1, '2', '', '1992-06-00', '', NULL, 2);
`); err != nil {
		t.Fatal(err)
	}
	catalog.Close()

	provider, err := offline.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer provider.Close()

	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := database.CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
INSERT INTO users (id, username, password_hash, role) VALUES ('reader', 'reader', 'fixture', 'reader');
INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES ('spawn', 'Spawn 1', '/Spawn 1.cbr', 'Spawn 1.cbr', 'cbr', 5, 7, 52, 'default');
INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, distance)
VALUES ('spawn', 7, 5, 'v', 9, 'Spawn', '1', 'Infinity', 'de', 0);
`); err != nil {
		t.Fatal(err)
	}

	api := New(db)
	api.SetOfflineProvider(provider)

	mux := http.NewServeMux()
	api.Register(mux)

	worker, err := coverid.New(db, provider, "", "")
	if err != nil {
		t.Fatal(err)
	}
	api.SetCoverRecognition(worker)

	send := func(user, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()

		token, csrf, err := auth.NewSession(db, user, time.Now())
		if err != nil {
			t.Fatal(err)
		}

		r := httptest.NewRequest(method, "/api/books/spawn/"+path, strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: "__Host-hermes", Value: token})
		r.Header.Set("Origin", "https://hermes.test")
		r.Header.Set("X-Hermes-CSRF", csrf)

		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)

		return w
	}

	for _, tc := range []struct {
		user, method, body string
		status             int
		want               string
	}{
		{"owner", "GET", "", 200, `"issues":[]`},
		{"reader", "PUT", `{"text":"Spawn #1"}`, 403, "Administrator required"},
		{"reader", "DELETE", "", 403, "Administrator required"},
		{"owner", "PUT", `{"text":"Spawn #1-3"}`, 400, "The catalog does not list"},
		{"owner", "PUT", `{"text":"Spawn #1-2"}`, 200, `"issues":["Spawn (1992) #1","Spawn (1992) #2"],"manual":true`},
		{"owner", "PUT", `{"text":"Spawn (1992) #2"}`, 200, `"issues":["Spawn (1992) #2"],"manual":true`},
		{"owner", "PUT", `{"text":""}`, 400, "Enter at least one issue"},
		{"owner", "GET", "", 200, `"issues":["Spawn (1992) #2"],"manual":true`},
		{"owner", "DELETE", "", 200, `"issues":[],"manual":false`},
		{"reader", "PUT", `{"none":true}`, 403, "Administrator required"},
		{"owner", "PUT", `{"none":true}`, 200, `"manual":true,"none":true`},
		{"owner", "DELETE", "", 200, `"manual":false,"none":false`},
		{"owner", "PUT", `{"issueIds":[1,99]}`, 400, "The catalog does not list"},
		{"owner", "PUT", `{"issueIds":[2,1]}`, 200, `"issues":["Spawn (1992) #2","Spawn (1992) #1"],"manual":true`},
		{"owner", "PUT", `{"none":true}`, 409, "already has"},
		{"owner", "PUT", `{"text":"Spawn #2"}`, 200, `"issues":["Spawn (1992) #2"]`},
		{"owner", "PUT", `{"text":"Quark 7","issueIds":[1]}`, 400, "The catalog has no series"},
		{"owner", "PUT", `{"text":"Spawn (1992) #2","issueIds":[2,1]}`, 200, `"issues":["Spawn (1992) #2","Spawn (1992) #1"],"manual":true`},
	} {
		w := send(tc.user, tc.method, "originals", tc.body)

		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s %s %s: %d %s", tc.user, tc.method, tc.body, w.Code, w.Body.String())
		}
	}

	// A comic outside the catalog gets an own series.
	for body, want := range map[string]int{
		`{}`:                                     400,
		`{"series":"  "}`:                        400,
		`{"series":"Fan","startYear":20}`:        400,
		`{"series":" Fan  Tales","number":"#3"}`: 200,
	} {
		if w := send("owner", "PUT", "match", body); w.Code != want {
			t.Errorf("%s: %d %s", body, w.Code, w.Body.String())
		}
	}

	if w := send("reader", "PUT", "match", `{"series":"Mine"}`); w.Code != 403 {
		t.Errorf("reader: %d", w.Code)
	}

	var own string
	if err := db.QueryRow(`SELECT series || '#' || number || reason FROM cover_matches`).Scan(&own); err != nil || own != "Fan Tales#3own" {
		t.Fatalf("own series: %q, %v", own, err)
	}
}
