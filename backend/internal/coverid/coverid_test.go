package coverid

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/disintegration/imaging"

	"hermes/internal/database"
	"hermes/internal/offline"
	"hermes/internal/omnibus"
	"hermes/internal/thumbnail"
)

func TestParseName(t *testing.T) {
	for name, want := range map[string]string{
		`DC Comics\Green Lantern\Green_Lantern_Sonderband_02_-_Monster_(Panini))(2006)(c2c).cbr`: "green lantern sonderband|2|2006|panini|de",
		"JLA - Die neue Gerechtigkeitsliga  Dino  01.cbr":                                        "jla neue gerechtigkeitsliga|1|0|dino|de",
		"JLA_Sonderband_(Dino_1997)_21.cbr":                                                      "jla sonderband|21|1997|dino|de",
		"JLA_Sonderband_11_-_Syndikat_(Panini2006).cbr":                                          "jla sonderband|11|2006|panini|de",
		"Lobo.040.(1997).(digital-Empire).Comic.eBook-BettyBoop.cbr":                             "lobo|40|1997||en",
		"Superman 23.1 - Bizarro (2013) (Digital).cbr":                                           "superman|23.1|2013||en",
		"Superman 00 (2012) (Two Covers).cbr":                                                    "superman|0|2012||",
		"LOBO#001.cbr":                                                                           "lobo|1|0||",
		"Die Rächer 5.cbz":                                                                       "raecher|5|0||",
		"JLA 11-15 (1997) (Digital) (TPB).cbz":                                                   "range",
		"Lobo - Lobo vs. Superman.cbz":                                                           "lobo vs superman||0||",
		"JLA Earth-2 (2000) (Digital).cbz":                                                       "jla earth 2||2000||en",
		"The.Flash.-.Road.To.Rebirth.Omnibus.(2026).Comic.eBook-BettyBoop.cbr":                   "flash road to rebirth omnibus||2026||en",
		"DC Comics - JLA No 59 2001 HYBRID COMIC eBook-21A1.pdf":                                 "jla|59|0||",
		"Spawn Nr. 12.pdf":                                                                       "spawn|12|0||",
		"(Panini) 2012.cbr":                                                                      "2012||0|panini|de",
	} {
		q, got := parseName(name)
		if got == "" {
			got = fmt.Sprintf("%s|%s|%d|%s|%s", strings.Join(q.tokens, " "), q.number, q.year, q.publisher, q.language)
		}

		if got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

// artwork draws a reproducible cover of large random blocks.
func artwork(seed int64) image.Image {
	random := rand.New(rand.NewSource(seed))
	small := image.NewGray(image.Rect(0, 0, 12, 18))

	for i := range small.Pix {
		small.Pix[i] = uint8(random.Intn(256))
	}

	return imaging.Resize(small, 400, 600, imaging.CatmullRom)
}

func TestCoverHashes(t *testing.T) {
	published := differenceHash(artwork(1))

	border := imaging.PasteCenter(imaging.New(424, 636, color.White), artwork(1))
	unfolded := imaging.Paste(imaging.New(800, 600, color.Black), artwork(2), image.Pt(0, 0))
	unfolded = imaging.Paste(unfolded, artwork(1), image.Pt(400, 0))

	nearest := func(img image.Image) int {
		best := 256
		for _, h := range coverHashes(img) {
			best = min(best, h.distance(published))
		}
		return best
	}

	for name, img := range map[string]image.Image{
		"smaller":  imaging.Resize(artwork(1), 150, 0, imaging.Box),
		"border":   border,
		"spine":    imaging.Paste(imaging.New(425, 600, color.White), artwork(1), image.Pt(25, 0)),
		"unfolded": unfolded,
	} {
		if d := nearest(img); d > maxDistance {
			t.Errorf("%s cover rejected with distance %d", name, d)
		}
	}

	foldout := imaging.Paste(imaging.New(790, 600, color.Black), artwork(4), image.Pt(0, 0))
	if d := publishedHashes(foldout)[2].distance(differenceHash(artwork(4))); d > maxDistance {
		t.Errorf("front of a fold-out cover rejected with distance %d", d)
	}

	if d := nearest(artwork(3)); d <= maxDistance {
		t.Errorf("different cover accepted with distance %d", d)
	}
}

func testCatalog(t *testing.T) *offline.Provider {
	t.Helper()

	path := filepath.Join(t.TempDir(), "catalog.db")

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
CREATE TABLE metadata_info (key TEXT PRIMARY KEY, value TEXT);
INSERT INTO metadata_info VALUES ('schema_version', '1'),
    ('snapshot_date', '2026-12-15'), ('source', 'Grand Comics Database');
CREATE TABLE publishers (id INTEGER PRIMARY KEY, name TEXT);
INSERT INTO publishers VALUES (1, 'DC'), (2, 'Dino Verlag');
CREATE TABLE series (id INTEGER PRIMARY KEY, name TEXT, publisher_id INTEGER,
    year_began INTEGER, year_began_uncertain INTEGER, language_id INTEGER, publishing_format TEXT);
INSERT INTO series VALUES (10, 'Lobo', 1, 1993, 0, 25, ''), (20, 'Lobo', 2, 1997, 0, 22, ''),
    (30, 'Die Rächer', 2, 1999, 0, 22, ''), (40, 'Lobo vs. Superman', 2, 2003, 0, 22, '');
CREATE TABLE issues (id INTEGER PRIMARY KEY, series_id INTEGER, number TEXT, title TEXT,
    key_date TEXT, valid_isbn TEXT, variant_of_id INTEGER, sort_code INTEGER);
INSERT INTO issues VALUES (100, 10, '1', '', '1993-12-00', '', NULL, 1),
    (101, 10, '1', '', '1993-12-00', '', 100, 2), (200, 20, '1', '', '1997-09-00', '', NULL, 1),
    (300, 30, '1', '', '', '', NULL, 1), (400, 40, '[nn]', '', '', '', NULL, 1),
    (201, 20, '2', '', '', '', NULL, 2);
CREATE TABLE stories (id INTEGER PRIMARY KEY, issue_id INTEGER, type_id INTEGER, page_count NUMERIC, page_count_uncertain INTEGER);
INSERT INTO publishers VALUES (3, 'Image');
INSERT INTO series VALUES (50, 'Spawn', 3, 1992, 0, 25, ''), (60, 'Spawn', 2, 1997, 0, 22, ''),
    (70, 'Lobo Sonderband', 2, 1998, 0, 22, '');
INSERT INTO issues VALUES (500, 50, '1', '', '', '', NULL, 1), (600, 60, '1', '', '', '', NULL, 1),
    (700, 70, '1', '', '', '', NULL, 1), (202, 20, '3', '', '', '', NULL, 3),
    (203, 20, '4', '', '', '', NULL, 4);
INSERT INTO series VALUES (80, 'Batman Beyond', 1, 1999, 0, 25, ''),
    (90, 'Hitman', 1, 1960, 0, 25, ''), (91, 'Hitman', 1, 1996, 0, 25, '');
INSERT INTO issues VALUES (901, 90, '1', '', '1960-01-00', '', NULL, 1), (902, 90, '2', '', '1960-02-00', '', NULL, 2),
    (911, 91, '1', '', '1996-04-00', '', NULL, 1), (912, 91, '2', '', '1996-05-00', '', NULL, 2);
INSERT INTO series VALUES (110, 'The Flash', 1, 1959, 0, 25, ''), (111, 'The Flash', 1, 1987, 0, 25, ''),
    (120, 'JLA', 1, 1997, 0, 25, ''), (130, 'Teen Titans', 1, 1996, 0, 25, '');
INSERT INTO issues VALUES (1101, 110, '151', '', '1965-03-00', '', NULL, 151),
    (1151, 111, '151', '', '1999-08-00', '', NULL, 151), (1152, 111, '152', '', '1999-09-00', '', NULL, 152),
    (1237, 120, '37', '', '2000-04-00', '', NULL, 37), (1213, 120, '13', '', '1997-12-00', '', NULL, 13),
    (1309, 130, '9', '', '1997-06-00', '', NULL, 9);
INSERT INTO issues VALUES (801, 80, '1', '', '1999-11-00', '', NULL, 1),
    (802, 80, '2', '', '1999-12-00', '', NULL, 2), (803, 80, '3', '', '2000-01-00', '', NULL, 3);
CREATE TABLE issue_details (issue_id INTEGER PRIMARY KEY, title TEXT, imprint TEXT, writer TEXT,
    penciller TEXT, inker TEXT, colorist TEXT, letterer TEXT, cover_artist TEXT, editor TEXT, genre TEXT,
    characters TEXT, teams TEXT, story_arc TEXT, summary TEXT, age_rating TEXT);
INSERT INTO issue_details VALUES
    (100, 'Unfinished Business', '', 'Alan Grant', 'Val Semeiks', '', '', '', '', '', '', 'Lobo, Vril Dox', '', '', 'Lobo returns.', ''),
    (202, '', '', '', '', '', '', '', 'Simon Bisley', '', '', '', '', '', '', '');
CREATE TABLE reprints (id INTEGER PRIMARY KEY, origin_id INTEGER, target_id INTEGER,
    origin_issue_id INTEGER, target_issue_id INTEGER, notes TEXT);
INSERT INTO reprints VALUES (1, NULL, NULL, 100, 200, ''), (2, NULL, NULL, 500, 600, ''),
    (3, NULL, NULL, 100, 202, ''), (4, NULL, NULL, 500, 202, ''), (5, NULL, NULL, 100, 201, '');
`); err != nil {
		t.Fatal(err)
	}

	db.Close()

	provider, err := offline.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { provider.Close() })

	return provider
}

func TestFindCoverCandidatesUmlauts(t *testing.T) {
	provider := testCatalog(t)

	for _, title := range []string{"Die Rächer", "Raecher"} {
		found, err := provider.FindCoverCandidates(context.Background(), offline.TitleTokens(title), "1")
		if err != nil || len(found) != 1 || found[0].IssueID != 300 {
			t.Errorf("%s: %+v, %v", title, found, err)
		}
	}
}

func TestForeignFranchise(t *testing.T) {
	provider := testCatalog(t)

	for issue, want := range map[int64]string{
		100: "",   // English issues are classified by publisher.
		200: "dc", // Reprints an original.
		202: "dc", // Mixed originals, but the series is clear.
		203: "dc", // Another issue of the series does.
		300: "",   // Nothing is known.
		600: "",   // The original is neither DC nor Marvel.
		700: "dc", // Same title as an original series.
	} {
		if got, err := provider.ForeignFranchise(context.Background(), issue); err != nil || got != want {
			t.Errorf("issue %d: got %q, want %q, %v", issue, got, want, err)
		}
	}
}

func TestFindCoverCandidatesOneShot(t *testing.T) {
	found, err := testCatalog(t).FindCoverCandidates(context.Background(), []string{"lobo", "superman"}, "")
	if err != nil || len(found) != 1 || found[0].IssueID != 400 {
		t.Fatalf("%+v, %v", found, err)
	}

	if number := issueNumber(found[0].Number); number != "" {
		t.Fatalf("placeholder number kept: %q", number)
	}
}

func TestFindOriginals(t *testing.T) {
	provider := testCatalog(t)

	for text, want := range map[string]string{
		"Lobo 1\nDezember 1993":                                                      "Lobo #1",
		"Enthält: Lobo Nr. 1: Titel. Dezember 1993":                                  "Lobo #1",
		"X 5 Lobo 1\nJanuar 1994":                                                    "Lobo #1",
		"Lobo 1\nMai 2001":                                                           "", // Wrong date.
		"das erst nach LOBO 1 ein Jahr weiter\nDezember 1993":                        "", // A sentence.
		"Lobo 1 Batman Beyond 2\nDezember 1993 Dezember 1999":                        "Lobo #1, Batman Beyond #2",
		"originally published in magazine form in Hitman #1-2":                       "", // Two series fit.
		"Hitman 1\nHITMAN2\nApril 1996 Mai 1996 originally published in Hitman #1-2": "Hitman #1, Hitman #2",
		"Lobo 7\nDezember 1993":                                                      "", // No such issue.
		"originally published as Batman Beyond #1-3.":                                "Batman Beyond #1, Batman Beyond #2, Batman Beyond #3",
		"Batman Beyond #1-9 originally published":                                    "", // Incomplete range.
	} {
		issues, err := provider.FindOriginals(context.Background(), text)
		if got := describeIssues(issues); err != nil || got != want {
			t.Errorf("%q: got %q, want %q, %v", text, got, want, err)
		}
	}
}

func TestNamedIssues(t *testing.T) {
	worker := Worker{provider: testCatalog(t)}

	for name, want := range map[string]string{
		"Batman Beyond 2-3 (1999) (Digital) (TPB).cbz":            "Batman Beyond #2, Batman Beyond #3",
		"050.Batman.Beyond.Vol.2.#1-2.(1999).(TPB).cbz":           "Batman Beyond #1, Batman Beyond #2",
		"New Years Evil - X (1998), Batman Beyond 1-2 (1999).cbz": "Batman Beyond #1, Batman Beyond #2",
		"Batman Beyond 1-2 (2010) (TPB).cbz":                      "", // Other series.
	} {
		issues, err := worker.namedIssues(context.Background(), name)
		if got := describeIssues(issues); err != nil || got != want {
			t.Errorf("%s: got %q, want %q, %v", name, got, want, err)
		}
	}
}

// TestWorkerStep identifies the German edition although the
// English one has the same title and number.
func TestWorkerStep(t *testing.T) {
	limited := true

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	mux.HandleFunc("/api/v2/issues/", func(w http.ResponseWriter, r *http.Request) {
		if limited {
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}

		if !strings.HasPrefix(r.Header.Get("Accept"), "application/json") {
			t.Error("JSON not requested")
		}

		if user, password, _ := r.BasicAuth(); user != "reader" || password != "secret" {
			t.Error("login missing")
		}

		json.NewEncoder(w).Encode(map[string]any{"results": []map[string]string{
			{"cover_url": "http://192.0.2.1/must-not-be-fetched.jpg"},
			{"cover_url": server.URL + "/cover/" + r.URL.Query().Get("series")},
		}})
	})

	mux.HandleFunc("/cover/{series}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("login sent to the image server")
		}

		seed := int64(1)
		if r.PathValue("series") == "20" {
			seed = 2
		}

		jpeg.Encode(w, artwork(seed), nil)
	})

	t.Setenv("HERMES_CACHE_DIR", t.TempDir())

	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('lobo', 'LOBO#001', '/c/LOBO#001.cbr', 'LOBO#001.cbr', 'cbr', 5, 7, 'default');
INSERT INTO book_metadata (book_id, title, source, source_modified, source_size)
VALUES ('lobo', 'LOBO#001', 'filename', 7, 5);
INSERT INTO metadata_jobs (book_id, modified, size, parser_version, status)
VALUES ('lobo', 7, 5, 2, 'completed');
`); err != nil {
		t.Fatal(err)
	}

	worker, err := New(db, testCatalog(t), "reader", "secret")
	if err != nil {
		t.Fatal(err)
	}

	if worker.client, err = newClient(server.URL, "reader", "secret"); err != nil {
		t.Fatal(err)
	}

	book := database.BookRecord{ID: "lobo", Modified: 7, Size: 5}
	ctx := context.Background()

	// Without a generated cover the comic waits for the next pass.
	if next, err := worker.step(ctx, ""); err != nil || next != "LOBO#001.cbr" {
		t.Fatalf("missing cover: %q, %v", next, err)
	}

	var cover bytes.Buffer
	jpeg.Encode(&cover, imaging.Resize(artwork(2), 300, 0, imaging.Lanczos), nil)

	path := thumbnail.CoverPath("lobo", 7, 5)
	os.MkdirAll(filepath.Dir(path), 0755)

	if err := os.WriteFile(path, cover.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}

	// Reaching the request limit must not count as "no match".
	var pause requestError
	if _, err := worker.step(ctx, ""); !errors.As(err, &pause) || pause.wait.Seconds() != 31 {
		t.Fatalf("request limit: %v", err)
	}

	limited = false

	if _, err := worker.step(ctx, ""); err != nil {
		t.Fatal(err)
	}

	match, err := database.GetCoverMatch(db, book)
	if err != nil {
		t.Fatal(err)
	}

	if match.IssueID != 200 || match.Publisher != "Dino Verlag" || match.Language != "de" ||
		*match.StartYear != 1997 || *match.Year != 1997 {
		t.Fatalf("unexpected match: %+v", match)
	}

	var status string
	if err := db.QueryRow(`SELECT status FROM metadata_jobs`).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("metadata job not reopened: %q, %v", status, err)
	}

	if _, err := worker.step(ctx, ""); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("matched comic checked again: %v", err)
	}

	// Matches of older versions get their universe afterwards.
	if _, err := db.Exec(`UPDATE cover_matches SET franchise = NULL`); err != nil {
		t.Fatal(err)
	}

	if err := worker.addFranchises(ctx); err != nil {
		t.Fatal(err)
	}

	var universe string
	if err := db.QueryRow(`SELECT universe_id FROM comic_universe_memberships WHERE book_id = 'lobo'`).Scan(&universe); err != nil || universe != "dc" {
		t.Fatalf("universe %q, %v", universe, err)
	}

	// The German issue contains the original one.
	if err := worker.linkNext(ctx); err != nil {
		t.Fatal(err)
	}

	if err := worker.linkNext(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("contents looked up again: %v", err)
	}

	worker.Pause()

	current, err := worker.Status()
	if err != nil {
		t.Fatal(err)
	}

	if current.Linked != 1 || current.LinkPending != 0 {
		t.Fatalf("original not linked: %+v", current)
	}

	if current.Total != 1 || current.Matched != 1 || current.Pending != 0 || !current.Login {
		t.Fatalf("unexpected status: %+v", current)
	}

	results, err := worker.Results(true)
	if err != nil || len(results) != 1 || results[0].Series != "Lobo" || results[0].Contents != "Lobo #1" {
		t.Fatalf("results: %+v, %v", results, err)
	}

	// Unsuccessful results can be repeated, matches stay.
	if count, err := worker.Retry(); err != nil || count != 0 {
		t.Fatalf("retry removed %d matches, %v", count, err)
	}
}

