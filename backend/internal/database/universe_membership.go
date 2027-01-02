package database

import (
	"database/sql"
	"errors"
)

// refreshBookUniverse replaces automatic franchise suggestions
// using current extracted metadata and manual metadata corrections.
//
// The caller supplies the existing metadata transaction.
// Explicit manual universe memberships are never removed.
func refreshBookUniverse(
	executor metadataExecutor,
	bookID string,
) error {
	var (
		input    UniverseClassificationInput
		modified int64
		size     int64
		manual   bool
	)

	err := executor.QueryRow(`
SELECT
    COALESCE(o.series, m.series, ''),
    COALESCE(o.publisher, m.publisher, ''),
    b.modified,
    b.size,
    EXISTS (
        SELECT 1
        FROM comic_universe_manual_modes mode
        WHERE mode.book_id = b.id
    )
FROM books b

LEFT JOIN book_metadata m
    ON m.book_id = b.id
    AND m.source_modified = b.modified
    AND m.source_size = b.size

LEFT JOIN book_metadata_overrides o
    ON o.book_id = b.id

WHERE b.id = ?
  AND b.available = 1
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf') AND EXISTS (SELECT 1 FROM libraries l WHERE l.id = b.library_id AND l.type IN ('comics', 'mixed'))
`, bookID).Scan(
		&input.Series,
		&input.Publisher,
		&modified,
		&size,
		&manual,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return err
	}

	_, err = executor.Exec(`
DELETE FROM comic_universe_memberships
WHERE book_id = ?
  AND source = 'automatic'
`, bookID)

	if err != nil {
		return err
	}

	if !manual {
		suggestions := ClassifyComicUniverse(input)

		if len(suggestions) == 0 {
			collected, err := collectedUniverseSuggestions(
				executor, bookID, input.Publisher,
			)

			if err != nil {
				return err
			}

			suggestions = collected
		}

		if len(suggestions) == 0 {
			catalog, err := catalogUniverseSuggestions(
				executor, bookID,
			)

			if err != nil {
				return err
			}

			suggestions = catalog
		}

		if len(suggestions) == 0 {
			suggestions, err = coverUniverseSuggestions(
				executor, bookID,
			)

			if err != nil {
				return err
			}
		}

		if len(suggestions) == 0 {
			folderSuggestions, err := folderUniverseSuggestions(
				executor, bookID,
			)

			if err != nil {
				return err
			}

			suggestions = folderSuggestions
		}

		for _, suggestion := range suggestions {
			_, err := executor.Exec(`
INSERT INTO comic_universe_memberships (
    universe_id,
    book_id,
    source,
    evidence,
    source_modified,
    source_size,
    rule_version
)
VALUES (?, ?, 'automatic', ?, ?, ?, ?)
`,
				suggestion.UniverseID,
				bookID,
				suggestion.Evidence,
				modified,
				size,
				UniverseRuleVersion,
			)

			if err != nil {
				return err
			}
		}
	}

	_, err = executor.Exec(`
INSERT INTO comic_universe_state (
    book_id,
    source_modified,
    source_size,
    rule_version
)
VALUES (?, ?, ?, ?)

ON CONFLICT(book_id) DO UPDATE SET
    source_modified = excluded.source_modified,
    source_size = excluded.source_size,
    rule_version = excluded.rule_version,
    updated_at = unixepoch()
`,
		bookID,
		modified,
		size,
		UniverseRuleVersion,
	)

	return err
}

// ReconcileUniverseMemberships processes current comics whose
// franchise classifications are missing or outdated.
//
// Work is performed in bounded transactions using stored
// metadata only. No source archives are opened.
func ReconcileUniverseMemberships(db *sql.DB) error {
	for {
		count, err := reconcileUniverseBatch(db)

		if err != nil {
			return err
		}

		if count == 0 {
			return nil
		}
	}
}

// reconcileUniverseBatch refreshes at most 256 classifications
// while limiting the duration of an individual transaction.
func reconcileUniverseBatch(db *sql.DB) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	rows, err := tx.Query(`
SELECT b.id
FROM books b

LEFT JOIN comic_universe_state state
    ON state.book_id = b.id

WHERE b.available = 1
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf') AND EXISTS (SELECT 1 FROM libraries l WHERE l.id = b.library_id AND l.type IN ('comics', 'mixed'))

  AND (
      instr(replace(b.relative_path, char(92), '/'), '/') > 0
      OR EXISTS (
          SELECT 1
          FROM book_metadata m
          WHERE m.book_id = b.id
            AND m.source_modified = b.modified
            AND m.source_size = b.size
      )
      OR EXISTS (
          SELECT 1
          FROM book_metadata_overrides o
          WHERE o.book_id = b.id
      )
      OR EXISTS (
          SELECT 1
          FROM collected_editions ce
          WHERE ce.book_id = b.id
            AND ce.source_modified = b.modified
            AND ce.source_size = b.size
      )
  )

  AND (
      state.book_id IS NULL
      OR state.source_modified != b.modified
      OR state.source_size != b.size
      OR state.rule_version != ?
  )

ORDER BY b.id
LIMIT 256
`, UniverseRuleVersion)

	if err != nil {
		return 0, err
	}

	defer rows.Close()

	ids := make([]string, 0, 256)

	for rows.Next() {
		var id string

		if err := rows.Scan(&id); err != nil {
			return 0, err
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return 0, err
	}

	if err := rows.Close(); err != nil {
		return 0, err
	}

	for _, id := range ids {
		if err := refreshBookUniverse(tx, id); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return len(ids), nil
}
