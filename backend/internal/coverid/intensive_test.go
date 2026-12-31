package coverid

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/disintegration/imaging"

	"hermes/internal/database"
	"hermes/internal/thumbnail"
)

// The intensive check finds a comic with a wrong title by the variant
// cover on a later page, but only when it is asked for.
func TestIntensiveCheck(t *testing.T) {
	failing := false
	published := map[string]int64{"10": 5, "20": 2}

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	mux.HandleFunc("/api/v2/issues/", func(w http.ResponseWriter, r *http.Request) {
		if failing {
			w.WriteHeader(http.StatusBadGateway)
			return
		}

		results := []map[string]string{}
		if series := r.URL.Query().Get("series"); published[series] > 0 {
			results = append(results, map[string]string{"cover_url": server.URL + "/cover/" + series})
		}

		json.NewEncoder(w).Encode(map[string]any{"results": results})
	})

	mux.HandleFunc("/cover/{series}", func(w http.ResponseWriter, r *http.Request) {
		jpeg.Encode(w, artwork(published[r.PathValue("series")]), nil)
	})

	root := t.TempDir()
	t.Setenv("HERMES_CACHE_DIR", t.TempDir())
	t.Setenv("HERMES_ALLOWED_ROOTS", root)

	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`UPDATE libraries SET root_path = ? WHERE id = 'default'`, root); err != nil {
		t.Fatal(err)
	}

	add := func(id, name string, pages ...image.Image) {
		t.Helper()

		path := filepath.Join(root, name)

		var data bytes.Buffer
		archive := zip.NewWriter(&data)

		for i, page := range pages {
			file, _ := archive.Create(string(rune('a'+i)) + ".jpg")
			jpeg.Encode(file, page, nil)
		}

		archive.Close()

		if err := os.WriteFile(path, data.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}

		modified, size := info.ModTime().UnixNano(), info.Size()

		if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES (?, ?, ?, ?, 'cbz', ?, ?, 'default')`, id, name, path, name, size, modified); err != nil {
			t.Fatal(err)
		}

		if _, err := db.Exec(`
INSERT INTO book_metadata (book_id, title, source, source_modified, source_size)
VALUES (?, ?, 'filename', ?, ?)`, id, name, modified, size); err != nil {
			t.Fatal(err)
		}

		cover := thumbnail.CoverPath(id, modified, size)
		os.MkdirAll(filepath.Dir(cover), 0755)

		file, err := os.Create(cover)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()

		jpeg.Encode(file, pages[0], nil)
	}

	empty := imaging.New(400, 600, color.White)

	add("variant", "Lobo Hauptmann 1.cbz", artwork(7), empty, artwork(2))
	// The cover of the original inside does not make it that issue.
	add("translated", "Lobo Hauptmann 1 (Dino).cbz", artwork(8), artwork(5))

	worker, err := New(db, testCatalog(t), "", "")
	if err != nil {
		t.Fatal(err)
	}

	if worker.client, err = newClient(server.URL, "", ""); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	after := ""

	for range 2 {
		if after, err = worker.step(ctx, after); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := worker.step(ctx, ""); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("checked again without being asked: %v", err)
	}

	unmatched := func(want map[string]string) {
		t.Helper()

		results, err := worker.Results(false)
		if err != nil || len(results) != len(want) {
			t.Fatalf("results: %+v, %v", results, err)
		}

		for _, result := range results {
			if result.Reason != want[result.BookID] {
				t.Fatalf("reason of %s: %q, want %q", result.BookID, result.Reason, want[result.BookID])
			}
		}
	}

	unmatched(map[string]string{"variant": reasonTitle, "translated": reasonTitle})

	// A comic that keeps failing leaves the queue.
	failing = true

	if err := worker.CheckIntensively(ctx, "variant"); err != nil {
		t.Fatal(err)
	}

	for range intensiveTries {
		if status, err := worker.Status(); err != nil || len(status.Intensive) != 1 {
			t.Fatalf("queue: %+v, %v", status.Intensive, err)
		}

		if _, err := worker.step(ctx, ""); err == nil {
			t.Fatal("failure not reported")
		}
	}

	failing = false

	if len(worker.intensiveQueue()) != 0 {
		t.Fatal("failing comic blocks the queue")
	}

	for range 2 {
		if err := worker.CheckIntensively(ctx, ""); err != nil {
			t.Fatal(err)
		}
	}

	if queue := worker.intensiveQueue(); len(queue) != 2 {
		t.Fatalf("queue: %v", queue)
	}

	for range 2 {
		if _, err := worker.step(ctx, ""); err != nil {
			t.Fatal(err)
		}
	}

	unmatched(map[string]string{"translated": reasonIntensive})

	results, err := worker.Results(true)
	if err != nil || len(results) != 1 || results[0].Publisher != "Dino Verlag" || results[0].Reason != reasonIntensive {
		t.Fatalf("results: %+v, %v", results, err)
	}

	if len(worker.intensiveQueue()) != 0 {
		t.Fatal("finished comics still queued")
	}
}

func TestIntensiveQuery(t *testing.T) {
	q := intensiveQuery("Panini/Superman Unchained/02.cbr")

	if q.publisher != "panini" || q.language != "de" || q.number != "2" || len(q.tokens) != 2 {
		t.Fatalf("unexpected query: %+v", q)
	}
}
