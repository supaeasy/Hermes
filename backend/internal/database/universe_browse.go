package database

import (
	"database/sql"
	"strings"
)

// UnclassifiedUniverseID identifies the virtual collection
// of available books without effective universe memberships.
const UnclassifiedUniverseID = "unclassified"

// UniverseSummary describes a franchise or custom universe
// with live reading statistics and a local cover reference.
type UniverseSummary struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Kind           string `json:"kind"`
	BookCount      int    `json:"bookCount"`
	CompletedCount int    `json:"completedCount"`
	ReadingCount   int    `json:"readingCount"`
	TimelineCount  int    `json:"timelineCount"`
	CoverBookID    string `json:"coverBookId"`
	CoverModified  int64  `json:"coverModified"`
	CoverSize      int64  `json:"coverSize"`
}

// UniverseBook represents an available book and the
// provenance of its effective universe membership.
type UniverseBook struct {
	BookRecord
	MembershipSource string `json:"membershipSource"`
	Evidence         string `json:"evidence"`
}

// UniverseBookResult contains a paginated universe collection.
type UniverseBookResult struct {
	Books  []UniverseBook `json:"books"`
	Total  int            `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
}

// effectiveUniverseMembership excludes stale automatic
// classifications and gives manual assignments priority.
const effectiveUniverseMembership = `
SELECT
    um.universe_id,
    um.book_id,
    um.source,
    um.evidence
FROM comic_universe_memberships um

JOIN books b ON b.id = um.book_id

LEFT JOIN comic_universe_manual_modes mode
    ON mode.book_id = b.id

WHERE b.available = 1 AND EXISTS (SELECT 1 FROM libraries l WHERE l.id = b.library_id AND l.type IN ('comics', 'mixed'))
  AND (
      um.source = 'manual'
      OR (
          um.source = 'automatic'
          AND mode.book_id IS NULL
          AND um.source_modified = b.modified
          AND um.source_size = b.size
          AND um.rule_version = ?
      )
  )
`

// ListUniverses retrieves stored universe collections and
// the virtual unclassified collection without opening archives.
//
// Books may belong to multiple universes, so universe counts
// must not be summed as a unique library-wide total.
func ListUniversesForUser(userID string, db *sql.DB) ([]UniverseSummary, error) {
	rows, err := db.Query(`
WITH effective AS (
`+effectiveUniverseMembership+`
),
hidden AS MATERIALIZED `+hiddenVersions(progressSource(userID))+`,
members AS (
    SELECT DISTINCT universe_id, book_id
    FROM effective
    WHERE book_id NOT IN (SELECT book_id FROM hidden)

    UNION ALL

    SELECT 'unclassified', b.id
    FROM books b
    WHERE b.available = 1 AND EXISTS (SELECT 1 FROM libraries l WHERE l.id = b.library_id AND l.type IN ('comics', 'mixed'))
      AND NOT EXISTS (
          SELECT 1
          FROM effective e
          WHERE e.book_id = b.id
      )
      AND b.id NOT IN (SELECT book_id FROM hidden)
),
universes AS (
    SELECT id, name, description, kind
    FROM comic_universes

    UNION ALL

    SELECT
        'unclassified',
        'Unclassified',
        'Books without an assigned universe',
        'virtual'
),
ranked AS (
    SELECT
        m.universe_id,
        b.id AS book_id,
        b.modified,
        b.size,
        COALESCE(rp.completed, 0) AS completed,
        COALESCE(rp.current_page, 0) AS current_page,

        ROW_NUMBER() OVER (
            PARTITION BY m.universe_id
            ORDER BY
                CASE WHEN lower(b.format)
                    IN ('cbz', 'cbr', 'pdf') THEN 0 ELSE 1 END,
                -- Prefer recognizable franchise-specific artwork.
                CASE
                    WHEN m.universe_id = 'transformers' THEN
                        CASE
                            WHEN lower(b.title) LIKE '%g.i.%joe%'
                              OR lower(b.title) LIKE '%gi joe%'
                              OR lower(b.title) LIKE '%star trek%'
                              OR lower(b.title) LIKE '% vs%'
                              OR lower(b.title) LIKE '%crossover%'
                            THEN 2
                            WHEN lower(b.title) LIKE '%transformers%'
                            THEN 0
                            ELSE 1
                        END
                    WHEN m.universe_id = 'gi-joe' THEN
                        CASE
                            WHEN lower(b.title) LIKE '%transformers%'
                            THEN 1
                            ELSE 0
                        END
                    ELSE 0
                END,
                -- Prefer franchise-exclusive representative artwork.
                CASE WHEN EXISTS (
                    SELECT 1
                    FROM members other
                    WHERE other.book_id = m.book_id
                      AND other.universe_id <> m.universe_id
                ) THEN 1 ELSE 0 END,
                b.title COLLATE NOCASE,
                b.id
        ) AS cover_rank

    FROM members m

    JOIN books b ON b.id = m.book_id

    LEFT JOIN `+progressSource(userID)+` rp
        ON rp.book_id = b.id
)
SELECT
    u.id,
    u.name,
    u.description,
    u.kind,

    COUNT(r.book_id),

    COALESCE(SUM(
        CASE WHEN r.completed = 1
        THEN 1 ELSE 0 END
    ), 0),

    COALESCE(SUM(
        CASE WHEN r.completed = 0
              AND r.current_page > 0
        THEN 1 ELSE 0 END
    ), 0),

    (
        SELECT COUNT(*)
        FROM universe_timelines ut
        WHERE ut.universe_id = u.id
    ),

    COALESCE(MAX(
        CASE WHEN r.cover_rank = 1
        THEN r.book_id END
    ), ''),

    COALESCE(MAX(
        CASE WHEN r.cover_rank = 1
        THEN r.modified END
    ), 0),

    COALESCE(MAX(
        CASE WHEN r.cover_rank = 1
        THEN r.size END
    ), 0)

FROM universes u

LEFT JOIN ranked r
    ON r.universe_id = u.id

GROUP BY u.id

HAVING COUNT(r.book_id) > 0
    OR u.kind = 'custom'
    OR u.kind = 'virtual'
    OR EXISTS (
        SELECT 1 FROM universe_timelines ut
        WHERE ut.universe_id = u.id
    )

ORDER BY
    CASE WHEN u.id = 'unclassified'
        THEN 1 ELSE 0 END,
    u.name COLLATE NOCASE,
    u.id
`, UniverseRuleVersion)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]UniverseSummary, 0)

	for rows.Next() {
		var item UniverseSummary

		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&item.Description,
			&item.Kind,
			&item.BookCount,
			&item.CompletedCount,
			&item.ReadingCount,
			&item.TimelineCount,
			&item.CoverBookID,
			&item.CoverModified,
			&item.CoverSize,
		); err != nil {
			return nil, err
		}

		result = append(result, item)
	}

	return result, rows.Err()
}

// ListUniverseBooks retrieves available books in a universe
// with bounded pagination and optional title search.
//
// The unclassified collection includes comic-library books
// without an effective universe membership.
func ListUniverseBooksForUser(userID string,
	db *sql.DB,
	universeID, search string,
	limit, offset int,
) (UniverseBookResult, error) {
	if limit < 1 {
		limit = 48
	}

	if limit > 200 {
		limit = 200
	}

	if offset < 0 {
		offset = 0
	}

	result := UniverseBookResult{
		Books:  make([]UniverseBook, 0),
		Limit:  limit,
		Offset: offset,
	}

	tx, err := db.Begin()
	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	if universeID != UnclassifiedUniverseID {
		var exists bool

		err := tx.QueryRow(`
SELECT EXISTS (
    SELECT 1
    FROM comic_universes
    WHERE id = ?
)
`, universeID).Scan(&exists)

		if err != nil {
			return result, err
		}

		if !exists {
			return result, sql.ErrNoRows
		}
	}

	badges, err := loadBookBadges(tx, userID)
	if err != nil {
		return result, err
	}

	membership := `
JOIN effective e
    ON e.book_id = b.id
    AND e.universe_id = ?
`

	args := []any{
		UniverseRuleVersion,
		universeID,
	}

	source := "e.source"
	evidence := "e.evidence"

	if universeID == UnclassifiedUniverseID {
		membership = `
LEFT JOIN effective e
    ON e.book_id = b.id
`
		args = []any{UniverseRuleVersion}
		source = "'unclassified'"
		evidence = "''"
	}

	filter := " WHERE b.available = 1 AND EXISTS (SELECT 1 FROM libraries l WHERE l.id = b.library_id AND l.type IN ('comics', 'mixed')) " +
		" AND b.id NOT IN " + hiddenVersions(progressSource(userID))

	if universeID == UnclassifiedUniverseID {
		filter += " AND e.book_id IS NULL "
	}

	search = strings.TrimSpace(search)

	if search != "" {
		filter += " AND instr(lower(" +
			bookDisplayTitle("b") +
			"), lower(?)) > 0 "

		args = append(args, search)
	}

	prefix := "WITH effective AS (" +
		effectiveUniverseMembership + ") "

	from := " FROM books b " + membership

	err = tx.QueryRow(
		prefix+
			"SELECT COUNT(DISTINCT b.id)"+
			from+filter,
		args...,
	).Scan(&result.Total)

	if err != nil {
		return result, err
	}

	query := prefix + `
SELECT
    b.id,
    ` + bookDisplayTitle("b") + `,
    b.relative_path,
    b.format,
    b.size,
    b.modified,
    b.page_count,
    COALESCE(rp.current_page, 0),
    COALESCE(rp.completed, 0),
    ` + source + `,
    ` + evidence +
		from + `
LEFT JOIN ` + progressSource(userID) + ` rp
    ON rp.book_id = b.id
` + filter + `
ORDER BY
    ` + bookDisplayTitle("b") + ` COLLATE NOCASE,
    b.id

LIMIT ? OFFSET ?
`

	args = append(args, limit, offset)

	rows, err := tx.Query(query, args...)
	if err != nil {
		return result, err
	}

	defer rows.Close()

	for rows.Next() {
		var book UniverseBook

		if err := rows.Scan(
			&book.ID,
			&book.Title,
			&book.RelativePath,
			&book.Format,
			&book.Size,
			&book.Modified,
			&book.PageCount,
			&book.CurrentPage,
			&book.Completed,
			&book.MembershipSource,
			&book.Evidence,
		); err != nil {
			return result, err
		}

		badges.add(&book.BookRecord)
		result.Books = append(result.Books, book)
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	if err := tx.Commit(); err != nil {
		return result, err
	}

	return result, nil
}
