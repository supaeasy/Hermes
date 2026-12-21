package lore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hermes/internal/database"
)

func TestImportStoryOrders(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	root := t.TempDir()
	write := func(name string, issues ...string) {
		t.Helper()
		var books strings.Builder
		for _, issue := range issues {
			series, number, _ := strings.Cut(issue, " #")
			books.WriteString(`<Book Series="` + series + `" Number="` + number + `" Volume="1985" Year="1985"/>`)
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("<ReadingList><Name>L</Name><Books>"+books.String()+"</Books></ReadingList>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	order := func(continuity string) string {
		t.Helper()
		var titles string
		err := db.QueryRow(`SELECT COALESCE(group_concat(title, ', '), '') FROM (
SELECT title FROM chronology_placements WHERE continuity_id = ? ORDER BY relative_order)`, continuity).Scan(&titles)
		if err != nil {
			t.Fatal(err)
		}
		return titles
	}

	for i, name := range storyOrders[1].files {
		if i == 0 {
			write(name, "Batman #1", crisis, "Batman #2")
		} else {
			write(name, "Batman #"+string(rune('2'+i)))
		}
	}
	spawn := "Image/Characters/Spawn/[Image] [1992-Present] Spawn (WEB-CBRO).cbl"
	write(spawn, "Spawn #1", "Spawn #2", "Spawn #1")

	// The second run must not change anything.
	for range 2 {
		if err := ImportStoryOrders(context.Background(), db, root); err != nil {
			t.Fatal(err)
		}
		for continuity, want := range map[string]string{
			"dc-pre-crisis":  "Batman #1, " + crisis,
			"dc-post-crisis": "Batman #2, Batman #3, Batman #4, Batman #5, Batman #6, Batman #7, Batman #8",
			"spawn-universe": "Spawn #1, Spawn #2, Spawn #1",
			"dc-new-52":      "",
		} {
			if got := order(continuity); got != want {
				t.Fatalf("%s: got %q, want %q", continuity, got, want)
			}
		}
	}

	write(spawn, "Spawn #2", "Spawn #1")
	if err := ImportStoryOrders(context.Background(), db, root); err != nil {
		t.Fatal(err)
	}
	if got := order("spawn-universe"); got != "Spawn #2, Spawn #1" {
		t.Fatalf("after update: %q", got)
	}
}
