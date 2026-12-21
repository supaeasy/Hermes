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

	// Timeline issues wait behind the library and skip known arcs.
	if added, err := QueueTimelineIssues(ctx, db, "c", []TimelineIssue{
		{10, "Batman", 1940, "497"}, {11, "Batman", 1940, "500"},
	}); err != nil || added != 2 {
		t.Fatalf("queued %d, %v", added, err)
	}

	if _, err := db.Exec(`
INSERT INTO metron_issues (gcd_id) VALUES (3);
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('b', 'b', '/c/b.cbz', 'b.cbz', 'cbz', 1, 1, 'default');
INSERT INTO metron_issue_books (book_id, gcd_id) VALUES ('b', 3);`); err != nil {
		t.Fatal(err)
	}

	if id, err := NextMetronIssue(ctx, db); err != nil || id != 3 {
		t.Fatalf("library issue not first: %d, %v", id, err)
	}

	for id, want := range map[int64]bool{10: true, 11: false, 3: false} {
		if covered, err := CoveredByArc(ctx, db, id); err != nil || covered != want {
			t.Errorf("issue %d covered %v, %v", id, covered, err)
		}
	}

	if progress, err := GetTimelineProgress(ctx, db, "c"); err != nil || progress.Issues != 2 || progress.Checked != 0 {
		t.Fatalf("progress %+v, %v", progress, err)
	}

	if arcKey("The Batman", 1940, "0497") != arcKey("batman", 1940, "497") {
		t.Fatal("keys differ")
	}
}
