package database

import (
	"database/sql"
	"fmt"
)

// migrateChronologyMatching tracks catalogue changes and
// persistent local matching results independently of lore data.
func migrateChronologyMatching(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	defer tx.Rollback()

	_, err = tx.Exec(`
CREATE TABLE IF NOT EXISTS chronology_matching_state (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    dirty INTEGER NOT NULL DEFAULT 1
        CHECK(dirty IN (0, 1))
);

INSERT OR IGNORE INTO chronology_matching_state (id, dirty)
VALUES (1, 1);

CREATE TABLE IF NOT EXISTS chronology_collected_matches (
    placement_id TEXT PRIMARY KEY,

    FOREIGN KEY(placement_id)
        REFERENCES chronology_placements(id)
        ON DELETE CASCADE
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS chronology_match_results (
    placement_id TEXT PRIMARY KEY,

    status TEXT NOT NULL
        CHECK(status IN (
            'matched',
            'missing',
            'ambiguous',
            'uncertain'
        )),

    candidate_count INTEGER NOT NULL DEFAULT 0,
    checked_at INTEGER NOT NULL DEFAULT (unixepoch()),

    FOREIGN KEY(placement_id)
        REFERENCES chronology_placements(id)
        ON DELETE CASCADE
);
`)

	if err != nil {
		return err
	}

	// These fixed internal identifiers are never user input.
	tables := []string{
		"book_metadata",
		"book_metadata_overrides",
		"book_series_context",
		"series_books",
		"series",
	}

	for _, table := range tables {
		for _, event := range []string{
			"INSERT", "UPDATE", "DELETE",
		} {
			query := fmt.Sprintf(`
CREATE TRIGGER IF NOT EXISTS trg_chronology_dirty_%s_%s
AFTER %s ON %s
BEGIN
    UPDATE chronology_matching_state
    SET dirty = 1
    WHERE id = 1 AND dirty = 0;
END;
`, table, event, event, table)

			if _, err := tx.Exec(query); err != nil {
				return err
			}
		}
	}

	_, err = tx.Exec(`
CREATE TRIGGER IF NOT EXISTS trg_chronology_book_changed
AFTER UPDATE OF available, modified, size, format, library_id
ON books

WHEN OLD.available IS NOT NEW.available
  OR OLD.modified IS NOT NEW.modified
  OR OLD.size IS NOT NEW.size
  OR OLD.format IS NOT NEW.format
  OR OLD.library_id IS NOT NEW.library_id

BEGIN
    UPDATE chronology_matching_state
    SET dirty = 1
    WHERE id = 1 AND dirty = 0;
END;

CREATE TRIGGER IF NOT EXISTS trg_chronology_book_deleted
AFTER DELETE ON books
BEGIN
    UPDATE chronology_matching_state
    SET dirty = 1
    WHERE id = 1 AND dirty = 0;
END;

CREATE TRIGGER IF NOT EXISTS trg_chronology_placement_insert
AFTER INSERT ON chronology_placements
BEGIN
    UPDATE chronology_matching_state
    SET dirty = 1
    WHERE id = 1 AND dirty = 0;
END;

CREATE TRIGGER IF NOT EXISTS trg_chronology_reference_changed
AFTER UPDATE OF
    series_name,
    issue_number,
    number_kind,
    publisher,
    series_start_year,
    run_volume,
    publication_year
ON chronology_placements

WHEN OLD.series_name IS NOT NEW.series_name
  OR OLD.issue_number IS NOT NEW.issue_number
  OR OLD.number_kind IS NOT NEW.number_kind
  OR OLD.publisher IS NOT NEW.publisher
  OR OLD.series_start_year IS NOT NEW.series_start_year
  OR OLD.run_volume IS NOT NEW.run_volume
  OR OLD.publication_year IS NOT NEW.publication_year

BEGIN
    UPDATE chronology_matching_state
    SET dirty = 1
    WHERE id = 1 AND dirty = 0;
END;
`)

	if err != nil {
		return err
	}

	return tx.Commit()
}

// chronologyMatchTask contains the stable identity and
// comic reference of an existing fictional placement.
type chronologyMatchTask struct {
	ID        string
	Reference ComicReference

	// The current result.
	BookID     string
	Status     string
	Candidates int
}

