package database

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
)

// progressSource supplies the same read-only relation to all progress joins.
// Hex encoding produces a SQL literal without interpolating SQL syntax from IDs.
// Empty ownership is reserved for legacy tooling; HTTP callers require an identity.
func progressSource(userID string) string {
	if userID == "" {
		return "reading_progress"
	}
	return "(SELECT book_id,current_page,completed,updated_at FROM user_reading_progress WHERE user_id=" + progressOwnerLiteral(userID) + ")"
}

func progressOwnerLiteral(userID string) string {
	return "CAST(X'" + hex.EncodeToString([]byte(userID)) + "' AS TEXT)"
}

func GetProgressForUser(userID string, db *sql.DB, bookID string) (ReadingProgress, error) {
	p := ReadingProgress{BookID: bookID, CurrentPage: 1}
	err := db.QueryRow(`SELECT current_page,completed,updated_at FROM user_reading_progress WHERE user_id=? AND book_id=?`, userID, bookID).Scan(&p.CurrentPage, &p.Completed, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return p, err
}
func SaveProgressForUser(userID string, db *sql.DB, bookID string, page int, completed bool) error {
	if userID == "" {
		return errors.New("account required")
	}
	b, err := GetBookForUser(userID, db, bookID)
	if err != nil {
		return err
	}
	if page < 1 || (b.PageCount > 0 && page > b.PageCount) {
		return fmt.Errorf("invalid page number")
	}
	_, err = db.Exec(`INSERT INTO user_reading_progress(user_id,book_id,current_page,completed,updated_at) VALUES(?,?,?,?,unixepoch())
 ON CONFLICT(user_id,book_id) DO UPDATE SET current_page=excluded.current_page,completed=MAX(user_reading_progress.completed,excluded.completed),updated_at=unixepoch()`, userID, bookID, page, completed)
	if err != nil || !completed {
		return err
	}

	// An issue is read, whichever version or collection was open.
	_, err = db.Exec(`INSERT INTO user_reading_progress(user_id,book_id,current_page,completed,updated_at)
 SELECT ?,id,1,1,unixepoch() FROM books WHERE id<>? AND (id IN `+sameVersions()+` OR id IN `+containedBooks()+`)
 ON CONFLICT(user_id,book_id) DO UPDATE SET completed=1`, userID, bookID, bookID, bookID, bookID)
	return err
}
func MarkCompletedForUser(userID string, db *sql.DB, bookID string) error {
	b, err := GetBookForUser(userID, db, bookID)
	if err != nil {
		return err
	}
	page := b.PageCount
	if page < 1 {
		page = 1
	}
	return SaveProgressForUser(userID, db, bookID, page, true)
}
func ResetProgressForUser(userID string, db *sql.DB, bookID string) error {
	if _, err := db.Exec(`DELETE FROM user_reading_progress WHERE user_id=? AND (book_id=? OR book_id IN `+sameVersions()+`)`, userID, bookID, bookID); err != nil {
		return err
	}

	// Its contents were read only as part of it: they were never opened,
	// and no other finished collection contains them.
	_, err := db.Exec(`DELETE FROM user_reading_progress
 WHERE user_id=? AND current_page=1 AND completed=1 AND book_id IN `+containedBooks()+`
 AND book_id NOT IN (SELECT c.book_id FROM contained_books c JOIN user_reading_progress p ON p.book_id=c.collection_id
  WHERE p.user_id=? AND p.completed=1)`, userID, bookID, bookID, userID)
	return err
}
