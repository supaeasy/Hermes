package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestChronologyArcs(t *testing.T) {
	ctx := context.Background()

	db, err := Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`
INSERT INTO metron_issues (gcd_id, checked_at, details) VALUES
    (1, 1, '{"storyArc":"Knightfall, Prodigal"}'), (2, 1, '');
`); err != nil {
		t.Fatal(err)
	}

	name, err := NextMetronArc(ctx, db)
	if err != nil || name != "Knightfall" {
		t.Fatalf("got %q, %v", name, err)
	}

	if err := SaveMetronArc(ctx, db, "Knightfall", []ArcIssue{
		{"Batman", 1940, "497"}, {"Detective Comics", 1937, "664"}, {"Batman", 1940, "498"},
	}); err != nil {
		t.Fatal(err)
	}

	if err := SaveMetronArc(ctx, db, "Prodigal", nil); err != nil {
		t.Fatal(err)
	}

	if _, err := NextMetronArc(ctx, db); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("arcs left: %v", err)
	}

	if arcKey("The Batman", 1940, "0497") != arcKey("batman", 1940, "497") {
		t.Fatal("keys differ")
	}
}
