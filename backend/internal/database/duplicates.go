package database

import (
	"context"
	"database/sql"
)

func migrateFileHashes(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS file_hashes (
    book_id TEXT PRIMARY KEY,
    modified INTEGER NOT NULL,
    size INTEGER NOT NULL,
    hash TEXT NOT NULL,

    FOREIGN KEY(book_id) REFERENCES books(id)
        ON DELETE CASCADE
)`)

	return err
}

// equalSizes selects the comics that share their size with another one of
// the library, joined with the hash of their current content.
const equalSizes = `
FROM books b
LEFT JOIN file_hashes h ON h.book_id = b.id AND h.modified = b.modified AND h.size = b.size
LEFT JOIN cover_matches c ON c.book_id = b.id
WHERE b.available = 1 AND (b.library_id, b.size) IN (
    SELECT library_id, size FROM books WHERE available = 1
    GROUP BY library_id, size HAVING COUNT(*) > 1)
`

// FilesToCompare lists the comics of equal size whose content was not
// hashed yet, and the number of all comics of equal size.
func FilesToCompare(ctx context.Context, db *sql.DB) (books []BookRecord, total int, err error) {
	rows, err := db.QueryContext(ctx, `
SELECT b.id, b.path, b.relative_path, b.modified, b.size, h.hash IS NULL`+equalSizes+`
ORDER BY b.size, b.relative_path
`)
	if err != nil {
		return nil, 0, err
	}

	defer rows.Close()

	for rows.Next() {
		var book BookRecord
		var open bool

		if err := rows.Scan(&book.ID, &book.Path, &book.RelativePath, &book.Modified, &book.Size, &open); err != nil {
			return nil, 0, err
		}

		total++

		if open {
			books = append(books, book)
		}
	}

	return books, total, rows.Err()
}

// SaveFileHash stores the hash of the complete content of a comic.
func SaveFileHash(ctx context.Context, db *sql.DB, book BookRecord, hash string) error {
	_, err := db.ExecContext(ctx, `
INSERT OR REPLACE INTO file_hashes (book_id, modified, size, hash)
SELECT id, ?, ?, ? FROM books WHERE id = ?
`, book.Modified, book.Size, hash, book.ID)

	return err
}

// IdenticalFiles groups the ids of comics with the same content. The one to
// keep comes first: filed in the library, assigned by hand, without a
// counter such as " (2)", and with the more complete name.
func IdenticalFiles(ctx context.Context, db *sql.DB) ([][]string, error) {
	return bookGroups(ctx, db, `
SELECT b.library_id || '|' || h.hash AS content, b.id`+equalSizes+`
  AND h.hash IS NOT NULL
ORDER BY content, b.relative_path LIKE '`+OrganizedFolder+`/%' DESC,
    COALESCE(c.reason IN ('`+ManualMatch+`', '`+OwnMatch+`'), 0) DESC,
    b.relative_path GLOB '* ([0-9]).*', length(b.relative_path) DESC, b.relative_path
`)
}

// SameIssueFiles groups the ids of comics that hold the same issue.
func SameIssueFiles(ctx context.Context, db *sql.DB) ([][]string, error) {
	return bookGroups(ctx, db, `
SELECT version_key, book_id FROM `+bookVersions(anyProgress)+`
WHERE versions > 1
ORDER BY version_key, version_rank
`)
}

// bookGroups reads rows of a key and a book id, ordered by key, and leaves
// out keys with a single book.
func bookGroups(ctx context.Context, db *sql.DB, query string) ([][]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var groups [][]string
	var last string
	var group []string

	finish := func() {
		if len(group) > 1 {
			groups = append(groups, group)
		}
		group = nil
	}

	for rows.Next() {
		var key, id string
		if err := rows.Scan(&key, &id); err != nil {
			return nil, err
		}

		if key != last {
			finish()
			last = key
		}

		group = append(group, id)
	}

	finish()

	return groups, rows.Err()
}

// SameContent reports whether two comics were compared as they are now and
// have the same content.
func SameContent(ctx context.Context, db *sql.DB, a, b BookRecord) (bool, error) {
	var same bool

	err := db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM file_hashes x
JOIN file_hashes y ON y.hash = x.hash AND y.size = x.size AND y.book_id != x.book_id
WHERE x.book_id = ? AND x.modified = ? AND x.size = ?
  AND y.book_id = ? AND y.modified = ? AND y.size = ?
`, a.ID, a.Modified, a.Size, b.ID, b.Modified, b.Size).Scan(&same)

	return same, err
}
