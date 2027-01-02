package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// ChronologyIssueLocation exposes an original issue location
// without interpreting a collection cover as original artwork.
type ChronologyIssueLocation struct {
	Status           string `json:"status"`
	BookID           string `json:"bookId,omitempty"`
	PageStart        *int   `json:"pageStart"`
	CoverPage        *int   `json:"coverPage"`
	Evidence         string `json:"evidence,omitempty"`
	CollectedEdition bool   `json:"collectedEdition"`
	SourceModified   int64  `json:"sourceModified"`
	SourceSize       int64  `json:"sourceSize"`
}

// chronologyLocationCandidate retains a distinct original
// issue identity and its available page evidence.
type chronologyLocationCandidate struct {
	reference ComicReference
	legacy    *int
	start     *int
	cover     *int
	evidence  string
}

// GetChronologyIssueLocation retrieves current page evidence
// for a selected placement without opening comic archives.
//
// Matching and source fingerprints are checked inside one
// consistent transaction.
func GetChronologyIssueLocation(
	ctx context.Context,
	db *sql.DB,
	placementID string,
) (ChronologyIssueLocation, error) {
	result := ChronologyIssueLocation{
		Status: "unresolved",
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		ReadOnly: true,
	})

	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	var reference ComicReference
	var bookID *string
	var pending bool
	var collected bool
	var matchStatus string

	err = tx.QueryRowContext(ctx, `
SELECT
    p.series_name,
    p.issue_number,
    p.number_kind,
    p.publisher,
    p.series_start_year,
    p.run_volume,
    p.publication_year,
    p.book_id,
    state.dirty,
    COALESCE(r.status, 'pending'),
    EXISTS (
        SELECT 1
        FROM chronology_collected_matches cm
        WHERE cm.placement_id = p.id
    )
FROM chronology_placements p
CROSS JOIN chronology_matching_state state
LEFT JOIN chronology_match_results r
    ON r.placement_id = p.id
WHERE p.id = ?
  AND state.id = 1
`, placementID).Scan(
		&reference.Series,
		&reference.Number,
		&reference.NumberKind,
		&reference.Publisher,
		&reference.StartYear,
		&reference.RunVolume,
		&reference.PublicationYear,
		&bookID,
		&pending,
		&matchStatus,
		&collected,
	)

	if err != nil {
		return result, err
	}

	if pending {
		result.Status = "pending"
		return result, nil
	}

	if matchStatus != "matched" || bookID == nil {
		return result, nil
	}

	var pageCount int

	err = tx.QueryRowContext(ctx, `
SELECT b.modified, b.size, b.page_count
FROM books b
JOIN libraries l ON l.id = b.library_id
WHERE b.id = ?
  AND b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
`, *bookID).Scan(
		&result.SourceModified,
		&result.SourceSize,
		&pageCount,
	)

	if err == sql.ErrNoRows {
		return result, nil
	}

	if err != nil {
		return result, err
	}

	result.BookID = *bookID
	result.CollectedEdition = collected

	if pageCount < 1 {
		return result, nil
	}

	if !collected {
		first := 1

		result.PageStart = &first
		result.Status = "standalone"
		result.Evidence = "standalone_archive"

		// Page one is not independently identified as
		// original cover artwork.
		return result, nil
	}

	rows, err := tx.QueryContext(ctx, `
SELECT
    ci.reference_json,
    ci.page_start,
    loc.page_start,
    loc.cover_page,
    COALESCE(loc.evidence, '')
FROM collected_edition_issues ci
JOIN collected_editions ce
    ON ce.book_id = ci.book_id
LEFT JOIN collected_issue_locations loc
    ON loc.book_id = ci.book_id
    AND loc.position = ci.position
    AND loc.source_modified = ce.source_modified
    AND loc.source_size = ce.source_size
WHERE ci.book_id = ?
  AND ci.match_key = ?
  AND ce.source_modified = ?
  AND ce.source_size = ?
ORDER BY ci.position
LIMIT 2001
`, *bookID,
		chronologyCandidateKey(
			reference.Series, reference.Number,
		),
		result.SourceModified,
		result.SourceSize,
	)

	if err != nil {
		return result, err
	}

	defer rows.Close()

	matches := make(
		[]chronologyLocationCandidate, 0, 1,
	)

	checked := 0

	for rows.Next() {
		checked++

		if checked > 2000 {
			return result,
				fmt.Errorf("collection identity limit exceeded")
		}

		var candidate chronologyLocationCandidate
		var encoded string

		if err := rows.Scan(
			&encoded,
			&candidate.legacy,
			&candidate.start,
			&candidate.cover,
			&candidate.evidence,
		); err != nil {
			return result, err
		}

		if err := json.Unmarshal(
			[]byte(encoded), &candidate.reference,
		); err != nil {
			return result, err
		}

		comic := candidate.reference

		match := MatchComicCandidates(
			reference,
			[]ComicMatchCandidate{
				{
					BookID:          *bookID,
					Series:          comic.Series,
					Number:          comic.Number,
					NumberKind:      comic.NumberKind,
					Publisher:       comic.Publisher,
					StartYear:       comic.StartYear,
					RunVolume:       comic.RunVolume,
					PublicationYear: comic.PublicationYear,
				},
			},
		)

		if match.Status == "matched" {
			matches = append(matches, candidate)
		}
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	if len(matches) != 1 {
		if len(matches) > 1 {
			result.Status = "ambiguous"
		}

		return result, nil
	}

	match := matches[0]

	if match.legacy != nil &&
		match.start != nil &&
		*match.legacy != *match.start {
		result.Status = "conflicting_evidence"
		return result, nil
	}

	start := match.start
	evidence := match.evidence

	if start == nil && match.legacy != nil {
		start = match.legacy
		evidence = "existing_verified_location"
	}

	if start == nil ||
		*start < 1 ||
		*start > pageCount {
		return result, nil
	}

	result.PageStart = start
	result.Status = "located"
	result.Evidence = evidence

	if match.cover != nil &&
		*match.cover >= *start &&
		*match.cover <= pageCount {
		result.CoverPage = match.cover
	}

	return result, nil
}
