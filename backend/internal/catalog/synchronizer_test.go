package catalog

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hermes/internal/database"
)

// catalogDocument creates a synthetic static reading list.
func catalogDocument(number string) string {
	return `<ReadingList>
        <Name>Example order</Name>
        <Books>
            <Book Series="Example" Number="` + number + `"
                Volume="2020" Year="2020"/>
        </Books>
    </ReadingList>`
}

// syncFixture creates isolated catalog storage for tests.
func syncFixture(
	t *testing.T,
) (*sql.DB, string, string) {
	t.Helper()

	db, err := database.Open(
		filepath.Join(t.TempDir(), "hermes.db"),
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })

	root := t.TempDir()
	file := filepath.Join(root, "example.cbl")

	if err := os.WriteFile(
		file, []byte(catalogDocument("1")), 0600,
	); err != nil {
		t.Fatal(err)
	}

	return db, root, file
}

// TestCatalogSynchronizerInstall verifies initial indexing.
func TestCatalogSynchronizerInstall(t *testing.T) {
	db, root, _ := syncFixture(t)

	syncer, err := NewSynchronizer(db, root)

	if err != nil {
		t.Fatal(err)
	}

	result, err := syncer.Step(
		context.Background(), time.Now(), nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result == nil ||
		result.Skipped ||
		result.Lists != 1 ||
		result.Entries != 1 ||
		result.Version == "" {
		t.Fatalf("Unexpected result: %+v", result)
	}
}

// TestCatalogSynchronizerBrokenList verifies one broken
// document does not keep the others out.
func TestCatalogSynchronizerBrokenList(t *testing.T) {
	db, root, _ := syncFixture(t)

	if err := os.WriteFile(
		filepath.Join(root, "broken.cbl"),
		[]byte("<ReadingList><Name>Empty</Name></ReadingList>"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	syncer, err := NewSynchronizer(db, root)

	if err != nil {
		t.Fatal(err)
	}

	result, err := syncer.Step(
		context.Background(), time.Now(), nil,
	)

	if err != nil || result.Lists != 1 {
		t.Fatalf("Unexpected result: %+v, %v", result, err)
	}
}

// TestCatalogSynchronizerRestart verifies persisted
// versions prevent unnecessary catalog replacement.
func TestCatalogSynchronizerRestart(t *testing.T) {
	db, root, _ := syncFixture(t)

	for i := 0; i < 2; i++ {
		syncer, err := NewSynchronizer(db, root)

		if err != nil {
			t.Fatal(err)
		}

		result, err := syncer.Step(
			context.Background(), time.Now(), nil,
		)

		if err != nil {
			t.Fatal(err)
		}

		if result.Skipped != (i == 1) {
			t.Fatalf("Unexpected restart behavior: %+v", result)
		}
	}
}

// TestCatalogSynchronizerUpdate verifies changed source
// documents replace the previous indexed snapshot.
func TestCatalogSynchronizerUpdate(t *testing.T) {
	db, root, file := syncFixture(t)

	syncer, err := NewSynchronizer(db, root)

	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()

	first, err := syncer.Step(
		context.Background(), now, nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		file, []byte(catalogDocument("22")), 0600,
	); err != nil {
		t.Fatal(err)
	}

	second, err := syncer.Step(
		context.Background(),
		now.Add(DiscoveryInterval),
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if second.Skipped || second.Version == first.Version {
		t.Fatal("Changed catalog was not indexed")
	}

	var number string

	err = db.QueryRow(`
SELECT issue_number FROM catalog_comics
`).Scan(&number)

	if err != nil || number != "22" {
		t.Fatal("Incorrect replacement identity")
	}
}

// TestCatalogSynchronizerRollback verifies malformed
// source updates preserve the installed catalog.
func TestCatalogSynchronizerRollback(t *testing.T) {
	db, root, file := syncFixture(t)

	syncer, err := NewSynchronizer(db, root)

	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()

	first, err := syncer.Step(
		context.Background(), now, nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		file, []byte("<invalid>"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := syncer.Step(
		context.Background(),
		now.Add(DiscoveryInterval),
		nil,
	); err == nil {
		t.Fatal("Invalid replacement accepted")
	}

	var version string

	err = db.QueryRow(`
SELECT version FROM catalog_sources
`).Scan(&version)

	if err != nil || version != first.Version {
		t.Fatal("Previous catalog was lost")
	}
}

// TestCatalogSynchronizerReaderActivity verifies active
// comic reading prevents new catalog work.
func TestCatalogSynchronizerReaderActivity(t *testing.T) {
	db, root, _ := syncFixture(t)

	syncer, err := NewSynchronizer(db, root)

	if err != nil {
		t.Fatal(err)
	}

	_, err = syncer.Step(
		context.Background(),
		time.Now(),
		func() bool { return true },
	)

	if !errors.Is(err, ErrReaderActive) {
		t.Fatalf("Unexpected reader activity result: %v", err)
	}

	var count int

	err = db.QueryRow(`
SELECT COUNT(*) FROM catalog_sources
`).Scan(&count)

	if err != nil || count != 0 {
		t.Fatal("Catalog indexed during reader activity")
	}
}

// TestCatalogSynchronizerCancellation verifies cancelled
// work cannot install a new catalog.
func TestCatalogSynchronizerCancellation(t *testing.T) {
	db, root, _ := syncFixture(t)

	syncer, err := NewSynchronizer(db, root)

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err = syncer.Step(ctx, time.Now(), nil)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Unexpected cancellation result: %v", err)
	}
}
