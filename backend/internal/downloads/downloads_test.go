package downloads

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func packed(t *testing.T, data []byte) []byte {
	t.Helper()

	var result bytes.Buffer
	writer := gzip.NewWriter(&result)
	writer.Write(data)

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	return result.Bytes()
}

func testCatalog(t *testing.T) []byte {
	t.Helper()

	path := filepath.Join(t.TempDir(), "catalog.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`CREATE TABLE metadata_info (key TEXT PRIMARY KEY, value TEXT);
INSERT INTO metadata_info VALUES ('schema_version', '1'), ('source', 'Grand Comics Database'),
    ('snapshot_date', '2026-12-15'), ('revision', '2')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func testLists(t *testing.T, names ...string) []byte {
	t.Helper()

	var data bytes.Buffer
	writer := tar.NewWriter(&data)

	for _, name := range names {
		if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: 4, Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		writer.Write([]byte("test"))
	}
	writer.Close()

	return packed(t, data.Bytes())
}

func TestUpdate(t *testing.T) {
	catalog := testCatalog(t)
	archive := packed(t, catalog)
	hash := sha256.Sum256(archive)
	checksum := hex.EncodeToString(hash[:])
	lists := testLists(t, "repo-1/DC/Batman.cbl", "repo-1/README.md")

	// The token is meant for the GitHub API only.
	t.Setenv("HERMES_GITHUB_TOKEN", "secret")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("token sent to %s", r.URL.Path)
		}

		switch r.URL.Path {
		case "/catalog.json":
			json.NewEncoder(w).Encode(manifest{Version: "2026-12-15.2", Bytes: int64(len(catalog)), SHA256: checksum})
		case "/hermes-metadata.db.gz":
			w.Write(archive)
		case "/commit":
			w.Write([]byte(`{"sha":"abcdef1234","commit":{"committer":{"date":"2026-12-20T10:00:00Z"}}}`))
		case "/lists/abcdef1234":
			w.Write(lists)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	folder := t.TempDir()
	restarted := make(chan struct{}, 1)
	start := func() *Manager {
		m := New(context.Background(), filepath.Join(folder, "catalog.db"), filepath.Join(folder, "lists"), func() { restarted <- struct{}{} })
		m.catalogURL, m.listsURL, m.commitURL = server.URL+"/", server.URL+"/lists/", server.URL+"/commit"
		return m
	}

	// Lists installed by hand are replaced, damaged catalogs are not installed.
	os.MkdirAll(filepath.Join(folder, "lists"), 0o755)
	os.WriteFile(filepath.Join(folder, "lists", "old.cbl"), nil, 0o644)

	good := checksum
	checksum = strings.Repeat("0", 64)

	m := start()
	if !m.Update(context.Background()) {
		t.Fatal("nothing to update")
	}

	select {
	case <-restarted:
	case <-time.After(10 * time.Second):
		t.Fatal("no restart")
	}

	status := m.Status(context.Background())
	if !strings.Contains(status.Error, "damaged") {
		t.Fatalf("damaged catalog accepted: %+v", status)
	}
	if _, err := os.Stat(filepath.Join(folder, "lists", "old.cbl")); err == nil {
		t.Fatal("old lists kept")
	}
	if _, err := os.Stat(filepath.Join(folder, "lists", "DC", "Batman.cbl")); err != nil {
		t.Fatal(err)
	}

	checksum = good
	m = start()
	m.Update(context.Background())

	select {
	case <-restarted:
	case <-time.After(10 * time.Second):
		t.Fatalf("no restart: %+v", m.Status(context.Background()))
	}

	if err := Activate(filepath.Join(folder, "catalog.db")); err != nil {
		t.Fatal(err)
	}

	m = start()
	for _, item := range m.Status(context.Background()).Databases {
		if item.Update || item.Installed != item.Available {
			t.Fatalf("still outdated: %+v", item)
		}
	}
	if m.Update(context.Background()) {
		t.Fatal("downloaded without need")
	}
}

func TestUnpackListsRejectsForeignPaths(t *testing.T) {
	target := filepath.Join(t.TempDir(), "lists")

	if err := unpackLists(bytes.NewReader(testLists(t, "repo/../../evil.cbl")), target); err == nil {
		t.Fatal("path outside the folder accepted")
	}
}
