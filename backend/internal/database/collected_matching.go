package database

import (
	"encoding/json"
	"fmt"
)

// collectedMatchIndex groups original issue identities
// by the same normalized keys used for standalone comics.
type collectedMatchIndex map[string][]ComicMatchCandidate

// loadCollectedMatchIndex reads current collected issue
// identities without opening their parent archives.
//
// Replaced, unavailable and stale archives are excluded.
func loadCollectedMatchIndex(
	executor comicCandidateQuerier,
) (collectedMatchIndex, error) {
	rows, err := executor.Query(`
SELECT
    b.id,
    b.title,
    ci.reference_json
FROM collected_edition_issues ci
JOIN collected_editions ce ON ce.book_id = ci.book_id
JOIN books b ON b.id = ce.book_id
WHERE b.available = 1 AND EXISTS (
    SELECT 1 FROM libraries l
    WHERE l.id = b.library_id
      AND l.type IN ('comics', 'mixed')
)
  AND b.modified = ce.source_modified
  AND b.size = ce.source_size
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND b.id NOT IN ` + hiddenVersions(anyProgress) + `
ORDER BY b.id, ci.position
`)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	index := make(collectedMatchIndex)

	for rows.Next() {
		var bookID, title, encoded string

		if err := rows.Scan(
			&bookID, &title, &encoded,
		); err != nil {
			return nil, err
		}

		var reference ComicReference

		if err := json.Unmarshal(
			[]byte(encoded), &reference,
		); err != nil {
			return nil, fmt.Errorf(
				"invalid collected issue: %w", err,
			)
		}

		candidate := ComicMatchCandidate{
			BookID:          bookID,
			Title:           title,
			Series:          reference.Series,
			Number:          reference.Number,
			NumberKind:      reference.NumberKind,
			Publisher:       reference.Publisher,
			StartYear:       reference.StartYear,
			RunVolume:       reference.RunVolume,
			PublicationYear: reference.PublicationYear,
		}

		key := chronologyCandidateKey(
			candidate.Series, candidate.Number,
		)

		index[key] = append(index[key], candidate)
	}

	return index, rows.Err()
}

// matchWithCollectedEditions resolves standalone comics
// first, followed by eligible collected issue identities.
//
// Ambiguous standalone matches are not silently replaced
// by collected editions.
//
// A comic with linked originals counts for these alone. A translated
// series numbers its issues differently, even with the same title.
func matchWithCollectedEditions(
	reference ComicReference,
	standalone []ComicMatchCandidate,
	collected []ComicMatchCandidate,
	curated bool,
) (ComicMatchResult, string) {
	matcher := func(
		candidates []ComicMatchCandidate,
	) (ComicMatchResult, string) {
		if curated {
			return matchCBLComic(reference, candidates)
		}

		return MatchComicCandidates(
			reference, candidates,
		), "explicit_identity"
	}

	own := make([]ComicMatchCandidate, 0, len(standalone))

	for _, candidate := range standalone {
		if !candidate.HasOriginals {
			own = append(own, candidate)
		}
	}

	direct, evidence := matcher(own)

	if direct.Status == "matched" ||
		direct.Status == "ambiguous" {
		return direct, evidence
	}

	contained, _ := matcher(collected)

	// The same issue in several editions is owned, not ambiguous.
	if contained.Status == "ambiguous" && sameIssue(contained.Candidates) {
		contained, _ = matcher(contained.Candidates[:1])
	}

	if contained.Status == "matched" {
		return contained, "collected_edition"
	}

	if contained.Status == "ambiguous" {
		return contained, "multiple_collected_editions"
	}

	if direct.Status == "uncertain" {
		return direct, evidence
	}

	return contained, ""
}

// sameIssue reports whether candidates differ only by the book
// that contains them.
func sameIssue(candidates []ComicMatchCandidate) bool {
	for _, candidate := range candidates {
		if !exactComicNumber(candidate.StartYear, candidates[0].StartYear) ||
			normalizeComicMatchPublisher(candidate.Publisher) !=
				normalizeComicMatchPublisher(candidates[0].Publisher) {
			return false
		}
	}

	return len(candidates) > 0
}