// A translated issue without credits takes them from its original.
func TestDescribe(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('lobo', 'Lobo 3', '/c/Lobo 3 (Dino 1998).cbr', 'Lobo 3 (Dino 1998).cbr', 'cbr', 5, 7, 'default');
INSERT INTO book_metadata (book_id, title, source, source_modified, source_size)
VALUES ('lobo', 'Lobo 3', 'filename', 7, 5);
INSERT INTO metadata_jobs (book_id, modified, size, parser_version, status)
VALUES ('lobo', 7, 5, 2, 'completed');
INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, distance)
VALUES ('lobo', 7, 5, 'x', 202, 'Lobo', '3', 'Dino Verlag', 'de', 9);
INSERT INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES ('lobo', 'test', 'test', 7, 5);
INSERT INTO collected_edition_issues (book_id, position, match_key, reference_json)
VALUES ('lobo', 1, 'lobo', '{"series":"Lobo","number":"1","publisher":"DC","startYear":1993}');
`); err != nil {
		t.Fatal(err)
	}

	worker, err := New(db, testCatalog(t), "", "")
	if err != nil {
		t.Fatal(err)
	}

	if err := worker.describe(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := database.GetBookDetails(db, database.BookRecord{ID: "lobo", Modified: 7, Size: 5})
	if err != nil {
		t.Fatal(err)
	}

	if got.Title != "Unfinished Business" || got.Writer != "Alan Grant" ||
		got.Characters != "Lobo, Vril Dox" || got.Summary != "Lobo returns." ||
		got.CoverArtist != "Simon Bisley" || got.Year == nil || *got.Year != 1998 {
		t.Fatalf("unexpected details %+v", got)
	}

	// The unidentified comic takes the language of its folder.
	if _, err := db.Exec(`
