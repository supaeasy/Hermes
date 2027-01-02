package catalog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hermes/internal/database"
	"hermes/internal/readinglist"
)

// DiscoveryInterval limits repeated catalog inspections.
const DiscoveryInterval = 5 * time.Minute

// ErrReaderActive indicates catalog work was deferred
// to protect interactive comic reading.
var ErrReaderActive = errors.New("reader active")

// MaxCatalogFiles bounds external catalog discovery.
const MaxCatalogFiles = 10000

// MaxCatalogBytes bounds total source document size.
const MaxCatalogBytes int64 = 512 * 1024 * 1024

// SyncResult reports the current synchronization outcome.
type SyncResult struct {
	database.CatalogIndexResult
	Skipped bool
	Version string
}

// errInvalidList marks a document that is no reading list.
var errInvalidList = errors.New("invalid reading list")

// document identifies an observed catalog source file.
type document struct {
	Path     string
	Relative string
	Size     int64
	Modified time.Time
	Digest   string
}

// Synchronizer manages a locally configured CBL catalog.
//
// It is owned by the sequential metadata worker.
type Synchronizer struct {
	db               *sql.DB
	root             string
	nextCheck        time.Time
	observed         []document
	installedVersion string
}

// NewSynchronizer validates the configured catalog root.
func NewSynchronizer(
	db *sql.DB,
	root string,
) (*Synchronizer, error) {
	absolute, err := filepath.Abs(root)

	if err != nil {
		return nil, err
	}

	info, err := os.Lstat(absolute)

	if err != nil {
		return nil, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("invalid catalog directory")
	}

	return &Synchronizer{
		db:   db,
		root: absolute,
	}, nil
}

// Ready reports whether another inspection is due.
func (s *Synchronizer) Ready(now time.Time) bool {
	return !now.Before(s.nextCheck)
}

// checkActivity stops work on shutdown or reader activity.
func checkActivity(
	ctx context.Context,
	readerBusy func() bool,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if readerBusy != nil && readerBusy() {
		return ErrReaderActive
	}

	return nil
}

// discover collects bounded file metadata without parsing
// reading lists or opening local comic archives.
func (s *Synchronizer) discover(
	ctx context.Context,
	readerBusy func() bool,
) ([]document, error) {
	result := make([]document, 0)
	var totalBytes int64

	err := filepath.WalkDir(
		s.root,
		func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if err := checkActivity(
				ctx, readerBusy,
			); err != nil {
				return err
			}

			if entry.IsDir() {
				if entry.Name() == ".git" {
					return filepath.SkipDir
				}

				return nil
			}

			if !entry.Type().IsRegular() ||
				!strings.EqualFold(
					filepath.Ext(path), ".cbl",
				) {
				return nil
			}

			info, err := entry.Info()

			if err != nil {
				return err
			}

			if info.Size() > readinglist.MaxCBLBytes ||
				len(result) >= MaxCatalogFiles {
				return fmt.Errorf("catalog document limit exceeded")
			}

			totalBytes += info.Size()

			if totalBytes > MaxCatalogBytes {
				return fmt.Errorf("catalog size limit exceeded")
			}

			relative, err := filepath.Rel(s.root, path)

			if err != nil {
				return err
			}

			result = append(result, document{
				Path:     path,
				Relative: filepath.ToSlash(relative),
				Size:     info.Size(),
				Modified: info.ModTime(),
			})

			return nil
		},
	)

	if err != nil {
		return nil, err
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("catalog contains no CBL documents")
	}

	return result, nil
}

// sameDocuments compares inexpensive discovery metadata.
func sameDocuments(a, b []document) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i].Relative != b[i].Relative ||
			a[i].Size != b[i].Size ||
			!a[i].Modified.Equal(b[i].Modified) {
			return false
		}
	}

	return true
}

// readDocument reads a bounded regular file and rejects
// obvious changes between discovery and content retrieval.
func readDocument(item document) ([]byte, error) {
	before, err := os.Lstat(item.Path)

	if err != nil {
		return nil, err
	}

	if !before.Mode().IsRegular() ||
		before.Size() != item.Size ||
		!before.ModTime().Equal(item.Modified) {
		return nil, fmt.Errorf("catalog document changed")
	}

	file, err := os.Open(item.Path)

	if err != nil {
		return nil, err
	}

	defer file.Close()

	opened, err := file.Stat()

	if err != nil {
		return nil, err
	}

	if !os.SameFile(before, opened) {
		return nil, fmt.Errorf("catalog document replaced")
	}

	data, err := io.ReadAll(io.LimitReader(
		file, readinglist.MaxCBLBytes+1,
	))

	if err != nil {
		return nil, err
	}

	if len(data) > readinglist.MaxCBLBytes ||
		int64(len(data)) != item.Size {
		return nil, fmt.Errorf("catalog document size changed")
	}

	after, err := os.Lstat(item.Path)

	if err != nil {
		return nil, err
	}

	if !os.SameFile(before, after) ||
		after.Size() != item.Size ||
		!after.ModTime().Equal(item.Modified) {
		return nil, fmt.Errorf("catalog document changed")
	}

	return data, nil
}

