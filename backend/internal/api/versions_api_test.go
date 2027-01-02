package api

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hermes/internal/auth"
	"hermes/internal/database"
)

// versionsServer serves an empty library with an administrator "owner" and a
// "reader". add creates an issue of one series, its content being the text.
func versionsServer(t *testing.T) (
	db *sql.DB,
	add func(id, number, content string) string,
	request func(user, method, path string, status int, want string, body ...string) string,
) {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("HERMES_ALLOWED_ROOTS", root)
	t.Setenv("HERMES_PUBLIC_ORIGIN", "https://hermes.test")
	t.Setenv("HERMES_DEV_HTTP", "")

	db, err = database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	if err := database.CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
INSERT INTO users (id, username, password_hash, role) VALUES ('reader', 'reader', 'fixture', 'reader');
INSERT INTO series (id, library_id, name) VALUES ('flash', 'default', 'Flash');
UPDATE libraries SET root_path = '` + root + `' WHERE id = 'default';
`); err != nil {
		t.Fatal(err)
	}

	add = func(id, number, content string) string {
		t.Helper()

		file := filepath.Join(root, id+".cbz")
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}

		modified, size := info.ModTime().UnixNano(), info.Size()

		for _, statement := range []struct {
			query string
			args  []any
		}{
			{`INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?, ?, ?, ?, 'cbz', ?, ?, 1, 'default')`, []any{id, id, file, id + ".cbz", size, modified}},
			{`INSERT INTO book_metadata (book_id, series, number, source_modified, source_size) VALUES (?, 'Flash', ?, ?, ?)`,
				[]any{id, number, modified, size}},
			{`INSERT INTO book_series_context (book_id, number_kind, source_modified, source_size) VALUES (?, 'issue', ?, ?)`,
				[]any{id, modified, size}},
			{`INSERT INTO series_books (book_id, series_id, source_modified, source_size) VALUES (?, 'flash', ?, ?)`,
				[]any{id, modified, size}},
		} {
			if _, err := db.Exec(statement.query, statement.args...); err != nil {
				t.Fatal(err)
			}
		}

		return file
	}

	mux := http.NewServeMux()
	handler := New(db)
	handler.AskForImports()
	handler.Register(mux)

	request = func(user, method, path string, status int, want string, body ...string) string {
		t.Helper()

		token, csrf, err := auth.NewSession(db, user, time.Now())
		if err != nil {
			t.Fatal(err)
		}

		r := httptest.NewRequest(method, path, strings.NewReader(strings.Join(body, "")))
		r.AddCookie(&http.Cookie{Name: "__Host-hermes", Value: token})
		r.Header.Set("Origin", "https://hermes.test")
		r.Header.Set("X-Hermes-CSRF", csrf)

		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)

		if w.Code != status || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s %s %s: %d %s", user, method, path, w.Code, w.Body.String())
		}

		return w.Body.String()
	}

	return db, add, request
}

// Only an administrator can delete a file, only that one file goes, and
// the last version of an issue stays unless its deletion is asked for.
func TestDeleteVersion(t *testing.T) {
	db, add, request := versionsServer(t)

	small := add("small", "5", "small")
	large := add("large", "5", "larger file")
	six := add("six", "6", "another issue")

	request("reader", http.MethodGet, "/api/story-arcs?name=Nothing", 404, "Unknown story arc")

	exists := func(file string) bool {
		_, err := os.Stat(file)
		return err == nil
	}

	request("reader", "GET", "/api/books/small/versions", 200, `"relativePath":"large.cbz"`)
	request("reader", "PUT", "/api/books/small/favourite", 200, `"ok":true`)
	request("reader", "GET", "/api/books?favourites=1", 200, `"favourite":true`)
	request("owner", "GET", "/api/books?favourites=1", 200, `"total":0`)
	request("reader", "DELETE", "/api/books/small/favourite", 200, `"ok":true`)
	request("reader", "GET", "/api/books?favourites=1", 200, `"total":0`)
	request("reader", "PUT", "/api/books/missing/favourite", 404, "Book not found")

	request("reader", "GET", "/api/books?series=none", 200, `"withoutSeries":0,"total":0`)
	if _, err := db.Exec(`DELETE FROM series_books WHERE book_id = 'six'`); err != nil {
		t.Fatal(err)
	}
	request("reader", "GET", "/api/books?series=none", 200, `"withoutSeries":1,"total":1`)
	request("reader", "GET", "/api/books?series=none", 200, `"relativePath":"six.cbz"`)
	request("reader", "GET", "/api/books", 200, `"withoutSeries":1,"total":2`)
	request("reader", "DELETE", "/api/books/small", 403, "Administrator required")
	request("reader", "GET", "/api/books/small/candidates", 403, "Administrator required")
	request("reader", "PUT", "/api/books/small/match", 403, "Administrator required")
	request("reader", "GET", "/api/books/small/originals/candidates", 403, "Administrator required")
	request("owner", "GET", "/api/books/small/candidates", 409, "not enabled")
	request("owner", "DELETE", "/api/books/six", 409, "only version")
	request("owner", "DELETE", "/api/books/unknown", 404, "not found")

	// Without the other file this one is the last.
	if err := os.Rename(large, large+".away"); err != nil {
		t.Fatal(err)
	}
	request("owner", "DELETE", "/api/books/small", 409, "only version")
	if err := os.Rename(large+".away", large); err != nil {
		t.Fatal(err)
	}

	// A file replaced since the last scan is not the one on screen.
	info, err := os.Stat(small)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(small, []byte("replaced"), 0o600); err != nil {
		t.Fatal(err)
	}
	request("owner", "DELETE", "/api/books/small", 409, "changed")

	if !exists(small) || !exists(large) || !exists(six) {
		t.Fatal("a refused request deleted a file")
	}

	// Nor does it count as the version that stays.
	request("owner", "DELETE", "/api/books/large", 409, "only version")

	if err := os.WriteFile(small, []byte("small"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(small, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	request("owner", "DELETE", "/api/books/small", 200, "ok")

	if exists(small) || !exists(large) || !exists(six) {
		t.Fatal("not exactly the chosen file was deleted")
	}

	request("owner", "GET", "/api/books/small/versions", 404, "not found")
	request("owner", "DELETE", "/api/books/large", 409, "only version")

	request("reader", "DELETE", "/api/books/six?last=true", 403, "Administrator required")
	if !exists(six) {
		t.Fatal("a reader deleted a comic")
	}

	request("owner", "DELETE", "/api/books/six?last=true", 200, "ok")
	request("owner", "GET", "/api/books/six", 404, "not found")

	if exists(six) || !exists(large) {
		t.Fatal("not exactly the chosen comic was deleted")
	}
}

// Nobody waits for the answer anymore, but the file is gone. What belongs to
// it must still move to the version that stays.
func TestDeleteVersionWithoutVisitor(t *testing.T) {
	db, add, _ := versionsServer(t)

	small := add("small", "5", "small")
	add("large", "5", "larger file")

	if _, err := db.Exec(`
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed) VALUES ('reader', 'small', 1, 1)`); err != nil {
		t.Fatal(err)
	}

	gone, leave := context.WithCancel(context.Background())
	leave()

	r := httptest.NewRequestWithContext(gone, "DELETE", "/api/books/small", nil)
	r.SetPathValue("id", "small")
	New(db).deleteVersion(httptest.NewRecorder(), r)

	if _, err := os.Stat(small); err == nil {
		t.Fatal("file not deleted")
	}

	var books, finished int
	if err := db.QueryRow(`
SELECT (SELECT COUNT(*) FROM books),
    (SELECT COUNT(*) FROM user_reading_progress WHERE book_id = 'large' AND completed = 1)`).Scan(&books, &finished); err != nil || books != 1 || finished != 1 {
		t.Fatalf("%d books, %d finished, %v", books, finished, err)
	}
}
