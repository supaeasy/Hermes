package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// A canceled query costs the connection. Without its settings the next one
// would delete rows and leave behind everything that belongs to them.
func TestSettingsSurviveCanceledQuery(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	var count int
	if err := db.QueryRowContext(ctx, `
WITH RECURSIVE endless(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM endless)
SELECT COUNT(*) FROM endless`).Scan(&count); err == nil {
		t.Fatal("endless query finished")
	}

	for pragma, want := range map[string]string{
		"foreign_keys": "1", "busy_timeout": "5000", "synchronous": "1", "journal_mode": "wal",
	} {
		var got string
		if err := db.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil || got != want {
			t.Errorf("%s is %q, want %q (%v)", pragma, got, want, err)
		}
	}
}
