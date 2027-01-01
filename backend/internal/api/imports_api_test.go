package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"hermes/internal/metadata"
)

// A new comic that the library already holds waits until an administrator
// deletes it, adds it or replaces the old one.
func TestImports(t *testing.T) {
	db, add, request := versionsServer(t)

	// The file name belongs to this issue, or organizing would move it.
	const folder = "Library/Ohne Verlag/Flash/Flash #00"

	files := make(map[string]string)

	for _, comic := range []struct{ id, number, content string }{
		{folder + "1", "1", "old one"}, {"new-1", "1", "new one"},
		{folder + "2", "2", "old two"}, {"new-2", "2", "new two"},
		{folder + "3", "3", "old three"}, {"new-3", "3", "new three"},
		{"first-4", "4", "first four"}, {"second-4", "4", "second four"},
		{"only-5", "5", "only five"},
	} {
		files[comic.id] = add(comic.id, comic.number, comic.content)

		if _, err := db.Exec(`
INSERT INTO metadata_jobs (book_id, modified, size, parser_version, status)
SELECT id, modified, size, ?, 'completed' FROM books WHERE id = ?`, metadata.ParserVersion, comic.id); err != nil {
			t.Fatal(err)
		}

		if _, err := db.Exec(`
INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, distance)
SELECT id, modified, size, 'x', 1, 'Flash', ?, '', 'en', 0 FROM books WHERE id = ?`, comic.number, comic.id); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := db.Exec(`
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed, updated_at)
VALUES ('reader', ?, 1, 1, 1)`, folder+"3"); err != nil {
		t.Fatal(err)
	}

	waiting := func() map[string][]string {
		t.Helper()

		var comics []importedComic
		if err := json.Unmarshal([]byte(request("owner", "GET", "/api/imports", 200, "[")), &comics); err != nil {
			t.Fatal(err)
		}

		result := make(map[string][]string)
		for _, comic := range comics {
			for _, existing := range comic.Existing {
				result[comic.Book.ID] = append(result[comic.Book.ID], existing.Book.ID)
			}
		}

		return result
	}

	content := func(file string) string {
		data, err := os.ReadFile(file)
		if err != nil {
			return ""
		}
		return string(data)
	}

	request("reader", "GET", "/api/imports", 403, "Administrator required")
	request("reader", "POST", "/api/imports/new-1", 403, "Administrator required", `{"action":"add"}`)

	got := waiting()
	if len(got) != 4 || len(got["new-1"]) != 1 || got["new-1"][0] != folder+"1" ||
		len(got["second-4"]) != 1 || got["second-4"][0] != "first-4" {
		t.Fatalf("waiting: %v", got)
	}

	// Nothing happens without a clear decision about the right comic.
	request("owner", "POST", "/api/imports/new-1", 400, "Invalid decision", `{}`)
	request("owner", "POST", "/api/imports/only-5", 409, "no longer waiting", `{"action":"delete"}`)
	request("owner", "POST", "/api/imports/new-1", 409, "has changed", `{"action":"delete","existing":"`+folder+`2"}`)

	for id, file := range files {
		if content(file) == "" {
			t.Fatalf("%s is gone", id)
		}
	}

	request("owner", "POST", "/api/imports/new-1", 200, "ok", `{"action":"delete","existing":"`+folder+`1"}`)
	if content(files["new-1"]) != "" || content(files[folder+"1"]) != "old one" {
		t.Fatal("not exactly the new file was deleted")
	}

	request("owner", "POST", "/api/imports/new-2", 200, "ok", `{"action":"add"}`)
	second := filepath.Join(filepath.Dir(files[folder+"2"]), "Flash #002 (2).cbz")
	if content(files["new-2"]) != "" || content(files[folder+"2"]) != "old two" || content(second) != "new two" {
		t.Fatal("new comic not added next to the old one")
	}

	request("owner", "POST", "/api/imports/new-3", 200, "ok", `{"action":"replace","existing":"`+folder+`3"}`)
	if content(files["new-3"]) != "" || content(files[folder+"3"]) != "new three" {
		t.Fatal("old comic not replaced")
	}

	var completed bool
	if err := db.QueryRow(`
SELECT p.completed FROM user_reading_progress p JOIN books b ON b.id = p.book_id
WHERE b.relative_path = ? AND b.available = 1`, folder+"3.cbz").Scan(&completed); err != nil || !completed {
		t.Fatalf("progress lost: %v", err)
	}

	if got := waiting(); len(got) != 1 || len(got["second-4"]) != 1 {
		t.Fatalf("waiting afterwards: %v", got)
	}

	entries, err := os.ReadDir(filepath.Dir(files["new-1"]))
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if entry.Name() == "processed" {
			t.Fatal("original kept")
		}
	}
}
