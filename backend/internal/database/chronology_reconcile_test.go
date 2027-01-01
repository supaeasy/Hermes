package database

import "testing"

// TestChronologyReconcileIdle verifies that unchanged
// catalogues do not repeatedly perform matching work.
func TestChronologyReconcileIdle(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	for i := 0; i < 2; i++ {
		count, err := ReconcileChronologyMatches(db)

		if err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Fatalf("Unexpected reconciliation: %d", count)
		}
	}

	var dirty bool

	err = db.QueryRow(`
SELECT dirty
FROM chronology_matching_state
WHERE id = 1
`).Scan(&dirty)

	if err != nil {
		t.Fatal(err)
	}

	if dirty {
		t.Fatal("Empty catalogue remained dirty")
	}
}

// TestChronologyReconcileMissing verifies imported
// fictional placements receive persistent match results.
func TestChronologyReconcileMissing(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	if _, err := ReconcileChronologyMatches(db); err != nil {
		t.Fatal(err)
	}

	input := chronologyImportFixture()

	if _, err := ImportChronology(db, input); err != nil {
		t.Fatal(err)
	}

	count, err := ReconcileChronologyMatches(db)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf("Expected one placement, got %d", count)
	}

	var status string
	var candidates int
	var fictionalYear int

	err = db.QueryRow(`
SELECT
    r.status,
    r.candidate_count,
    p.fictional_start_year
FROM chronology_match_results r
JOIN chronology_placements p
    ON p.id = r.placement_id
`).Scan(
		&status,
		&candidates,
		&fictionalYear,
	)

	if err != nil {
		t.Fatal(err)
	}

	if status != "missing" ||
		candidates != 0 ||
		fictionalYear != -19 {
		t.Fatal("Incorrect match status or modified lore date")
	}

	count, err = ReconcileChronologyMatches(db)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("Unchanged chronology was matched again")
	}
}

// TestChronologyReconcileInvalidation verifies catalogue
// invalidation schedules a new matching pass.
func TestChronologyReconcileInvalidation(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	input := chronologyImportFixture()

	if _, err := ImportChronology(db, input); err != nil {
		t.Fatal(err)
	}

	if _, err := ReconcileChronologyMatches(db); err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`
UPDATE chronology_placements
SET issue_number = '2'
`)

	if err != nil {
		t.Fatal(err)
	}

	var dirty bool

	err = db.QueryRow(`
SELECT dirty
FROM chronology_matching_state
WHERE id = 1
`).Scan(&dirty)

	if err != nil {
		t.Fatal(err)
	}

	if !dirty {
		t.Fatal("Reference change did not invalidate matching")
	}

	count, err := ReconcileChronologyMatches(db)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf("Expected one refreshed placement, got %d", count)
	}
}

