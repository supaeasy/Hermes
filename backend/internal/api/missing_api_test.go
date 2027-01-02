package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"hermes/internal/auth"
	"hermes/internal/database"
	"hermes/internal/offline"
)

func TestMissingList(t *testing.T) {
	t.Setenv("HERMES_PUBLIC_ORIGIN", "https://hermes.test")
	t.Setenv("HERMES_DEV_HTTP", "")

	path := filepath.Join(t.TempDir(), "catalog.db")

	catalog, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}

	// The catalog numbers the order from 0, so #3 comes first.
	// Edition 20 reprints #3 and only a short story of #4; 21 is owned.
	if _, err := catalog.Exec(`
CREATE TABLE metadata_info (key TEXT PRIMARY KEY, value TEXT);
INSERT INTO metadata_info VALUES ('schema_version', '1'),
    ('snapshot_date', '2026-12-15'), ('source', 'Grand Comics Database');
CREATE TABLE publishers (id INTEGER PRIMARY KEY, name TEXT);
INSERT INTO publishers VALUES (1, 'DC'), (2, 'Panini');
CREATE TABLE series (id INTEGER PRIMARY KEY, name TEXT, publisher_id INTEGER,
    year_began INTEGER, language_id INTEGER, publishing_format TEXT);
INSERT INTO series VALUES (1, 'Dial H', 1, 2012, 25, ''), (2, 'Bei Anruf Held', 2, 2013, 22, ''),
    (3, 'Lobo', 1, 1993, 25, '');
CREATE TABLE issues (id INTEGER PRIMARY KEY, series_id INTEGER, number TEXT, title TEXT,
    key_date TEXT, valid_isbn TEXT, variant_of_id INTEGER, sort_code INTEGER);
INSERT INTO issues VALUES
    (1, 1, '1', '', '', '', NULL, 1), (2, 1, '2', '', '', '', NULL, 2), (3, 1, '3', '', '2012-09-00', '', NULL, 0),
    (4, 1, '4', '', '', '', NULL, 4), (5, 1, '3', 'Variant', '', '', 3, 5), (6, 1, '6', '', '', '', NULL, 6),
    (20, 2, '1', '', '2013-06-18', '9783862017249', NULL, 1), (21, 2, '2', '', '', '', NULL, 2),
    (30, 3, '1', '', '', '', NULL, 1);
CREATE TABLE stories (id INTEGER PRIMARY KEY, issue_id INTEGER, type_id INTEGER, page_count NUMERIC, page_count_uncertain INTEGER);
INSERT INTO stories VALUES (31, 3, 19, 20, 0), (41, 4, 19, 18, 0), (42, 4, 19, 4, 0), (61, 6, 19, 20, 0),
    (201, 20, 19, 20, 0), (202, 20, 19, 4, 0), (211, 21, 19, 20, 0);
CREATE TABLE reprints (id INTEGER PRIMARY KEY, origin_id INTEGER, target_id INTEGER,
    origin_issue_id INTEGER, target_issue_id INTEGER, notes TEXT);
INSERT INTO reprints VALUES (1, 31, 201, NULL, NULL, ''), (2, 42, 202, NULL, NULL, ''), (3, 61, 211, NULL, NULL, '');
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

	add := func(id, series string, start int, number string, issue int64) {
		t.Helper()

		for _, query := range []struct {
			text string
			args []any
		}{
			{`INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?1, ?1, ?1, ?1, 'cbz', 5, 7, 50, 'default')`, []any{id}},
			{`INSERT INTO series (id, library_id, name, start_year) VALUES (?1, 'default', ?2, ?3)`,
				[]any{"s-" + id, series, start}},
			{`INSERT INTO series_books (series_id, book_id, source_modified, source_size) VALUES ('s-' || ?1, ?1, 7, 5)`,
				[]any{id}},
			{`INSERT INTO book_metadata (book_id, series, number, source, source_modified, source_size)
