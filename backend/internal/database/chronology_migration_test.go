package database

import "testing"

// TestChronologyMigration verifies that known continuity
// identities are initialized without invented story dates.
func TestChronologyMigration(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	var count int

	err = db.QueryRow(`
SELECT COUNT(*) FROM universe_continuities
`).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 18 {
		t.Fatalf("Expected 18 continuities, got %d", count)
	}

	err = db.QueryRow(`
SELECT COUNT(*) FROM chronology_placements
`).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("Migration invented chronology placements")
	}
}

// TestChronologyDateConstraints verifies that fictional
// dates can precede the calendar epoch and remain unknown.
func TestChronologyDateConstraints(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	_, err = db.Exec(`
INSERT INTO chronology_sources (
    id, name, source_kind
)
VALUES ('test-source', 'Test fixture', 'curated')
`)

	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`
INSERT INTO chronology_placements (
    id,
    continuity_id,
    source_id,
    title,
    fictional_start_year,
    fictional_end_year,
    precision,
    source_item_key
)
VALUES (
    'valid-range',
    'star-wars-canon',
    'test-source',
    'Test comic',
    -32,
    -30,
    'range',
    'fixture-1'
)
`)

	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`
INSERT INTO chronology_placements (
    id,
    continuity_id,
    source_id,
    title,
    fictional_start_year,
    fictional_end_year,
    precision,
    source_item_key
)
VALUES (
    'invalid-range',
    'star-wars-canon',
    'test-source',
    'Test comic',
    -19,
    -32,
    'range',
    'fixture-2'
)
`)

	if err == nil {
		t.Fatal("Reversed fictional date range accepted")
	}

	_, err = db.Exec(`
INSERT INTO chronology_placements (
    id,
    continuity_id,
    source_id,
    title,
    precision,
    source_item_key
)
VALUES (
    'unknown-date',
    'marvel-earth-618',
    'test-source',
    'Unknown date comic',
    'unknown',
    'fixture-3'
)
`)

	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`
INSERT INTO chronology_placements (
    id,
    continuity_id,
    source_id,
    title,
    precision,
    source_item_key
)
VALUES (
    'invalid-exact',
    'marvel-earth-618',
    'test-source',
    'Invalid exact date',
    'exact',
    'fixture-4'
)
`)

	if err == nil {
		t.Fatal("Exact date without a year accepted")
	}
}

// TestChronologyContinuityIsolation verifies that a comic
// cannot reference an era belonging to another continuity.
func TestChronologyContinuityIsolation(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	_, err = db.Exec(`
INSERT INTO chronology_sources (
    id, name, source_kind
)
VALUES ('source', 'Test source', 'curated');

INSERT INTO continuity_eras (
    id, continuity_id, name, sort_order
)
VALUES (
    'canon-era',
    'star-wars-canon',
    'Test era',
    1
);
`)

	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`
INSERT INTO chronology_placements (
    id,
    continuity_id,
    era_id,
    source_id,
    title,
    precision,
    source_item_key
)
VALUES (
    'invalid-placement',
    'star-wars-legends',
    'canon-era',
    'source',
    'Test comic',
    'era',
    'fixture-1'
)
`)

	if err == nil {
		t.Fatal("Cross-continuity era assignment accepted")
	}
}