// Linking another comic must not empty the timeline until the next
// comparison.
func TestChronologyKeepsMatchesWhilePending(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := ImportChronology(db, chronologyImportFixture()); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('fan', 'Fan Edition', '/fan.cbz', 'fan.cbz', 'cbz', 5, 7, 'default');
INSERT INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES ('fan', 'Entered by hand', 'file:fan.cbz', 7, 5);
INSERT INTO collected_edition_issues (book_id, position, match_key, reference_json)
VALUES ('fan', 1, 'key', '{"series":"Example Series","number":"1","numberKind":"issue","startYear":2020,"publicationYear":2019}');
`); err != nil {
		t.Fatal(err)
	}

	owned := func(pending bool) {
		t.Helper()

		page, err := GetChronologyByMode(db, "star-wars-canon", 10, 0, "", "collection")
		if err != nil {
			t.Fatal(err)
		}

		if page.Total != 1 || len(page.Nodes) != 1 || page.Nodes[0].BookID == nil ||
			page.Continuity.MatchedCount != 1 || page.MatchingPending != pending {
			t.Fatalf("pending %v: %+v", pending, page)
		}
	}

	if _, err := ReconcileChronologyMatches(db); err != nil {
		t.Fatal(err)
	}
	owned(false)

	if _, err := db.Exec(`UPDATE collected_editions SET updated_at = 1`); err != nil {
		t.Fatal(err)
	}
	owned(true)
}

// A finished comic is finished in the timeline too, although the reading
// orders keep their own progress for the same issue.
func TestChronologyShowsFinishedComics(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := ImportChronology(db, chronologyImportFixture()); err != nil {
		t.Fatal(err)
	}

	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}

	exec(`
INSERT INTO users (id, username, password_hash, role) VALUES ('reader', 'reader', 'fixture', 'reader');
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('fan', 'Fan Edition', '/fan.cbz', 'fan.cbz', 'cbz', 5, 7, 'default');
INSERT INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES ('fan', 'Entered by hand', 'file:fan.cbz', 7, 5);
INSERT INTO collected_edition_issues (book_id, position, match_key, reference_json)
VALUES ('fan', 1, 'key', '{"series":"Example Series","number":"1","numberKind":"issue","startYear":2020,"publicationYear":2019}');
INSERT INTO issue_identities (id, reference_json)
SELECT p.id, json_object('series',p.series_name,'number',p.issue_number,'numberKind',p.number_kind,'publisher',p.publisher,'startYear',p.series_start_year,'runVolume',p.run_volume,'publicationYear',p.publication_year)
FROM chronology_placements p;
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed) VALUES ('reader', 'fan', 24, 0);
`)

	if _, err := ReconcileChronologyMatches(db); err != nil {
		t.Fatal(err)
	}

	check := func(completed bool, page int) {
		t.Helper()

		result, err := GetChronologyByModeForUser("reader", db, "star-wars-canon", 10, 0, "", "collection")
		if err != nil {
			t.Fatal(err)
		}

		if len(result.Nodes) != 1 || result.Nodes[0].IssueID == "" ||
			result.Nodes[0].Completed != completed || result.Nodes[0].CurrentPage != page {
			t.Fatalf("want completed %v, page %d: %+v", completed, page, result.Nodes)
		}
	}

	// Inside a collection.
	check(false, 0)
	exec(`UPDATE user_reading_progress SET completed = 1`)
	check(true, 0)

	// A comic of its own.
	exec(`DELETE FROM chronology_collected_matches`)
	check(true, 24)
	exec(`UPDATE user_reading_progress SET completed = 0`)
	check(false, 24)
	exec(`INSERT INTO user_issue_progress (user_id, issue_id, completed) SELECT 'reader', id, 1 FROM issue_identities`)
	check(true, 24)
}

// Sources disagree about the spaces around a slash. Keys stored by an
// older version are brought in line when the library is opened.
func TestChronologyMatchesSlashedSeries(t *testing.T) {
	path := t.TempDir() + "/hermes.db"

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := ImportChronology(db, chronologyImportFixture()); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
UPDATE chronology_placements SET series_name = 'Superman/Batman' WHERE series_name = 'Example Series';
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('fan', 'Fan Edition', '/fan.cbz', 'fan.cbz', 'cbz', 5, 7, 'default');
INSERT INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES ('fan', 'Entered by hand', 'file:fan.cbz', 7, 5);
INSERT INTO collected_edition_issues (book_id, position, match_key, reference_json)
VALUES ('fan', 1, 'superman / batman' || char(0) || '1', '{"series":"Superman / Batman","number":"1","numberKind":"issue","startYear":2020,"publicationYear":2019}');
`); err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if db, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var key string
	if err := db.QueryRow(`SELECT match_key FROM collected_edition_issues`).Scan(&key); err != nil {
		t.Fatal(err)
	}

	if key != chronologyCandidateKey("Superman / Batman", "1") || key != chronologyCandidateKey("Superman/Batman", "1") {
		t.Fatalf("unexpected key %q", key)
	}

	if _, err := ReconcileChronologyMatches(db); err != nil {
		t.Fatal(err)
	}

	page, err := GetChronologyByMode(db, "star-wars-canon", 10, 0, "", "collection")
	if err != nil {
		t.Fatal(err)
	}

	if len(page.Nodes) != 1 || page.Nodes[0].BookID == nil {
		t.Fatalf("not matched: %+v", page)
	}

	if arcKey("Superman/Batman", 2003, "36") != arcKey("Superman / Batman", 2003, "36") {
		t.Fatal("story arcs keep the spaces")
	}
}

func TestSeriesSpellings(t *testing.T) {
	for _, same := range [][]string{
		{"Green Lantern: Sinestro Corps Special", "Green Lantern Sinestro Corps Special", "Sinestro Corps Special"},
		{"Tales of the Sinestro Corps: Superman-Prime", "Tales of the Sinestro Corps: Superman Prime"},
		{"Batman: Blackgate, Isle of Men", "Batman: Blackgate - Isle of Men"},
	} {
		for _, other := range same[1:] {
			if arcKey(same[0], 2007, "1") != arcKey(other, 2007, "1") {
				t.Errorf("%q and %q differ in story arcs", same[0], other)
			}

			year := 2007
			match, _ := matchWithCollectedEditions(
				ComicReference{Series: other, Number: "1", NumberKind: "unknown", StartYear: &year, PublicationYear: &year},
				[]ComicMatchCandidate{{BookID: "book", Series: same[0], Number: "1", NumberKind: "issue", StartYear: &year, PublicationYear: &year}},
				nil, true,
			)

			if match.Status != "matched" {
				t.Errorf("%q does not match %q: %s", other, same[0], match.Status)
			}
		}
	}

	for _, pair := range [][2]string{
		{"Spider-Man", "Spider Man"},
		{"Green Lantern", "Green Lantern Corps"},
		{"Green Lantern", "Sinestro Corps Special"},
	} {
		if normalizeComicSeries(pair[0]) == normalizeComicSeries(pair[1]) {
			t.Errorf("%q and %q are the same", pair[0], pair[1])
		}
	}
}

func TestMigrateMatchKeys(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('german', 'German', '/german.cbz', 'german.cbz', 'cbz', 5, 7, 'default');
INSERT INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES ('german', 'Entered by hand', 'file:german.cbz', 7, 5);
INSERT INTO collected_edition_issues (book_id, position, match_key, reference_json) VALUES
('german', 1, 'sinestro corps special' || char(0) || '1', '{"number":"1"}'),
('german', 2, 'spawn: godslayer' || char(0) || '1, 2', '{"number":"2"}');
`); err != nil {
		t.Fatal(err)
	}

	// The second run must find nothing left to change.
	for range 2 {
		if err := migrateMatchKeys(db); err != nil {
			t.Fatal(err)
		}

		for position, want := range map[int]string{
			1: "green lantern sinestro corps special\x001",
			2: "spawn godslayer\x001, 2",
		} {
			var key string
			if err := db.QueryRow(`SELECT match_key FROM collected_edition_issues WHERE position = ?`, position).Scan(&key); err != nil {
				t.Fatal(err)
			}

			if key != want {
				t.Errorf("unexpected key %q", key)
			}
		}
	}
}