UPDATE books SET relative_path = 'Lobo/' || relative_path;
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('other', 'Lobo 9', '/c/Lobo/Lobo 9.cbr', 'Lobo/Lobo 9.cbr', 'cbr', 5, 7, 'default');
INSERT INTO book_metadata (book_id, title, source, source_modified, source_size)
VALUES ('other', 'Lobo 9', 'filename', 7, 5);
INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, distance)
VALUES ('other', 7, 5, 'x', 0, '', '', '', '', 0);
`); err != nil {
		t.Fatal(err)
	}

	if err := worker.describe(context.Background()); err != nil {
		t.Fatal(err)
	}

	other, err := database.GetBookDetails(db, database.BookRecord{ID: "other", Modified: 7, Size: 5})
	if err != nil || other.Language != "de" {
		t.Fatalf("language %q, %v", other.Language, err)
	}

	// Metron fills gaps of the original issue but replaces nothing.
	metronServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/issue/7/" {
			w.Write([]byte(`{"gcd_id":100,"desc":"Other text","teams":[{"name":"L.E.G.I.O.N."}],"arcs":[{"name":"Unfinished"}]}`))
		} else if r.URL.Query().Get("gcd_id") == "100" {
			w.Write([]byte(`{"results":[{"id":7}]}`))
		} else {
			w.Write([]byte(`{"results":[]}`))
		}
	}))
	defer metronServer.Close()

	metron, err := omnibus.NewMetronHashProvider(omnibus.MetronConfig{
		Enabled: true, BaseURL: metronServer.URL, APIToken: "token", AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := worker.metronNext(context.Background(), metron); err != nil {
		t.Fatal(err)
	}

	if err := worker.metronNext(context.Background(), metron); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("issue requested twice: %v", err)
	}

	if stats, err := database.GetMetronStats(context.Background(), db); err != nil || stats != (database.MetronStats{Issues: 1, Checked: 1, Found: 1}) {
		t.Fatalf("stats %+v, %v", stats, err)
	}

	if err := worker.describe(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err = database.GetBookDetails(db, database.BookRecord{ID: "lobo", Modified: 7, Size: 5})
	if err != nil || got.Teams != "L.E.G.I.O.N." || got.StoryArc != "Unfinished" || got.Summary != "Lobo returns." {
		t.Fatalf("details with Metron %+v, %v", got, err)
	}

	var status string
	if err := db.QueryRow(`SELECT status FROM metadata_jobs`).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("metadata not scheduled: %q, %v", status, err)
	}
}

// A comic between two issues of a series belongs to it, even if its
// cover was never published.
func TestInferNeighbours(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	catalog := testCatalog(t)

	worker, err := New(db, catalog, "", "")
	if err != nil {
		t.Fatal(err)
	}

	add := func(name string, issue int64, series, number, publisher, reason string, start any) {
		t.Helper()

		if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES (?1, ?1, '/c/' || ?1, 'Lobo/' || ?1, 'cbr', 5, 7, 'default')`, name); err != nil {
			t.Fatal(err)
		}

		if _, err := db.Exec(`
INSERT INTO book_metadata (book_id, title, source, source_modified, source_size)
VALUES (?1, ?1, 'filename', 7, 5)`, name); err != nil {
			t.Fatal(err)
		}

		if _, err := db.Exec(`
INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, start_year, distance, reason)
VALUES (?, 7, 5, ?, ?, ?, ?, ?, CASE ? WHEN '' THEN '' ELSE 'de' END, ?, 9, ?)`,
			name, worker.version, issue, series, number, publisher, series, start, reason); err != nil {
			t.Fatal(err)
		}
	}

	identified := func(name string) int64 {
		t.Helper()

		var issue int64
		if err := db.QueryRow(`SELECT issue_id FROM cover_matches WHERE book_id = ?`, name).Scan(&issue); err != nil {
			t.Fatal(err)
		}

		return issue
	}

	add("Lobo 1.cbr", 200, "Lobo", "1", "Dino Verlag", "", 1997)
	add("Lobo 2.cbr", 0, "", "", "", reasonCover, nil)

	// One neighbour is not enough.
	if err := worker.inferNeighbours(context.Background()); err != nil || identified("Lobo 2.cbr") != 0 {
		t.Fatalf("single neighbour accepted: %v", err)
	}

	add("Lobo 3.cbr", 202, "Lobo", "3", "Dino Verlag", "", 1997)

	if err := worker.inferNeighbours(context.Background()); err != nil || identified("Lobo 2.cbr") != 201 {
		t.Fatalf("got issue %d, %v", identified("Lobo 2.cbr"), err)
	}

	// Neighbours of different series prove nothing.
	if _, err := db.Exec(`UPDATE cover_matches SET issue_id = 0, reason = 'cover' WHERE book_id = 'Lobo 2.cbr'`); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`UPDATE cover_matches SET publisher = 'DC', start_year = 1993 WHERE book_id = 'Lobo 3.cbr'`); err != nil {
		t.Fatal(err)
	}

	if err := worker.inferNeighbours(context.Background()); err != nil || identified("Lobo 2.cbr") != 0 {
		t.Fatalf("mixed neighbours accepted: %v", err)
	}

	// Collections with known contents count as identified.
	add("Lobo 1-3.cbr", 0, "", "", "", reasonRange, nil)

	before, err := database.GetCoverMatchStats(db, worker.version)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