VALUES (?, ?, ?, 'filename', 7, 5)`, []any{id, series, number}},
			{`INSERT INTO book_series_context (book_id, number_kind, source_modified, source_size) VALUES (?, 'issue', 7, 5)`,
				[]any{id}},
			{`INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, distance)
SELECT ?1, 7, 5, 'v', ?2, ?3, ?4, '', '', 0 WHERE ?2 != 0`, []any{id, issue, series, number}},
		} {
			if _, err := db.Exec(query.text, query.args...); err != nil {
				t.Fatalf("%s: %v", query.text, err)
			}
		}
	}

	add("dial", "Dial H", 2012, "1", 1)
	add("held", "Bei Anruf Held", 2013, "2", 21)
	add("lobo", "Lobo", 1993, "1", 30)
	add("fan", "Fan Tales", 2020, "1", 0)

	// The German comic holds #2.
	year := 2012
	if err := database.SaveCollectedEdition(db, database.CollectedEdition{
		BookID: "held", Source: "test", Reference: "test", SourceModified: 7, SourceSize: 5,
		Issues: []database.CollectedIssue{{Comic: database.ComicReference{
			Series: "Dial H", Number: "2", NumberKind: "issue", Publisher: "DC", StartYear: &year,
		}}},
	}); err != nil {
		t.Fatal(err)
	}

	for name, issues := range map[string][]database.ArcIssue{
		"Begun":    {{Series: "Dial H", StartYear: 2012, Number: "2"}, {Series: "Dial H", StartYear: 2012, Number: "3"}},
		"Complete": {{Series: "Dial H", StartYear: 2012, Number: "1"}},
		"Unknown":  {{Series: "Superman", StartYear: 1987, Number: "1"}},
	} {
		if err := database.SaveMetronArc(context.Background(), db, name, issues); err != nil {
			t.Fatal(err)
		}
	}

	api := New(db)
	mux := http.NewServeMux()
	api.Register(mux)

	get := func() *httptest.ResponseRecorder {
		t.Helper()

		token, _, err := auth.NewSession(db, "owner", time.Now())
		if err != nil {
			t.Fatal(err)
		}

		r := httptest.NewRequest("GET", "/api/missing", nil)
		r.AddCookie(&http.Cookie{Name: "__Host-hermes", Value: token})

		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)

		return w
	}

	if w := get(); w.Code != 409 {
		t.Fatalf("without a catalog: %d", w.Code)
	}

	api.SetOfflineProvider(provider)

	w := get()
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}

	if again := get(); again.Body.String() != w.Body.String() {
		t.Fatalf("second answer differs: %s", again.Body)
	}

	var got missingOverview
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	missing := make(map[string][]int64)
	for _, gap := range got.Series {
		for _, issue := range gap.Missing {
			missing[gap.Series.Name] = append(missing[gap.Series.Name], issue.ID)
		}
	}

	encoded, _ := json.Marshal(missing)
	if want := `{"Bei Anruf Held":[20],"Dial H":[3,4,6]}`; string(encoded) != want {
		t.Errorf("series %s, want %s", encoded, want)
	}

	if got.Complete != 1 || got.Unmatched != 1 {
		t.Errorf("complete %d, unmatched %d", got.Complete, got.Unmatched)
	}

	if len(got.Arcs) != 1 || got.Arcs[0].Name != "Begun" || got.Arcs[0].Total != 2 ||
		len(got.Arcs[0].Missing) != 1 || got.Arcs[0].Missing[0].CatalogIssueID != 3 ||
		got.Arcs[0].Missing[0].Date != "2012-09-00" {
		t.Errorf("arcs %+v", got.Arcs)
	}

	encoded, _ = json.Marshal(got.Editions)
	if want := `[{"catalogIssueId":20,"series":"Bei Anruf Held","startYear":2013,"number":"1",` +
		`"publisher":"Panini","isbn":"9783862017249","date":"2013-06-18","originals":[3]}]`; string(encoded) != want {
		t.Errorf("editions %s, want %s", encoded, want)
	}
}