// ReconcileChronologyMatches refreshes automatic matches
// against current local comic identities.
//
// Unchanged catalogues return immediately. Fictional dates,
// source references and reading progress remain untouched.
func ReconcileChronologyMatches(
	db *sql.DB,
) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	var dirty bool

	err = tx.QueryRow(`
SELECT dirty
FROM chronology_matching_state
WHERE id = 1
`).Scan(&dirty)

	if err != nil {
		return 0, err
	}

	if !dirty {
		return 0, nil
	}

	// Rebuild collection evidence in the same transaction
	// as the automatic chronology matches.
	if _, err := tx.Exec(
		"DELETE FROM chronology_collected_matches",
	); err != nil {
		return 0, err
	}

	rows, err := tx.Query(`
SELECT
    p.id,
    p.series_name,
    p.issue_number,
    p.number_kind,
    p.publisher,
    p.series_start_year,
    p.run_volume,
    p.publication_year,
    COALESCE(p.book_id, ''),
    COALESCE(r.status, ''),
    COALESCE(r.candidate_count, 0)
FROM chronology_placements p
LEFT JOIN chronology_match_results r ON r.placement_id = p.id
`)

	if err != nil {
		return 0, err
	}

	defer rows.Close()

	tasks := make([]chronologyMatchTask, 0)

	for rows.Next() {
		var task chronologyMatchTask

		if err := rows.Scan(
			&task.ID,
			&task.Reference.Series,
			&task.Reference.Number,
			&task.Reference.NumberKind,
			&task.Reference.Publisher,
			&task.Reference.StartYear,
			&task.Reference.RunVolume,
			&task.Reference.PublicationYear,
			&task.BookID,
			&task.Status,
			&task.Candidates,
		); err != nil {
			return 0, err
		}

		tasks = append(tasks, task)
	}

	if err := rows.Err(); err != nil {
		return 0, err
	}

	if err := rows.Close(); err != nil {
		return 0, err
	}

	// Avoid loading the library when no lore is installed.
	if len(tasks) > 0 {
		candidates, err := loadComicMatchCandidates(tx)

		if err != nil {
			return 0, err
		}

		index := indexChronologyCandidates(candidates)

		collected, err := loadCollectedMatchIndex(tx)
		if err != nil {
			return 0, err
		}

		update, err := tx.Prepare(`
UPDATE chronology_placements
SET book_id = ?,
    updated_at = unixepoch()
WHERE id = ?
  AND book_id IS NOT ?
`)

		if err != nil {
			return 0, err
		}

		defer update.Close()

		save, err := tx.Prepare(`
INSERT INTO chronology_match_results (
    placement_id,
    status,
    candidate_count,
    checked_at
)
VALUES (?, ?, ?, unixepoch())

ON CONFLICT(placement_id) DO UPDATE SET
    status = excluded.status,
    candidate_count = excluded.candidate_count,
    checked_at = unixepoch()
`)

		if err != nil {
			return 0, err
		}

		defer save.Close()

		for _, task := range tasks {
			reference := task.Reference

			key := chronologyCandidateKey(
				reference.Series,
				reference.Number,
			)

			match, evidence := matchWithCollectedEditions(
				reference,
				index[key],
				collected[key],
				// Reading lists do not tell the kind of a number.
				reference.NumberKind == "" ||
					reference.NumberKind == "unknown",
			)

			if match.Status == "matched" &&
				evidence == "collected_edition" {
				if _, err := tx.Exec(`
INSERT INTO chronology_collected_matches (
    placement_id
)
VALUES (?)
`, task.ID); err != nil {
					return 0, err
				}
			}

			// Most of a chronology stays the same between two runs.
			if match.Status == task.Status &&
				match.BookID == task.BookID &&
				len(match.Candidates) == task.Candidates {
				continue
			}

			var bookID any

			if match.Status == "matched" {
				bookID = match.BookID
			}

			if _, err := update.Exec(
				bookID, task.ID, bookID,
			); err != nil {
				return 0, err
			}

			if _, err := save.Exec(
				task.ID,
				match.Status,
				len(match.Candidates),
			); err != nil {
				return 0, err
			}
		}
	}

	if err := reconcileContainedBooks(tx); err != nil {
		return 0, err
	}

	if err := reconcileCBLMatches(tx); err != nil {
		return 0, err
	}

	_, err = tx.Exec(`
UPDATE chronology_matching_state
SET dirty = 0
WHERE id = 1
`)

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return len(tasks), nil
}
