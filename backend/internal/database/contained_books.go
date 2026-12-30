package database

import "database/sql"

// containedBooks returns an SQL subquery of the comics of their own that
// a collection, in any of its versions, contains.
func containedBooks() string {
	return `(SELECT book_id FROM contained_books
    WHERE collection_id = ? OR collection_id IN ` + sameVersions() + `)`
}

// reconcileContainedBooks refreshes which comics are also part of another
// comic. A comic found inside one that was read already counts as read;
// only once, so that an account can mark it as unread again.
func reconcileContainedBooks(tx *sql.Tx) error {
	candidates, err := loadComicMatchCandidates(tx)
	if err != nil {
		return err
	}

	collected, err := loadCollectedMatchIndex(tx)
	if err != nil {
		return err
	}

	originals := make([]ComicMatchCandidate, 0, len(candidates))

	for _, candidate := range candidates {
		if !candidate.HasOriginals {
			originals = append(originals, candidate)
		}
	}

	index := indexChronologyCandidates(originals)

	type pair struct{ collection, book string }

	rows, err := tx.Query(`SELECT collection_id, book_id FROM contained_books`)
	if err != nil {
		return err
	}

	defer rows.Close()

	// The value tells whether a known pair still applies.
	pairs := make(map[pair]bool)

	for rows.Next() {
		var known pair
		if err := rows.Scan(&known.collection, &known.book); err != nil {
			return err
		}

		pairs[known] = false
	}

	if err := rows.Err(); err != nil {
		return err
	}

	rows.Close()

	for key, issues := range collected {
		for _, issue := range issues {
			match := MatchComicCandidates(ComicReference{
				Series:          issue.Series,
				Number:          issue.Number,
				NumberKind:      issue.NumberKind,
				Publisher:       issue.Publisher,
				StartYear:       issue.StartYear,
				RunVolume:       issue.RunVolume,
				PublicationYear: issue.PublicationYear,
			}, index[key])

			if match.Status != "matched" {
				continue
			}

			found := pair{issue.BookID, match.BookID}
			_, known := pairs[found]
			pairs[found] = true

			if known {
				continue
			}

			if _, err := tx.Exec(`INSERT INTO contained_books (collection_id, book_id) VALUES (?, ?)`,
				found.collection, found.book); err != nil {
				return err
			}

			if _, err := tx.Exec(`
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed, updated_at)
SELECT user_id, ?, 1, 1, updated_at FROM user_reading_progress WHERE book_id = ? AND completed = 1
ON CONFLICT(user_id, book_id) DO UPDATE SET completed = 1
`, found.book, found.collection); err != nil {
				return err
			}
		}
	}

	for known, applies := range pairs {
		if applies {
			continue
		}

		if _, err := tx.Exec(`DELETE FROM contained_books WHERE collection_id = ? AND book_id = ?`,
			known.collection, known.book); err != nil {
			return err
		}
	}

	return nil
}
