// Package database persists library metadata and single-user reading progress in SQLite.
package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Open opens or creates the SQLite file, configures one connection with WAL, foreign keys and busy timeout, and initializes schema. Caller must close the returned database.
func Open(filename string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", filename)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	}

	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("database configuration: %w", err)
		}
	}

	if err := initialize(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := MigrateAccounts(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("account migration: %w", err)
	}

	if err := migrateLibraries(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("library migration: %w", err)
	}

	// Initialize persistent background cover generation jobs.
	if err := migrateCoverJobs(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("cover job migration: %w", err)
	}

	// Initialize independent book metadata storage.
	if err := migrateBookMetadata(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("metadata migration: %w", err)
	}

	// Initialize provisional series context storage.
	if err := migrateSeriesContext(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("series context migration: %w", err)
	}

	// Initialize persistent series and book membership.
	if err := migrateSeries(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("series migration: %w", err)
	}

	// Initialize automatic series membership invalidation.
	if err := migrateSeriesInvalidation(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("series invalidation migration: %w", err)
	}

	// Initialize persistent metadata extraction jobs.
	if err := migrateMetadataJobs(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("metadata jobs migration: %w", err)
	}

	// Initialize persistent manual metadata corrections.
	if err := migrateMetadataOverrides(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("metadata overrides migration: %w", err)
	}

	if err := migrateCustomArtwork(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("artwork migration: %w", err)
	}

	if err := migrateArtworkUploads(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("artwork upload migration: %w", err)
	}

	if err := migrateReadingTimelines(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("timeline migration: %w", err)
	}

	if err := migrateTimelineConnections(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("timeline connections migration: %w", err)
	}

	if err := migrateTimelineIndexes(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("timeline indexes migration: %w", err)
	}

	if err := migrateReadingMetadata(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("reading metadata migration: %w", err)
	}

	if err := migrateUniverses(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("universe migration: %w", err)
	}

	if err := migrateUniverseState(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("universe state migration: %w", err)
	}

	if err := migrateChronology(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("chronology migration: %w", err)
	}

	if err := migrateChronologyMatching(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("chronology matching migration: %w", err)
	}

	if err := migrateCBLImports(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("CBL migration: %w", err)
	}

	if err := migrateCBLReconciliation(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("CBL reconciliation migration: %w", err)
	}

	if err := migrateChronologyConnections(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("chronology connections migration: %w", err)
	}

	if err := migrateCatalog(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("catalog migration: %w", err)
	}

	if err := migrateCatalogMatching(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("catalog matching migration: %w", err)
	}

	if err := migrateSeriesIdentityOverrides(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("series identity migration: %w", err)
	}

	if err := migrateCollectedEditions(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("collected edition migration: %w", err)
	}

	if err := migrateSlashedSeries(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("series name migration: %w", err)
	}

	if err := migrateJourneys(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("journey migration: %w", err)
	}
	if err := migrateMetronSettings(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("Metron settings migration: %w", err)
	}

	if err := migrateOmnibusArtworkCache(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("omnibus artwork cache migration: %w", err)
	}

	if err := migrateOmnibusAnalysis(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("omnibus analysis migration: %w", err)
	}

	if err := migrateMetronIssues(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("metron issue migration: %w", err)
	}

	if err := migrateMetronArcs(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("metron arc migration: %w", err)
	}

	if err := migrateBookDetails(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("book details migration: %w", err)
	}

	if err := migrateFileHashes(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("file hash migration: %w", err)
	}

	if err := migrateCoverMatches(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("cover match migration: %w", err)
	}

	if err := migrateRealityLore(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("reality lore migration: %w", err)
	}

	if err := ReconcileUniverseMemberships(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("universe reconciliation: %w", err)
	}

	return db, nil
}

// initialize creates the books and reading_progress tables and indexes if absent; returns the schema execution error.
func initialize(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS books (
id TEXT PRIMARY KEY,
title TEXT NOT NULL,
path TEXT NOT NULL UNIQUE,
relative_path TEXT NOT NULL,
format TEXT NOT NULL,
size INTEGER NOT NULL,
modified INTEGER NOT NULL,
page_count INTEGER NOT NULL DEFAULT 0,
available INTEGER NOT NULL DEFAULT 1,
created_at INTEGER NOT NULL DEFAULT (unixepoch()),
updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_books_title
ON books(title COLLATE NOCASE);

CREATE INDEX IF NOT EXISTS idx_books_format
ON books(format);

CREATE TABLE IF NOT EXISTS reading_progress (
book_id TEXT PRIMARY KEY,
current_page INTEGER NOT NULL DEFAULT 1,
completed INTEGER NOT NULL DEFAULT 0,
updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
FOREIGN KEY(book_id) REFERENCES books(id)
ON DELETE CASCADE
);
`)

	return err
}
