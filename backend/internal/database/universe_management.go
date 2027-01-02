package database

import (
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"
)

// ErrInvalidUniverseInput indicates invalid user-supplied
// universe metadata or membership identifiers.
var ErrInvalidUniverseInput = errors.New("invalid universe input")

// ErrUniverseNameConflict indicates an existing universe name.
var ErrUniverseNameConflict = errors.New("universe name already exists")

// UniverseInput contains editable custom universe metadata.
type UniverseInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// UniverseMembershipInput contains the complete replacement
// set of explicitly selected universe memberships.
type UniverseMembershipInput struct {
	UniverseIDs []string `json:"universeIds"`
}

// BookUniverseMembership describes an effective assignment.
type BookUniverseMembership struct {
	UniverseID string `json:"universeId"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Evidence   string `json:"evidence"`
}

// BookUniverseAssignments contains current memberships and
// whether automatic classification has been overridden.
type BookUniverseAssignments struct {
	BookID      string                   `json:"bookId"`
	Manual      bool                     `json:"manual"`
	Memberships []BookUniverseMembership `json:"memberships"`
}

// ValidateUniverseInput validates custom universe metadata.
func ValidateUniverseInput(input UniverseInput) error {
	name := strings.TrimSpace(input.Name)

	if name == "" ||
		!utf8.ValidString(name) ||
		utf8.RuneCountInString(name) > 200 ||
		strings.ContainsRune(name, 0) ||
		strings.EqualFold(name, "unclassified") ||
		!utf8.ValidString(input.Description) ||
		utf8.RuneCountInString(input.Description) > 10000 ||
		strings.ContainsRune(input.Description, 0) {
		return ErrInvalidUniverseInput
	}

	return nil
}

// CreateCustomUniverse creates a persistent user-defined
// universe without modifying books or automatic rules.
func CreateCustomUniverse(
	db *sql.DB,
	input UniverseInput,
) (UniverseSummary, error) {
	var result UniverseSummary

	if err := ValidateUniverseInput(input); err != nil {
		return result, err
	}

	id, err := newTimelineID()
	if err != nil {
		return result, err
	}

	tx, err := db.Begin()
	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	name := strings.TrimSpace(input.Name)
	description := strings.TrimSpace(input.Description)

	var exists bool

	err = tx.QueryRow(`
SELECT EXISTS (
    SELECT 1 FROM comic_universes
    WHERE name = ? COLLATE NOCASE
)
`, name).Scan(&exists)

	if err != nil {
		return result, err
	}

	if exists {
		return result, ErrUniverseNameConflict
	}

	_, err = tx.Exec(`
INSERT INTO comic_universes (
    id, name, description, kind
)
VALUES (?, ?, ?, 'custom')
`, id, name, description)

	if err != nil {
		return result, err
	}

	if err := tx.Commit(); err != nil {
		return result, err
	}

	return UniverseSummary{
		ID:          id,
		Name:        name,
		Description: description,
		Kind:        "custom",
	}, nil
}

// requireUniverseBook verifies that a book is available.
func requireUniverseBook(tx *sql.Tx, bookID string) error {
	var id string

	return tx.QueryRow(`
SELECT b.id FROM books b
WHERE b.id = ? AND b.available = 1
  AND EXISTS (
      SELECT 1 FROM libraries l
      WHERE l.id = b.library_id
        AND l.type IN ('comics', 'mixed')
  )
`, bookID).Scan(&id)
}

// GetBookUniverseAssignments retrieves effective memberships
// and the current manual classification mode.
func GetBookUniverseAssignments(
	db *sql.DB,
	bookID string,
) (BookUniverseAssignments, error) {
	result := BookUniverseAssignments{
		BookID:      bookID,
		Memberships: make([]BookUniverseMembership, 0),
	}

	tx, err := db.Begin()
	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	if err := requireUniverseBook(tx, bookID); err != nil {
		return result, err
	}

	err = tx.QueryRow(`
SELECT EXISTS (
    SELECT 1
    FROM comic_universe_manual_modes
    WHERE book_id = ?
)
`, bookID).Scan(&result.Manual)

	if err != nil {
		return result, err
	}

	rows, err := tx.Query(`
WITH effective AS (
`+effectiveUniverseMembership+`
)
SELECT
    e.universe_id,
    u.name,
    e.source,
    e.evidence
FROM effective e
JOIN comic_universes u
    ON u.id = e.universe_id
WHERE e.book_id = ?
ORDER BY u.name COLLATE NOCASE, u.id
`, UniverseRuleVersion, bookID)

	if err != nil {
		return result, err
	}

	defer rows.Close()

	for rows.Next() {
		var item BookUniverseMembership

		if err := rows.Scan(
			&item.UniverseID,
			&item.Name,
			&item.Source,
			&item.Evidence,
		); err != nil {
			return result, err
		}

		result.Memberships = append(
			result.Memberships, item,
		)
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	return result, tx.Commit()
}

// SetBookUniverseAssignments atomically replaces automatic
// and previous manual memberships with user-selected universes.
//
// An empty array explicitly leaves the book unclassified.
func SetBookUniverseAssignments(
	db *sql.DB,
	bookID string,
	input UniverseMembershipInput,
) error {
	if input.UniverseIDs == nil ||
		len(input.UniverseIDs) > 100 {
		return ErrInvalidUniverseInput
	}

	seen := make(map[string]bool)

	for _, id := range input.UniverseIDs {
		if id == "" ||
			len(id) > 100 ||
			id == UnclassifiedUniverseID ||
			seen[id] {
			return ErrInvalidUniverseInput
		}

		seen[id] = true
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := requireUniverseBook(tx, bookID); err != nil {
		return err
	}

	// Validate every universe before replacing memberships.
	for _, id := range input.UniverseIDs {
		var exists bool

		err := tx.QueryRow(`
SELECT EXISTS (
    SELECT 1 FROM comic_universes
    WHERE id = ?
)
`, id).Scan(&exists)

		if err != nil {
			return err
		}

		if !exists {
			return ErrInvalidUniverseInput
		}
	}

	_, err = tx.Exec(`
INSERT INTO comic_universe_manual_modes (book_id)
VALUES (?)
ON CONFLICT(book_id) DO UPDATE SET
    updated_at = unixepoch()
`, bookID)

	if err != nil {
		return err
	}

	_, err = tx.Exec(`
DELETE FROM comic_universe_memberships
WHERE book_id = ?
`, bookID)

	if err != nil {
		return err
	}

	for _, id := range input.UniverseIDs {
		_, err := tx.Exec(`
INSERT INTO comic_universe_memberships (
    universe_id, book_id, source, evidence
)
VALUES (?, ?, 'manual', 'user_assignment')
`, id, bookID)

		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// ResetBookUniverseAssignments restores automatic franchise
// classification using current stored metadata.
func ResetBookUniverseAssignments(
	db *sql.DB,
	bookID string,
) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := requireUniverseBook(tx, bookID); err != nil {
		return err
	}

	_, err = tx.Exec(`
DELETE FROM comic_universe_memberships
WHERE book_id = ?
`, bookID)

	if err != nil {
		return err
	}

	_, err = tx.Exec(`
DELETE FROM comic_universe_manual_modes
WHERE book_id = ?
`, bookID)

	if err != nil {
		return err
	}

	if err := refreshBookUniverse(tx, bookID); err != nil {
		return err
	}

	return tx.Commit()
}
