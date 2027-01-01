package api

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Only files with the same content count as identical, and one of them
// always stays.
func TestDuplicates(t *testing.T) {
	db, add, request := versionsServer(t)

	// Equal size and content, with the copy still in the inbox.
	filed := add("Library/flash-1", "1", "content one")
	inbox := add("inbox-1", "1", "content one")
	// Equal size, but another content.
	first := add("first-2", "2", "content two")
	second := add("second-2", "2", "content 2.0")
	// Another size, and a comic without a copy.
	add("small-3", "3", "three")
	add("large-3", "3", "three, but longer")
	add("single", "4", "a single comic without a copy")

	if _, err := db.Exec(`
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed, updated_at)
VALUES ('reader', 'inbox-1', 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}

	request("reader", "GET", "/api/duplicates", 403, "Administrator required")
	request("owner", "DELETE", "/api/books/inbox-1?same=Library%2Fflash-1", 409, "not known to be identical")

	find := func() (identical, different [][]string) {
		t.Helper()

		for range 200 {
			var result duplicatesResult
			if err := json.Unmarshal([]byte(request("owner", "GET", "/api/duplicates", 200, "pending")), &result); err != nil {
				t.Fatal(err)
			}

			if result.Pending > 0 {
				time.Sleep(20 * time.Millisecond)
				continue
			}

			for _, group := range result.Identical {
				ids := []string{}
				for _, book := range group {
					ids = append(ids, book.ID)
				}
				identical = append(identical, ids)
			}

			for _, group := range result.Different {
				ids := []string{}
				for _, book := range group {
					ids = append(ids, book.ID)
				}
				different = append(different, ids)
			}

			return identical, different
		}

		t.Fatal("files are not compared")
		return nil, nil
	}

	identical, different := find()

	if len(identical) != 1 || len(identical[0]) != 2 || identical[0][0] != "Library/flash-1" || identical[0][1] != "inbox-1" {
		t.Fatalf("identical: %v", identical)
	}

	if len(different) != 2 || len(different[0]) != 2 || len(different[1]) != 2 {
		t.Fatalf("different: %v", different)
	}

	exists := func(file string) bool {
		_, err := os.Stat(file)
		return err == nil
	}

	request("owner", "DELETE", "/api/books/first-2?same=second-2", 409, "not known to be identical")
	request("owner", "DELETE", "/api/books/inbox-1?same=inbox-1", 409, "not known to be identical")
	request("owner", "DELETE", "/api/books/inbox-1?same=unknown", 404, "not found")

	// Without the file to keep nothing goes, whatever else is asked for.
	if err := os.Rename(filed, filed+".away"); err != nil {
		t.Fatal(err)
	}
	request("owner", "DELETE", "/api/books/inbox-1?same=Library%2Fflash-1&last=true", 409, "only version")

	// Nor when both paths lead to one file.
	if err := os.Link(inbox, filed); err != nil {
		t.Fatal(err)
	}
	request("owner", "DELETE", "/api/books/inbox-1?same=Library%2Fflash-1", 409, "only version")

	if !sameFile(inbox, filed) || sameFile(inbox, first) {
		t.Fatal("paths to one file are not recognised")
	}

	if err := os.Remove(filed); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filed+".away", filed); err != nil {
		t.Fatal(err)
	}

	if !exists(inbox) || !exists(filed) || !exists(first) || !exists(second) {
		t.Fatal("a refused request deleted a file")
	}

	request("owner", "DELETE", "/api/books/inbox-1?same=Library%2Fflash-1", 200, "ok")

	if exists(inbox) || !exists(filed) {
		t.Fatal("not exactly the copy was deleted")
	}

	var completed bool
	if err := db.QueryRow(`SELECT completed FROM user_reading_progress WHERE book_id = 'Library/flash-1'`).Scan(&completed); err != nil || !completed {
		t.Fatalf("progress lost: %v", err)
	}

	if identical, different = find(); len(identical) != 0 || len(different) != 2 {
		t.Fatalf("after deleting: %v, %v", identical, different)
	}
}
