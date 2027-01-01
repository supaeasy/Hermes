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
		"DC Comics - JLA No 59 2001 HYBRID COMIC eBook-21A1.pdf":                                 "jla|59|2001||",
		"Spawn Nr. 12.pdf":                                                                       "spawn|12|0||",
		"Action Comics 0231 (2013) (digital-Empire).cbr":                                         "action comics|231|2013||en",
		"Batman.und.Superman.Identity.Crisis.1v7.(Deutsch).pdf":                                  "batman superman identity crisis|1|0||de",
		"LTB_001_-_Der_Kolumbusfalter__(Ehapa_1967)_(Nachdruck_1981).cbr":                        "lustiges taschenbuch|1|1967|ehapa|de",
		"ltb045.cbz":              "lustiges taschenbuch|45|0||",
		"LTB Enten-Edition 5.cbz": "lustiges taschenbuch enten edition|5|0||",
		"(Panini) 2012.cbr":       "2012||0|panini|de",

		"Green Arrow 000 (2012) (Digital) (Zone-Empire).cbr": "green arrow|0|2012||en",
		"Green Arrow 00232 (2013) (Digital).cbr":             "green arrow|23.2|2013||en",
		"Earth 2 003 (2012) (Digital) (Kingpin-Empire).cbr":  "earth 2|3|2012||en",
		"Earth 2 08 (2012) (Two Covers).cbr":                 "earth 2|8|2012||",
		"Earth 2 10 (2013).cbr":                              "earth 2|10|2013||",
		"Earth 2 - World's End 005 (2014).cbr":               "earth 2 worlds end|5|2014||",
		"Team 7 000 (2012) (2 Covers) (Digital) (1920).cbr":  "team 7|0|2012||en",
		"Convergence 01v.05 (Panini 2016)(GurkJok).cbr":      "convergence|1|2016|panini|de",
		"Worlds-Finest-03.cbr":                               "worlds finest|3|0||",
		"Aquaman.Rebirth.01.cbz":                             "aquaman rebirth|1|0||",
		"[Zone-Empire] Batman 012 2012 [Digital].cbr":        "batman|12|2012||en",
		"Batman - Noel [Digital] [Zone]-Empire.cbr":          "batman noel||0||en",
		"Batman - Noel Digital Zone-Empire.cbr":              "batman noel||0||en",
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

// The year in a name says when the issue appeared.
func TestYearRank(t *testing.T) {
	year := func(y int) *int { return &y }

	candidates := []offline.CoverCandidate{
		{IssueID: 1, Number: "12", StartYear: year(2012), Date: "2015-01-00"},
		{IssueID: 2, Number: "12", StartYear: year(1988), Date: "1989-01-00"},
		{IssueID: 3, Number: "12", StartYear: year(2011), Date: "2012-10-00"},
		{IssueID: 4, Number: "1.2", StartYear: year(2011), Date: "2012-10-00"},
	}

	q := query{number: "12", other: "1.2", year: 2012}
	ranked := q.rank(candidates, map[int64]bool{})

	for i, want := range []int64{3, 4, 1, 2} {
		if ranked[i].IssueID != want {
			t.Fatalf("place %d: issue %d, want %d", i+1, ranked[i].IssueID, want)
		}
	}
}