INSERT INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES ('Lobo 1-3.cbr', 'test', 'test', 7, 5)`); err != nil {
		t.Fatal(err)
	}

	after, err := database.GetCoverMatchStats(db, worker.version)
	if err != nil || after.Matched != before.Matched+1 || after.Unmatched != before.Unmatched-1 || after.Pending != 0 {
		t.Fatalf("before %+v, after %+v, %v", before, after, err)
	}

	if entries, err := database.ListCoverMatches(db, worker.version, false); err != nil || len(entries) != 1 {
		t.Fatalf("unidentified: %+v, %v", entries, err)
	}
}

func TestOnlyByName(t *testing.T) {
	issue := func(id int64, extra int, date string) offline.CoverCandidate {
		return offline.CoverCandidate{IssueID: id, ExtraTokens: extra, Date: date}
	}

	for name, test := range map[string]struct {
		year       int
		candidates []offline.CoverCandidate
		want       int64
	}{
		"one":          {2026, []offline.CoverCandidate{issue(1, 0, "2026-04-14"), issue(2, 1, "2026-01-00")}, 1},
		"two":          {2026, []offline.CoverCandidate{issue(1, 0, "2026-04-14"), issue(2, 0, "2026-01-00")}, 0},
		"other year":   {2025, []offline.CoverCandidate{issue(1, 0, "2026-04-14")}, 0},
		"unknown year": {0, []offline.CoverCandidate{issue(1, 0, "")}, 0},
	} {
		var got int64
		if c := (query{year: test.year}).onlyByName(test.candidates); c != nil {
			got = c.IssueID
		}

		if got != test.want {
			t.Errorf("%s: got %d", name, got)
		}
	}
}

// Translated editions keep the US copyright notice, often in white
// small print; its years choose between series of the same title.
func TestFindPublishedIn(t *testing.T) {
	catalog := testCatalog(t)

	notice := `Compilation Copyright © 2022 DC. All Rights