// fingerprint calculates a deterministic catalog version
// from relative source paths and document contents.
func fingerprint(
	ctx context.Context,
	documents []document,
	readerBusy func() bool,
) (string, error) {
	hash := sha256.New()

	// Increment when catalog indexing semantics change.
	hash.Write([]byte("hermes-catalog-v1\x00"))

	for i := range documents {
		if err := checkActivity(
			ctx, readerBusy,
		); err != nil {
			return "", err
		}

		data, err := readDocument(documents[i])

		if err != nil {
			return "", err
		}

		digest := sha256.Sum256(data)

		documents[i].Digest = hex.EncodeToString(digest[:])

		hash.Write([]byte(documents[i].Relative))
		hash.Write([]byte{0})
		hash.Write(digest[:])
	}

	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

// parseDocument converts a validated CBL file into a
// catalog record while preserving original positions.
func parseDocument(
	item document,
) (database.CatalogReadingList, error) {
	var result database.CatalogReadingList

	data, err := readDocument(item)

	if err != nil {
		return result, err
	}

	digest := sha256.Sum256(data)

	if hex.EncodeToString(digest[:]) != item.Digest {
		return result, fmt.Errorf("catalog content changed during indexing")
	}

	parsed, err := readinglist.ParseCBL(
		bytes.NewReader(data),
	)

	if err != nil {
		return result, fmt.Errorf(
			"%w %s: %v", errInvalidList, item.Relative, err,
		)
	}

	parts := strings.Split(item.Relative, "/")
	publisher := ""

	if len(parts) > 1 && parts[0] != "Other" {
		publisher = parts[0]
	}

	result = database.CatalogReadingList{
		Path:          item.Relative,
		Name:          parsed.Name,
		Description:   parsed.Description,
		PublisherHint: publisher,
		StartYear:     parsed.StartYear,
		Entries: make(
			[]database.CBLImportEntry,
			0, len(parsed.Entries),
		),
	}

	for _, entry := range parsed.Entries {
		external, err := json.Marshal(entry.Databases)

		if err != nil {
			return result, err
		}

		result.Entries = append(
			result.Entries,
			database.CBLImportEntry{
				Comic:              entry.Comic,
				ExternalReferences: external,
				RawVolume:          entry.RawVolume,
				RawYear:            entry.RawYear,
			},
		)
	}

	return result, nil
}

// Step discovers and atomically installs a changed catalog.
//
// Unchanged snapshots survive restarts. Reader activity
// and cancellation can abort an unfinished replacement.
func (s *Synchronizer) Step(
	ctx context.Context,
	now time.Time,
	readerBusy func() bool,
) (*SyncResult, error) {
	if !s.Ready(now) {
		return nil, nil
	}

	// Retry failed inspections on the normal cadence.
	s.nextCheck = now.Add(DiscoveryInterval)

	result, err := s.synchronize(ctx, readerBusy)

	if errors.Is(err, ErrReaderActive) {
		s.nextCheck = now.Add(15 * time.Second)
	}

	return result, err
}

// synchronize performs one source inspection and optional
// transactional replacement.
func (s *Synchronizer) synchronize(
	ctx context.Context,
	readerBusy func() bool,
) (*SyncResult, error) {
	documents, err := s.discover(ctx, readerBusy)

	if err != nil {
		return nil, err
	}

	var storedVersion string

	err = s.db.QueryRowContext(ctx, `
SELECT version
FROM catalog_sources
WHERE id = 'dieseltech-cbl'
`).Scan(&storedVersion)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	if storedVersion != "" &&
		storedVersion == s.installedVersion &&
		sameDocuments(s.observed, documents) {
		return &SyncResult{
			Skipped: true,
			Version: storedVersion,
		}, nil
	}

	version, err := fingerprint(
		ctx, documents, readerBusy,
	)

	if err != nil {
		return nil, err
	}

	if version == storedVersion {
		s.observed = documents
		s.installedVersion = version

		return &SyncResult{
			Skipped: true,
			Version: version,
		}, nil
	}

	source := database.CatalogSource{
		ID:        "dieseltech-cbl",
		Name:      "CBL ReadingLists",
		Reference: "https://github.com/DieselTech/CBL-ReadingLists",
		Version:   version,
	}

	indexed, err := database.IndexCatalogContext(
		ctx,
		s.db,
		source,
		func(yield func(database.CatalogReadingList) error) error {
			valid := 0

			for _, item := range documents {
				if err := checkActivity(
					ctx, readerBusy,
				); err != nil {
					return err
				}

				list, err := parseDocument(item)

				// One broken document must not keep the others out.
				if errors.Is(err, errInvalidList) {
					log.Printf("Catalog: %v", err)
					continue
				}

				if err != nil {
					return err
				}

				if err := yield(list); err != nil {
					return err
				}

				valid++
			}

			if valid == 0 {
				return errInvalidList
			}

			// Detect source changes before committing.
			latest, err := s.discover(
				ctx, readerBusy,
			)

			if err != nil {
				return err
			}

			if !sameDocuments(documents, latest) {
				return fmt.Errorf("catalog changed during synchronization")
			}

			return checkActivity(ctx, readerBusy)
		},
	)

	if err != nil {
		return nil, err
	}

	s.observed = documents
	s.installedVersion = version

	return &SyncResult{
		CatalogIndexResult: indexed,
		Version:            version,
	}, nil
}