func TestTitleAfterNumber(t *testing.T) {
	for name, want := range map[string]string{
		"LTB_131_-_60_Jahre_Mickey.cbr":         "131",
		"LTB_021_-_7-0_fuer_Onkel_Dagobert.cbr": "21",
		"LTB_300_-_300_(c2c).cbr":               "300",
		"JLA 11 - 15 (1997) (Digital).cbz":      reasonRange,
	} {
		q, got := parseName(name)
		if got == "" {
			got = q.number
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
INSERT INTO series VALUES (140, 'Secret Origins', 1, 2014, 0, 25, ''), (141, 'Secret Origins', 1, 2015, 0, 25, 'collected edition'),
    (142, 'Justice League of America', 1, 2015, 0, 25, ''), (143, 'Convergence Justice League of America', 1, 2015, 0, 25, ''),
    (144, 'DC Comics Presents', 1, 1978, 0, 25, ''), (145, 'The Kingdom', 1, 1999, 0, 25, ''),
    (146, 'The Kingdom: Offspring', 1, 1999, 0, 25, ''), (147, 'Gog (Villains)', 1, 1998, 0, 25, ''),
    (148, 'Superboy / Risk Double-Shot', 1, 1998, 0, 25, ''), (149, 'Justice League of America', 1, 2013, 0, 25, ''),
    (150, 'Teen Titans', 1, 2011, 0, 25, ''), (151, 'Justice League of America', 1, 2017, 0, 25, '');
INSERT INTO issues VALUES (1401, 140, '1', '', '2014-06-00', '', NULL, 1), (1411, 141, '1', '', '2015-06-00', '', NULL, 1),
    (1421, 142, '1', '', '2015-08-00', '', NULL, 1), (1431, 143, '1', '', '2015-06-00', '', NULL, 1),
    (1432, 143, '2', '', '2015-07-00', '', NULL, 2), (1441, 144, '26', '', '1980-10-00', '', NULL, 26),
    (1451, 145, '1', '', '1999-02-00', '', NULL, 1), (1452, 145, '2', '', '1999-02-00', '', NULL, 2),
    (1461, 146, '1', '', '1999-02-00', '', NULL, 1), (1471, 147, '1', '', '1998-02-00', '', NULL, 1),
    (1481, 148, '1', '', '1998-02-00', '', NULL, 1), (1491, 149, '7.4', '', '2013-11-00', '', NULL, 1),
    (1501, 150, '22', '', '2013-09-00', '', NULL, 1), (1511, 151, '1', '', '2017-04-00', '', NULL, 1);
INSERT INTO series VALUES (156, 'Green Lantern', 1, 2005, 0, 25, ''), (157, 'Green Lantern Corps', 1, 2006, 0, 25, '');
INSERT INTO issues VALUES (1561, 156, '1', '', '2005-06-00', '', NULL, 1), (1571, 157, '1', '', '2009-04-00', '', NULL, 1),
    (1572, 157, '2', '', '2009-05-00', '', NULL, 2), (1573, 157, '3', '', '2009-06-00', '', NULL, 3);
INSERT INTO series VALUES (155, 'Wild!', 1, 2003, 0, 25, '');
INSERT INTO issues VALUES (1554, 155, '4', '', '', '', NULL, 4), (1555, 155, '5', '', '2003-06-00', '', NULL, 5);
INSERT INTO issues VALUES (801, 80, '1', '', '1999-11-00', '', NULL, 1),
    (802, 80, '2', '', '1999-12-00', '', NULL, 2), (803, 80, '3', '', '2000-01-00', '', NULL, 3);
INSERT INTO series VALUES (160, 'Batman / Superman: World''s Finest', 1, 2022, 0, 25, ''),
    (161, 'Wonder Woman', 1, 2012, 0, 25, 'collected edition'), (162, 'Wonder Woman', 1, 2011, 0, 25, ''),
    (163, 'Action Comics', 1, 1938, 0, 25, ''), (164, 'Action Comics', 1, 2011, 0, 25, '');
INSERT INTO issues VALUES (1601, 160, '1', '', '2022-05-00', '', NULL, 1), (1602, 160, '2', '', '2022-06-00', '', NULL, 2),
    (1611, 161, '1', 'Blood', '2012-07-00', '', NULL, 1), (1612, 161, '2', 'Guts', '2013-01-00', '', NULL, 2),
    (1621, 162, '1', '', '2011-11-00', '', NULL, 1), (1631, 163, '231', '', '1957-08-00', '', NULL, 231),
    (1641, 164, '23.1', '', '2013-11-00', '', NULL, 1);
INSERT INTO series VALUES (170, 'Lustiges Taschenbuch', 2, 1967, 0, 22, '');
INSERT INTO issues VALUES (1701, 170, '1', '"Der Kolumbusfalter" und andere Abenteuer', '1967-10-01', '', NULL, 1);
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

func TestFindCoverCandidatesApostrophe(t *testing.T) {
	q, _ := parseName("Batman & Superman - Worlds Finest 01.cbr")

	found, err := testCatalog(t).FindCoverCandidates(context.Background(), q.tokens, q.number)
	if err != nil || len(found) != 1 || found[0].IssueID != 1601 {
		t.Fatalf("%+v, %v", found, err)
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
		"Batman Beyond #1-9 originally published":                                    "",                  // Incomplete range.
		"Secret Origins 1 (I)\nJuni 2014\nDivergence\nJuni 2015":                     "Secret Origins #1", // Not the collection of 2015.
		"In DC Comics Presents #26 (Oktober\n1980) präsentierten Autor":              "",                  // An article.
		// Text recognition lost the end of a line, but not the month.
		"Batman Beyond 2\nDezember 1999\nSaturn\nBatman Bey\nJanuar 2000": "Batman Beyond #2, Batman Beyond #3",
		"Batman Beyond 2\nDezember 1999\nBatman\nJanuar 2000":             "Batman Beyond #2",
		"Green Lantern Corps 2\nMai 2009\nGreen Lantern\nJuni 2009":       "Green Lantern Corps #2",
		"Batman Beyond 2\nDezember 1999\nBatman Beyond N°7\nJanuar 2000":  "Batman Beyond #2",  // The number of the translation.
		"Gog (Villains)\nFebruar 1998":                                    "Gog (Villains) #1", // A one-shot.
		// Only the cover is from the other issue.
		"Batman Beyond 3\nJanuar 2000\nCover von Bruce Timm, Batman Beyond 2.": "Batman Beyond #3",
		"Running Wild\n4\nMai 2003": "", // A story, see Wild! 4.
		// The catalog has no date for it, but for the next issue.
		"Wild! 4 - Mai\"2003":  "Wild! #4",
		"Wild! 4\nAugust 2003": "",
		"Wild! 4\nMai 2002":    "",
		// The title starts in the line before.
		"Convergence\nJustice League of America 1\nJuni 2015\n\nConvergence\nJustice League of America 2\nJuli 2015": "Convergence Justice League of America #1, Convergence Justice League of America #2",
	} {
		issues, _, _, err := provider.FindOriginals(context.Background(), text)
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
		"Library/DC/Hitman (1996)/Hitman Vol. 2 #1-2.cbz":         "Hitman #1, Hitman #2",
		"Batman Beyond Vol 1 #1-2,,3 (1999).cbz":                  "Batman Beyond #1, Batman Beyond #2, Batman Beyond #3",
		// The title may be the end of a longer one, and the years of the
		// range tell which Flash is meant.
		"Kingdom #1-2 (1999) + Offspring #1, The Flash Vol 2 #151-152, JLA 13.cbz": "The Kingdom #1, The Kingdom #2, The Kingdom: Offspring #1, The Flash #151, The Flash #152",
		"New Years Evil - Gog, JLA #13-13 (1997), Superboy Risk Double-Shot.cbz":   "Gog (Villains) #1, JLA #13, Superboy / Risk Double-Shot #1",
	} {
		issues, err := worker.namedIssues(context.Background(), name)
		if got := describeIssues(issues); err != nil || got != want {
			t.Errorf("%s: got %q, want %q, %v", name, got, want, err)
		}
	}
}

// A collection keeps its contents when it is checked again, and gets
// them back if they were lost.
func TestCollectionContents(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('hitman', 'Hitman', '/c/H.cbz', 'Library/DC/Hitman (1996)/Hitman #1-2.cbz', 'cbz', 5, 7, 'default')`); err != nil {
		t.Fatal(err)
	}

	worker := Worker{db: db, provider: testCatalog(t)}
	ctx := context.Background()

	check := func(version string) {
		t.Helper()

		if err := database.SaveCoverMatch(ctx, db, database.CoverMatch{
			BookID: "hitman", Modified: 7, Size: 5, Version: version, Reason: reasonRange,
		}); err != nil {
			t.Fatal(err)
		}
	}

	check("1")

	for range 2 {
		if err := worker.linkCollections(ctx); err != nil {
			t.Fatal(err)
		}

		check("2")

		if _, _, err := database.NextBookForContents(ctx, db, worker.contentsVersion()); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("contents looked up again: %v", err)
		}

		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM collected_edition_issues
WHERE json_extract(reference_json, '$.startYear') = 1996`).Scan(&count); err != nil || count != 2 {
			t.Fatalf("%d issues, %v", count, err)
		}

		if _, err := db.Exec(`DELETE FROM collected_editions`); err != nil {
			t.Fatal(err)
		}
	}
}

// Issues entered by hand are checked against the catalog.
func TestEnteredIssues(t *testing.T) {
	provider := testCatalog(t)
	year := 1998
	known := []database.ComicReference{{Series: "Odd", Number: "1 [B]", NumberKind: "issue", StartYear: &year}}

	for text, want := range map[string]string{
		"Batman Beyond (1999) #1-2, 3\n\n lobo #1 ": "Batman Beyond #1, Batman Beyond #2, Batman Beyond #3, Lobo #1",
		"The Flash (1987) #151 & 152":               "The Flash #151, The Flash #152",
		"JLA #37\nJLA (1997) #37, #013":             "JLA #37, JLA #13",
		"The Kingdom: Offspring (1999)":             "The Kingdom: Offspring #1", // A one-shot.
		"Justice League of America (2013) #7.4":     "Justice League of America #7.4",
		"Odd (1998) #1 [B]":                         "Odd #1 [B]", // Known before.
		"The Flash #151":                            `Several series fit "The Flash #151". Add the start year: 1987, 1959`,
		"Lobo (1990) #1":                            `The catalog does not list "Lobo (1990) #1". Series with this title began in: 1993`,
		"JLA (1997)":                                `Add the issue numbers to "JLA (1997)", such as #1-2`,
		"Unknown #1":                                `The catalog has no series for "Unknown #1"`,
		"JLA #37 (I)":                               `Unreadable line: "JLA #37 (I)"`,
		"JLA #37-13":                                `Unreadable line: "JLA #37-13"`,
		" \n":                                       "Enter at least one issue",
	} {
		issues, err := provider.NamedIssues(context.Background(), text, known)

		got := describeIssues(issues)
		if err != nil {
			got = err.Error()
		}

		if got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}

		// The editor shows saved issues, so they must be readable again.
		for _, issue := range issues {
			name := offline.NameIssue(issue.Comic)
			if again, err := provider.NamedIssues(context.Background(), name, known); err != nil || describeIssues(again) != describeIssues([]database.CollectedIssue{issue}) {
				t.Errorf("%q read as %q, %v", name, describeIssues(again), err)
			}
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

	// The German issue contains the original one. An earlier, different
	// lookup in the catalog is replaced.
	start := 1993
	if err := database.SaveCollectedEdition(db, database.CollectedEdition{
		BookID: "lobo", Source: "Grand Comics Database 2026-12-15", Reference: "file:LOBO#001.cbr",
		SourceModified: 7, SourceSize: 5, Issues: []database.CollectedIssue{
			{Comic: database.ComicReference{Series: "Lobo", Number: "9", NumberKind: "issue", StartYear: &start}},
		},
	}); err != nil {
		t.Fatal(err)
	}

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

	results, err := worker.Results(ctx, true)
	if err != nil || len(results) != 1 || results[0].Series != "Lobo" || results[0].Contents != "Lobo #1" {
		t.Fatalf("results: %+v, %v", results, err)
	}

	// Issues entered by hand survive a new lookup until they are removed.
	if err := database.SaveCollectedEdition(db, database.CollectedEdition{
		BookID: "lobo", Source: database.ManualContents, Reference: "file:LOBO#001.cbr",
		SourceModified: 7, SourceSize: 5, Issues: []database.CollectedIssue{
			{Comic: database.ComicReference{Series: "Lobo", Number: "9", NumberKind: "issue", StartYear: &start}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	contents := func(want string) {
		t.Helper()

		if err := worker.linkNext(ctx); err != nil {
			t.Fatal(err)
		}

		if results, err := worker.Results(ctx, true); err != nil || len(results) != 1 || results[0].Contents != want {
			t.Fatalf("contents: %+v, %v, want %s", results, err, want)
		}
	}

	if _, err := db.Exec(`UPDATE cover_matches SET contents = NULL`); err != nil {
		t.Fatal(err)
	}

	contents("Lobo #9")

	if err := database.RestoreAutomaticContents(ctx, db, "lobo"); err != nil {
		t.Fatal(err)
	}

	contents("Lobo #1")

	// Issues found automatically are not removed.
	if err := database.RestoreAutomaticContents(ctx, db, "lobo"); err != nil {
		t.Fatal(err)
	}

	if err := worker.linkNext(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("automatic contents reset: %v", err)
	}

	// A series without US issues is not read, and no original is missing.
	if err := database.SaveCoverMatch(ctx, db, database.CoverMatch{
		BookID: "lobo", Modified: 7, Size: 5, Version: "x", IssueID: 1701,
		Series: "Lustiges Taschenbuch", Number: "1", Publisher: "Egmont Ehapa", Language: "de",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`DELETE FROM collected_editions; UPDATE cover_matches SET contents = NULL`); err != nil {
		t.Fatal(err)
	}

	if err := worker.linkNext(ctx); err != nil {
		t.Fatal(err)
	}

	if none, err := database.HasNoOriginals(ctx, db, "lobo"); err != nil || !none {
		t.Fatalf("original issues of a German series expected: %v", err)
	}

	// Unsuccessful results can be repeated, matches stay.
	if count, err := worker.Retry(); err != nil || count != 0 {
		t.Fatalf("retry removed %d matches, %v", count, err)
	}

	// Recognition alone settles that this series has no originals.
	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('ltb', 'LTB 1', '/c/LTB 1.cbr', 'LTB 1.cbr', 'cbr', 5, 7, 'default');
INSERT INTO book_metadata (book_id, title, source, source_modified, source_size)
VALUES ('ltb', 'LTB 1', 'filename', 7, 5);
`); err != nil {
		t.Fatal(err)
	}

	cover.Reset()
	jpeg.Encode(&cover, artwork(1), nil)

	if err := os.WriteFile(thumbnail.CoverPath("ltb", 7, 5), cover.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := worker.step(ctx, ""); err != nil {
		t.Fatal(err)
	}

	if none, err := database.HasNoOriginals(ctx, db, "ltb"); err != nil || !none {
		t.Fatalf("recognised comic still to be linked: %v", err)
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
	issues, _, err := catalog.FindPublishedIn(context.Background(), notice+"\n"+notice)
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

	if issues, _, err := catalog.FindPublishedIn(context.Background(), "Originally published as HITMAN #1."); err != nil || len(issues) != 0 {
		t.Fatalf("without a year: %v, %v", issues, err)
	}

	// The imprint of Dino comics, with story titles after the numbers.
	issues, _, err = catalog.FindPublishedIn(context.Background(), dinoImprint)
	if err != nil || describeIssues(issues) != "The Flash #151, The Flash #152" || *issues[0].Comic.StartYear != 1987 {
		t.Fatalf("Dino imprint: %v, %v", describeIssues(issues), err)
	}

	// Tesseract reads the J of the italic "US-JLA" as a slash.
	issues, _, err = catalog.FindPublishedIn(context.Background(), `Published under license from DC Comics, Reprints
US-/LA #13 “Rock Of Ages, Part 4 (of 6): Wasteland” (1997) and US-Teen Titans #9 “The Lost World of
Skartaris, Part ı (of 3)” (1997).
Copyright © 1998 DC Comics., All Rights reserved.`)
	if err != nil || describeIssues(issues) != "JLA #13, Teen Titans #9" {
		t.Fatalf("misread JLA: %v, %v", describeIssues(issues), err)
	}

	// Panini names the American publisher, and the title goes on in the
	// next line.
	issues, _, err = catalog.FindPublishedIn(context.Background(), `Originally published by DC Comics in the U.S. as CONVERGENCE
JUSTICE LEAGUE OF AMERICA #1-2. Original U.S. editors: Brittany Holzherr, Marie Javins. Copyright © 2015, 2016 DC Comics.`)
	if err != nil || describeIssues(issues) != "Convergence Justice League of America #1, Convergence Justice League of America #2" {
		t.Fatalf("Panini notice: %v, %v", describeIssues(issues), err)
	}

	// The series of the named year goes before the one of the year after,
	// and the FSC label is not part of a title.
	issues, complete, err := catalog.FindPublishedIn(context.Background(), `Originally published by DC Comics in theU.S. as JUSTICE LEAGUE MIX OF
AMERICA #1. Copyright © 2015, 2016 DC Comics.`)
	if err != nil || !complete || describeIssues(issues) != "Justice League of America #1" || *issues[0].Comic.StartYear != 2015 {
		t.Fatalf("named year: %v, %v, %v", describeIssues(issues), complete, err)
	}

	// The FSC label stands within the notice, and the catalog has a longer
	// title for the one-shot.
	issues, complete, err = catalog.FindPublishedIn(context.Background(), `Originally published by DC Comics in the U.S_as BATMAN:
MIX
BEYOND #2, SUPERBOY RISK #1. Copyright © Paper from
1998, 1999 DC Comics. responsible sources`)
	if err != nil || !complete || describeIssues(issues) != "Batman Beyond #2, Superboy / Risk Double-Shot #1" {
		t.Fatalf("FSC label: %v, %v, %v", describeIssues(issues), complete, err)
	}

	// Text recognition may lose a comma.
	issues, complete, err = catalog.FindPublishedIn(context.Background(), `Originally published by DC Comics in the U.S. as JUSTICE LEAGUE OF
AMERICA #7.4 TEEN TITANS #22. Copyright © 2013, 2014 DC Comics.`)
	if err != nil || !complete || describeIssues(issues) != "Justice League of America #7.4, Teen Titans #22" {
		t.Fatalf("lost comma: %v, %v, %v", describeIssues(issues), complete, err)
	}

	// One-shots have no number, and "The Kingdo" is a misprint.
	issues, _, err = catalog.FindPublishedIn(context.Background(), `Reprints US-New Year´s Evil: Gog „The road to hell“ (1998),
The Kingdo #1 „Never Ending, Never Slaughter“, The Kingdom: Offspring „Flexibility“, The Kingdom: Planet Krypton
„Haunted“ & The Kingdom #2 „Mighty rivers“ (all 1999), Superboy/Risk Double-Shot ı. Copyright © 2000 DC Comics.`)
	if err != nil || describeIssues(issues) != "Gog (Villains) #1, The Kingdom #1, The Kingdom: Offspring #1, The Kingdom #2, Superboy / Risk Double-Shot #1" {
		t.Fatalf("one-shots: %v, %v", describeIssues(issues), err)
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
	if issues, dated, _, err := catalog.FindOriginals(context.Background(), dinoChecklist); err != nil || len(dated) != 0 || describeIssues(issues) != "JLA #37" {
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
		issues, err := printedOriginals(context.Background(), catalog, 52, pages, read(tc.texts))
		if err != nil || describeIssues(issues) != tc.want {
			t.Errorf("%s: got %q, want %q, %v", name, describeIssues(issues), tc.want, err)
		}
	}
}

// The texts keep their order, and a failed mode does not lose the others.
func TestTextReader(t *testing.T) {
	for name, tc := range map[string]struct {
		script, want string
		fails        bool
	}{
		"all":  {"[ $6 = 3 ] && sleep 0.2; echo $6$8", "3\n\n11\n\n11thresholding_method=2\n\n", false},
		"some": {"[ $6 = 3 ] && exit 1; echo $6$8", "11\n\n11thresholding_method=2\n\n", false},
		"none": {"exit 1", "", true},
	} {
		dir := t.TempDir()
		script := "#!/bin/sh\ncat > /dev/null\n" + tc.script + "\n"
		if err := os.WriteFile(filepath.Join(dir, "tesseract"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}

		t.Setenv("PATH", dir+":/usr/bin:/bin")

		if text, err := newTextReader()(context.Background(), []byte("page")); text != tc.want || (err != nil) != tc.fails {
			t.Errorf("%s: got %q, %v", name, text, err)
		}
	}
}

// A table of contents ends the reading, and an unreadable page does
// not keep the others from being read.
func TestPrintedOriginalsPages(t *testing.T) {
	catalog := testCatalog(t)
	unreadable := errors.New("signal: killed")

	for name, tc := range map[string]struct {
		texts map[int]string
		want  string
		read  int
		err   error
	}{
		"contents":       {map[int]string{1: "Lobo 1\nDezember 1993"}, "Lobo #1", 1, nil},
		"date elsewhere": {map[int]string{1: "Dezember 1993\nLobo 1"}, "Lobo #1", 4, nil},
		"incomplete notice": {map[int]string{1: "Teen Titans 22\nSeptember 2013\nLobo 1\nOriginally published in the U.S. as " +
			"JUSTICE LEAGUE OF AMERICA #7.4, TEFN TITAMS #22. Copyright © 2013"}, "Justice League of America #7.4, Teen Titans #22", 1, nil},
		// Three issues do not fit into 51 pages.
		"previews": {map[int]string{1: "Batman Beyond 2\nDezember 1999\nOriginally published in the U.S. as " +
			"BATMAN BEYOND #2, HITMAN #1-2. Copyright © 1996, 1999"}, "Batman Beyond #2", 1, nil},
		"unreadable, imprint": {map[int]string{1: "unreadable", 3: dinoImprint}, "The Flash #151, The Flash #152", 3, nil},
		"unreadable":          {map[int]string{1: "unreadable"}, "", 4, unreadable},
	} {
		read := 0

		issues, err := printedOriginals(context.Background(), catalog, 51, []int{1, 2, 3, 50}, func(page int) (string, error) {
			read++
			if tc.texts[page] == "unreadable" {
				return "", unreadable
			}

			return tc.texts[page], nil
		})

		if err != tc.err || describeIssues(issues) != tc.want || read != tc.read {
			t.Errorf("%s: got %q after %d pages, want %q after %d, %v", name, describeIssues(issues), read, tc.want, tc.read, err)
		}
	}
}

// Translations differ from the original by single pages and leave out
// backup stories.
func TestReprintedIssues(t *testing.T) {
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
CREATE TABLE series (id INTEGER PRIMARY KEY, name TEXT, publisher_id INTEGER,
    year_began INTEGER, year_began_uncertain INTEGER, language_id INTEGER, publishing_format TEXT);
INSERT INTO series VALUES (1, 'JLA', NULL, 1997, 0, 25, ''), (2, 'JLA', NULL, 1997, 0, 22, ''),
    (3, 'JLA Album', NULL, 1996, 0, 22, '');
CREATE TABLE issues (id INTEGER PRIMARY KEY, series_id INTEGER, number TEXT, title TEXT,
    key_date TEXT, valid_isbn TEXT, variant_of_id INTEGER, sort_code INTEGER);
INSERT INTO issues VALUES (10, 1, '10', '', '1997-10-00', '', NULL, 1), (11, 1, '11', '', '1997-11-00', '', NULL, 2),
    (12, 1, '12', '', '1997-12-00', '', NULL, 3), (13, 1, '13', '', '1998-01-00', '', NULL, 4),
    (14, 1, '14', '', '1998-02-00', '', NULL, 5), (30, 3, '1', '', '1996-01-00', '', NULL, 1),
    (20, 2, '1', '', '1999-01-00', '', NULL, 1);
CREATE TABLE stories (id INTEGER PRIMARY KEY, issue_id INTEGER, type_id INTEGER, page_count NUMERIC, page_count_uncertain INTEGER);
INSERT INTO stories VALUES (100, 10, 19, 22, 0), (110, 11, 19, 28, 0), (111, 11, 19, 6, 0), (120, 12, 19, 48, 0),
    (130, 13, 19, 6, 0), (131, 13, 19, 22, 0), (140, 14, 19, 22, 0), (141, 14, 19, NULL, 0), (300, 30, 19, 22, 0),
    (200, 20, 19, 21, 0), (201, 20, 19, 28, 0), (202, 20, 19, 24, 0), (203, 20, 19, 6, 0), (204, 20, 19, 22, 0),
    (205, 20, 19, 22, 0);
CREATE TABLE reprints (id INTEGER PRIMARY KEY, origin_id INTEGER, target_id INTEGER,
    origin_issue_id INTEGER, target_issue_id INTEGER, notes TEXT);
INSERT INTO reprints VALUES
    (1, 100, 200, 10, 20, ''), -- One page less.
    (2, 110, 201, 11, 20, ''), -- Without the backup story.
    (3, 120, 202, 12, 20, ''), -- The first half only.
    (4, 130, 203, 13, 20, ''), -- The backup story only.
    (5, 140, 204, 14, 20, ''), -- Another story of unknown length.
    (6, 300, 205, 30, 20, ''); -- An earlier German edition.
`); err != nil {
		t.Fatal(err)
	}

	db.Close()

	provider, err := offline.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer provider.Close()

	issues, _, err := provider.ReprintedIssues(context.Background(), 20)
	if err != nil || describeIssues(issues) != "JLA #10, JLA #11" {
		t.Fatalf("got %q, %v", describeIssues(issues), err)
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