Reserved. Originally published in the US in single magazine form in HITMAN #1-2,
BATMAN BEYOND #3. Copyright © 1996, 1999 DC.`

	// Read twice, as two passes of text recognition do.
	issues, err := catalog.FindPublishedIn(context.Background(), notice+"\n"+notice)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, issue := range issues {
		got = append(got, fmt.Sprintf("%s %d #%s", issue.Comic.Series, *issue.Comic.StartYear, issue.Comic.Number))
	}

	if strings.Join(got, ", ") != "Hitman 1996 #1, Hitman 1996 #2, Batman Beyond 1999 #3" {
		t.Fatalf("got %v", got)
	}

	if issues, err := catalog.FindPublishedIn(context.Background(), "Originally published as HITMAN #1."); err != nil || len(issues) != 0 {
		t.Fatalf("without a year: %v, %v", issues, err)
	}

	// The imprint of Dino comics, with story titles after the numbers.
	issues, err = catalog.FindPublishedIn(context.Background(), dinoImprint)
	if err != nil || describeIssues(issues) != "The Flash #151, The Flash #152" || *issues[0].Comic.StartYear != 1987 {
		t.Fatalf("Dino imprint: %v, %v", describeIssues(issues), err)
	}

	// Tesseract reads the J of the italic "US-JLA" as a slash.
	issues, err = catalog.FindPublishedIn(context.Background(), `Published under license from DC Comics, Reprints
US-/LA #13 “Rock Of Ages, Part 4 (of 6): Wasteland” (1997) and US-Teen Titans #9 “The Lost World of
Skartaris, Part ı (of 3)” (1997).
Copyright © 1998 DC Comics., All Rights reserved.`)
	if err != nil || describeIssues(issues) != "JLA #13, Teen Titans #9" {
		t.Fatalf("misread JLA: %v, %v", describeIssues(issues), err)
	}
}

