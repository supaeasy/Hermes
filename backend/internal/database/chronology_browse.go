package database

import "database/sql"

// ContinuitySummary describes a fictional continuity and
// its documented chronology coverage.
type ContinuitySummary struct {
	ID             string `json:"id"`
	UniverseID     string `json:"universeId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Calendar       string `json:"calendar"`
	PlacementCount int    `json:"placementCount"`
	MatchedCount   int    `json:"matchedCount"`
}

// ChronologyNode describes a sourced fictional placement,
// independently of its publication date and local ownership.
type ChronologyNode struct {
	IssueID            string  `json:"issueId,omitempty"`
	ID                 string  `json:"id"`
	Title              string  `json:"title"`
	SeriesName         string  `json:"seriesName"`
	IssueNumber        string  `json:"issueNumber"`
	Publisher          string  `json:"publisher"`
	EraID              *string `json:"eraId"`
	FictionalStartYear *int    `json:"fictionalStartYear"`
	FictionalEndYear   *int    `json:"fictionalEndYear"`
	DateLabel          string  `json:"dateLabel"`
	RelativeOrder      *int    `json:"relativeOrder"`
	Precision          string  `json:"precision"`
	Confidence         string  `json:"confidence"`
	SourceID           string  `json:"sourceId"`
	SourceName         string  `json:"sourceName"`
	SourceKind         string  `json:"sourceKind"`
	SourceVersion      string  `json:"sourceVersion"`
	SourceReference    string  `json:"sourceReference"`
	MatchStatus        string  `json:"matchStatus"`
	BookID             *string `json:"bookId"`
	CoverModified      int64   `json:"coverModified"`
	CoverSize          int64   `json:"coverSize"`
	CollectedEdition   bool    `json:"collectedEdition"`
	Completed          bool    `json:"completed"`
	CurrentPage        int     `json:"currentPage"`
	Notes              string  `json:"notes"`
	// CatalogIssueID is the Grand Comics Database issue, when known.
	CatalogIssueID  int64 `json:"catalogIssueId,omitempty"`
	PublicationYear *int  `json:"publicationYear"`
	SeriesStartYear *int  `json:"-"`
}

// ChronologyResult contains a bounded fictional chronology
// page and the current matching state.
type ChronologyResult struct {
	Branches          []ChronologyBranch     `json:"branches"`
	BranchesTruncated bool                   `json:"branchesTruncated"`
	Connections       []ChronologyConnection `json:"connections"`
	Continuity        ContinuitySummary      `json:"continuity"`
	Nodes             []ChronologyNode       `json:"nodes"`
	Total             int                    `json:"total"`
	Limit             int                    `json:"limit"`
	Offset            int                    `json:"offset"`
	MatchingPending   bool                   `json:"matchingPending"`
}

// ListUniverseContinuities returns continuity identities
// without inventing dates or assigning unverified comics.
func ListUniverseContinuities(
	db *sql.DB,
	universeID string,
) ([]ContinuitySummary, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	if universeID != UnclassifiedUniverseID {
		var id string

		err := tx.QueryRow(`
SELECT id FROM comic_universes
WHERE id = ?
`, universeID).Scan(&id)

		if err != nil {
			return nil, err
		}
	}

	rows, err := tx.Query(`
SELECT
    c.id,
    c.universe_id,
    c.name,
    c.description,
    c.calendar,
    COUNT(p.id),

    COALESCE(SUM(
        CASE WHEN b.available = 1
            AND r.status = 'matched'
            AND state.dirty = 0
        THEN 1 ELSE 0 END
    ), 0)

FROM universe_continuities c

LEFT JOIN chronology_placements p
    ON p.continuity_id = c.id

LEFT JOIN books b
    ON b.id = p.book_id

LEFT JOIN chronology_match_results r
    ON r.placement_id = p.id

CROSS JOIN chronology_matching_state state

WHERE c.universe_id = ?
  AND state.id = 1

GROUP BY c.id
ORDER BY c.name COLLATE NOCASE, c.id
`, universeID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]ContinuitySummary, 0)

	for rows.Next() {
		var item ContinuitySummary

		if err := rows.Scan(
			&item.ID,
			&item.UniverseID,
			&item.Name,
			&item.Description,
			&item.Calendar,
			&item.PlacementCount,
			&item.MatchedCount,
		); err != nil {
			return nil, err
		}

		result = append(result, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}

// GetContinuityChronology retrieves sourced fictional
// placements without opening any comic archives.
//
// Publication dates are never used as fictional dates.
// Display order is not a verified reading sequence.
func GetContinuityChronologyForUser(userID string,
	db *sql.DB,
	continuityID string,
	limit, offset int,
) (ChronologyResult, error) {
	return GetAnchoredChronologyForUser(userID, db, continuityID, limit, offset, "")
}

// GetAnchoredChronology retrieves the bounded page
// containing a requested fictional story placement.
//
// Anchor resolution and page retrieval share a transaction.
func GetAnchoredChronologyForUser(userID string,
	db *sql.DB,
	continuityID string,
	limit, offset int,
	anchorID string,
) (ChronologyResult, error) {
	return GetChronologyByModeForUser(userID, db, continuityID, limit, offset, anchorID, "")
}

// chronologyModePredicate returns a fixed SQL predicate
// without interpolating user-controlled SQL.
func chronologyModePredicate(mode string) (string, error) {
	switch mode {
	case "", "all":
		return "", nil
	case "chronology":
		return ` AND p.source_id NOT IN (
'gcd-reality-issue-sequence-v1',
'gcd-owned-reality-memberships-v1',
'gcd-automatic-reality-memberships-v1'
)`, nil
	case "sequence":
		return ` AND p.source_id IN (
'gcd-reality-issue-sequence-v1',
'gcd-owned-reality-memberships-v1',
'gcd-automatic-reality-memberships-v1'
)`, nil
	case "collection":
		return ` AND b.id IS NOT NULL
AND b.available = 1
AND r.status = 'matched'
AND state.dirty = 0`, nil
	default:
		return "", ErrInvalidChronologyImport
	}
}

// GetChronologyByMode filters placements before counting
// and pagination while preserving legacy anchor requests.
func GetChronologyByModeForUser(userID string,
	db *sql.DB,
	continuityID string,
	limit, offset int,
	anchorID, mode string,
) (ChronologyResult, error) {
	predicate, err := chronologyModePredicate(mode)

	if err != nil {
		return ChronologyResult{}, err
	}

	if anchorID != "" && predicate != "" {
		return ChronologyResult{}, ErrInvalidChronologyImport
	}

	if limit < 1 {
		limit = 100
	}

	if limit > 500 {
		limit = 500
	}

	if offset < 0 {
		offset = 0
	}

	result := ChronologyResult{
		Nodes:  make([]ChronologyNode, 0),
		Limit:  limit,
		Offset: offset,
	}

	tx, err := db.Begin()
	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	err = tx.QueryRow(`
SELECT
    id, universe_id, name, description, calendar
FROM universe_continuities
WHERE id = ?
`, continuityID).Scan(
		&result.Continuity.ID,
		&result.Continuity.UniverseID,
		&result.Continuity.Name,
		&result.Continuity.Description,
		&result.Continuity.Calendar,
	)

	if err != nil {
		return result, err
	}

	err = tx.QueryRow(`
SELECT dirty
FROM chronology_matching_state
WHERE id = 1
`).Scan(&result.MatchingPending)

	if err != nil {
		return result, err
	}

	err = tx.QueryRow(`
SELECT
    COUNT(p.id),

    COALESCE(SUM(
        CASE WHEN b.available = 1
            AND r.status = 'matched'
            AND state.dirty = 0
        THEN 1 ELSE 0 END
    ), 0)

FROM chronology_placements p

LEFT JOIN books b ON b.id = p.book_id

LEFT JOIN chronology_match_results r
    ON r.placement_id = p.id

CROSS JOIN chronology_matching_state state

WHERE p.continuity_id = ?
  AND state.id = 1
`+predicate, continuityID).Scan(
		&result.Total,
		&result.Continuity.MatchedCount,
	)

	if err != nil {
		return result, err
	}

	result.Continuity.PlacementCount = result.Total

	if anchorID != "" {
		var position int

		err := tx.QueryRow(`
WITH ordered AS (
    SELECT
        p.id,
        ROW_NUMBER() OVER (
            ORDER BY
                CASE WHEN p.source_id = 'gcd-reality-issue-sequence-v1'
                    THEN 1 ELSE 0 END,
                CASE WHEN p.fictional_start_year IS NULL
                    THEN 1 ELSE 0 END,
                p.fictional_start_year,
                COALESCE(era.sort_order, 2147483647),
                CASE WHEN p.relative_order IS NULL
                    THEN 1 ELSE 0 END,
                p.relative_order,
                CASE WHEN p.fictional_start_year IS NULL
                    THEN p.series_name ELSE '' END COLLATE NOCASE,
                CASE WHEN p.fictional_start_year IS NULL
                    THEN p.series_start_year END,
                CASE WHEN p.fictional_start_year IS NULL
                    THEN p.run_volume END,
                CASE WHEN p.fictional_start_year IS NULL
                    AND p.issue_number <> ''
                    AND p.issue_number NOT GLOB '*[^0-9]*'
                    THEN 0 ELSE 1 END,
                CASE WHEN p.fictional_start_year IS NULL
                    AND p.issue_number <> ''
                    AND p.issue_number NOT GLOB '*[^0-9]*'
                    THEN CAST(p.issue_number AS INTEGER) END,
                p.title COLLATE NOCASE,
                p.id
        ) - 1 AS position

    FROM chronology_placements p

    LEFT JOIN continuity_eras era
        ON era.id = p.era_id
        AND era.continuity_id = p.continuity_id

    WHERE p.continuity_id = ?
)

SELECT position
FROM ordered
WHERE id = ?
`, continuityID, anchorID).Scan(&position)

		if err != nil {
			return result, err
		}

		offset = (position / limit) * limit
		result.Offset = offset
	}

	rows, err := tx.Query(`
SELECT
    p.id,
    p.title,
    p.series_name,
    p.issue_number,
    p.publisher,
    p.era_id,
    p.fictional_start_year,
    p.fictional_end_year,
    p.date_label,
    p.relative_order,
    p.precision,
    p.confidence,

    s.id,
    s.name,
    s.source_kind,
    s.version,

    COALESCE(
        NULLIF(p.source_reference, ''),
        s.reference
    ),

    CASE
        WHEN state.dirty = 1 THEN 'pending'
        WHEN r.status IS NULL THEN 'pending'
        WHEN r.status = 'matched'
            AND b.id IS NULL THEN 'missing'
        ELSE r.status
    END,

    b.id,
    COALESCE(b.modified, 0),
    COALESCE(b.size, 0),
    CASE WHEN cm.placement_id IS NOT NULL
        AND b.id IS NOT NULL THEN 1 ELSE 0 END,
    COALESCE(rp.completed, 0),
    COALESCE(rp.current_page, 0),

    p.notes,
    p.publication_year,
    p.series_start_year

FROM chronology_placements p

JOIN chronology_sources s
    ON s.id = p.source_id

CROSS JOIN chronology_matching_state state

LEFT JOIN chronology_match_results r
    ON r.placement_id = p.id

LEFT JOIN continuity_eras era
    ON era.id = p.era_id
    AND era.continuity_id = p.continuity_id

LEFT JOIN books b
    ON b.id = p.book_id
    AND b.available = 1
    AND r.status = 'matched'
    AND state.dirty = 0

LEFT JOIN chronology_collected_matches cm
    ON cm.placement_id = p.id

LEFT JOIN `+progressSource(userID)+` rp
    ON rp.book_id = b.id
    AND cm.placement_id IS NULL

WHERE p.continuity_id = ?
  AND state.id = 1
`+predicate+`

ORDER BY
    CASE WHEN p.source_id = 'gcd-reality-issue-sequence-v1'
        THEN 1 ELSE 0 END,
    CASE WHEN p.fictional_start_year IS NULL
        THEN 1 ELSE 0 END,
    p.fictional_start_year,
    COALESCE(era.sort_order, 2147483647),
    CASE WHEN p.relative_order IS NULL
        THEN 1 ELSE 0 END,
    p.relative_order,
    CASE WHEN p.fictional_start_year IS NULL
        THEN p.series_name ELSE '' END COLLATE NOCASE,
    CASE WHEN p.fictional_start_year IS NULL
        THEN p.series_start_year END,
    CASE WHEN p.fictional_start_year IS NULL
        THEN p.run_volume END,
    CASE WHEN p.fictional_start_year IS NULL
        AND p.issue_number <> ''
        AND p.issue_number NOT GLOB '*[^0-9]*'
        THEN 0 ELSE 1 END,
    CASE WHEN p.fictional_start_year IS NULL
        AND p.issue_number <> ''
        AND p.issue_number NOT GLOB '*[^0-9]*'
        THEN CAST(p.issue_number AS INTEGER) END,
    p.title COLLATE NOCASE,
    p.id

LIMIT ? OFFSET ?
`, continuityID, limit, offset)

	if err != nil {
		return result, err
	}

	defer rows.Close()

	for rows.Next() {
		var node ChronologyNode

		if err := rows.Scan(
			&node.ID,
			&node.Title,
			&node.SeriesName,
			&node.IssueNumber,
			&node.Publisher,
			&node.EraID,
			&node.FictionalStartYear,
			&node.FictionalEndYear,
			&node.DateLabel,
			&node.RelativeOrder,
			&node.Precision,
			&node.Confidence,
			&node.SourceID,
			&node.SourceName,
			&node.SourceKind,
			&node.SourceVersion,
			&node.SourceReference,
			&node.MatchStatus,
			&node.BookID,
			&node.CoverModified,
			&node.CoverSize,
			&node.CollectedEdition,
			&node.Completed,
			&node.CurrentPage,
			&node.Notes,
			&node.PublicationYear,
			&node.SeriesStartYear,
		); err != nil {
			return result, err
		}

		result.Nodes = append(result.Nodes, node)
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	result.Connections, err = listVisibleChronologyConnections(
		tx, result.Nodes,
	)

	if err != nil {
		return result, err
	}
	if err = attachChronologyIssueState(tx, userID, result.Nodes); err != nil {
		return result, err
	}

	result.Branches, result.BranchesTruncated, err =
		listChronologyBranches(tx, continuityID, result.Nodes)

	if err != nil {
		return result, err
	}

	return result, tx.Commit()
}
func GetContinuityChronology(db *sql.DB, continuityID string, limit, offset int) (ChronologyResult, error) {
	return GetContinuityChronologyForUser("", db, continuityID, limit, offset)
}
func GetAnchoredChronology(db *sql.DB, continuityID string, limit, offset int, anchorID string) (ChronologyResult, error) {
	return GetAnchoredChronologyForUser("", db, continuityID, limit, offset, anchorID)
}
func GetChronologyByMode(db *sql.DB, continuityID string, limit, offset int, anchorID, mode string) (ChronologyResult, error) {
	return GetChronologyByModeForUser("", db, continuityID, limit, offset, anchorID, mode)
}
