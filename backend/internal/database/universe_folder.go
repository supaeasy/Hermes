package database

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
)

// collectionYearSuffix recognizes optional collection years.
var collectionYearSuffix = regexp.MustCompile(
	`\s*\((?:19|20)[0-9]{2}(?:\s*-\s*(?:(?:19|20)[0-9]{2}|present))?\)\s*$`,
)

// classifyCollectionFolder identifies explicit franchise
// collection directories without inferring fictional chronology.
func classifyCollectionFolder(
	relativePath string,
) []UniverseSuggestion {
	path := strings.ReplaceAll(relativePath, `\`, "/")
	path = strings.ReplaceAll(path, "\u2013", "-")

	if strings.HasPrefix(path, "/") {
		return nil
	}

	parts := strings.Split(path, "/")

	if len(parts) < 2 {
		return nil
	}

	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return nil
		}
	}

	name := strings.ToLower(
		strings.TrimSpace(parts[0]),
	)

	name = strings.TrimSpace(
		collectionYearSuffix.ReplaceAllString(name, ""),
	)

	var universe string

	switch name {
	case "marvel omnibus",
		"marvel comics",
		"marvel collection":
		universe = "marvel"

	case "dc omnibus",
		"dc comics",
		"dc collection":
		universe = "dc"

	case "transformers collection",
		"transformers comics",
		"transformers":
		universe = "transformers"

	default:
		return nil
	}

	return []UniverseSuggestion{
		{
			UniverseID: universe,
			Evidence:   "collection_folder",
		},
	}
}

// folderUniverseSuggestions reads directory evidence
// without opening source archives or accessing the network.
func folderUniverseSuggestions(
	executor metadataExecutor,
	bookID string,
) ([]UniverseSuggestion, error) {
	var path string

	err := executor.QueryRow(`
SELECT b.relative_path
FROM books b
JOIN libraries l ON l.id = b.library_id
WHERE b.id = ?
  AND b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
`, bookID).Scan(&path)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return classifyCollectionFolder(path), nil
}