const dinoImprint = `Impressum: Die deutsche Ausgabe von FLASH wird alle zwei Monate von der Dino
entertainment AG herausgegeben. Published under license from DC Comics. Reprints US-Flash #151
„Territorealis“ & #152 „New Kid In Town“ (all 1999). Copyright © 2000 DC Comics.
All Rights reserved.`

// The checklist on the last pages advertises other German issues,
// whose numbers also exist in the US.
const dinoChecklist = `CHECKLISTE April 2000
JLA #37
Der Titan der Gerechtigkeit ist zurück!`

func TestPrintedOriginals(t *testing.T) {
	catalog := testCatalog(t)

	// The advertisement alone would name JLA #37.
	if issues, err := catalog.FindOriginals(context.Background(), dinoChecklist); err != nil || describeIssues(issues) != "JLA #37" {
		t.Fatalf("checklist: %v, %v", describeIssues(issues), err)
	}

	read := func(texts map[int]string) func(int) (string, error) {
		return func(page int) (string, error) { return texts[page], nil }
	}

	pages := []int{1, 2, 3, 49, 50, 51}

	for name, tc := range map[string]struct {
		texts map[int]string
		want  string
	}{
		"imprint and checklist":      {map[int]string{2: dinoImprint, 50: dinoChecklist}, "The Flash #151, The Flash #152"},
		"checklist only":             {map[int]string{50: dinoChecklist}, ""},
		"imprint after a front page": {map[int]string{1: dinoChecklist, 51: dinoImprint}, "The Flash #151, The Flash #152"},
		"contents on a front page":   {map[int]string{3: dinoChecklist}, "JLA #37"},
	} {
		issues, err := printedOriginals(context.Background(), catalog, pages, read(tc.texts))
		if err != nil || describeIssues(issues) != tc.want {
			t.Errorf("%s: got %q, want %q, %v", name, describeIssues(issues), tc.want, err)
		}
	}
}

func TestDarkPage(t *testing.T) {
	dark := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	if !darkPage(dark) {
		t.Error("black page not dark")
	}

	light := imaging.New(40, 40, color.White)
	if darkPage(light) {
		t.Error("white page dark")
	}
}
