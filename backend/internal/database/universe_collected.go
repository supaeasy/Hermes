package database

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// classifyCollectedContents derives conservative fallback
// universe suggestions from identified original issues.
//
// Every known issue must support the same membership set.
// Unresolved or contradictory evidence remains unclassified.
func classifyCollectedContents(
	references []ComicReference,
	parentPublisher string,
) []UniverseSuggestion {
	result := make([]UniverseSuggestion, 0)

	if len(references) == 0 ||
		len(references) > 2000 {
		return result
	}

	parent := normalizeComicMatchPublisher(parentPublisher)

	var consensus []string

	for _, reference := range references {
		publisher := normalizeComicMatchPublisher(
			reference.Publisher,
		)

		if strings.TrimSpace(reference.Series) == "" ||
			strings.TrimSpace(reference.Number) == "" ||
			publisher == "" ||
			(reference.StartYear == nil &&
				reference.RunVolume == nil) {
			return result
		}

		if reference.NumberKind != "issue" &&
			reference.NumberKind != "annual" {
			return result
		}

		if parent != "" && parent != publisher {
			return result
		}

		suggestions := ClassifyComicUniverse(
			UniverseClassificationInput{
				Series:    reference.Series,
				Publisher: publisher,
			},
		)

		if len(suggestions) == 0 {
			return result
		}

		ids := make([]string, 0, len(suggestions))

		for _, suggestion := range suggestions {
			ids = append(ids, suggestion.UniverseID)
		}

		sort.Strings(ids)

		if consensus == nil {
			consensus = ids
			continue
		}

		if len(consensus) != len(ids) {
			return result
		}

		for index, id := range ids {
			if consensus[index] != id {
				return result
			}
		}
	}

	for _, id := range consensus {
		result = append(result, UniverseSuggestion{
			UniverseID: id,
			Evidence:   "collected_issue_consensus",
		})
	}

	return result
}

// collectedUniverseSuggestions loads current collected issue
// identities through the existing metadataExecutor interface.
//
// JSON aggregation keeps the query compatible with QueryRow
// and avoids expanding the shared metadata interface.
func collectedUniverseSuggestions(
	executor metadataExecutor,
	bookID string,
	publisher string,
) ([]UniverseSuggestion, error) {
	var count int
	var encoded string

	err := executor.QueryRow(`
SELECT
    COUNT(*),
    COALESCE(json_group_array(reference_json), '[]')
FROM (
    SELECT ci.reference_json
    FROM collected_edition_issues ci
    JOIN collected_editions ce
        ON ce.book_id = ci.book_id
    JOIN books b
        ON b.id = ci.book_id
    JOIN libraries l
        ON l.id = b.library_id
    WHERE ci.book_id = ?
      AND b.available = 1
      AND l.type IN ('comics', 'mixed')
      AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
      AND ce.source_modified = b.modified
      AND ce.source_size = b.size
    ORDER BY ci.position
    LIMIT 2001
)
`, bookID).Scan(&count, &encoded)

	if err != nil {
		return nil, err
	}

	if count == 0 {
		return nil, nil
	}

	if count > 2000 || len(encoded) > 8*1024*1024 {
		return nil,
			fmt.Errorf("collected classification limit exceeded")
	}

	var entries []string

	if err := json.Unmarshal(
		[]byte(encoded), &entries,
	); err != nil {
		return nil, err
	}

	if len(entries) != count {
		return nil,
			fmt.Errorf("collected classification count mismatch")
	}

	references := make(
		[]ComicReference, 0, count,
	)

	for _, entry := range entries {
		var reference ComicReference

		if err := json.Unmarshal(
			[]byte(entry), &reference,
		); err != nil {
			return nil, err
		}

		references = append(references, reference)
	}

	return classifyCollectedContents(
		references, publisher,
	), nil
}
