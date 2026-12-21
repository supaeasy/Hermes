package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

var ErrJourneyInput = errors.New("invalid journey request")

// JourneyPosition finds a source-ordered step without silently skipping missing
// editions. Only explicit skips and canonical completion are bypassed on resume.
func JourneyPosition(ctx context.Context, db *sql.DB, user, id, step, direction string) (int, error) {
	var position int
	if direction == "resume" {
		err := db.QueryRowContext(ctx, `SELECT s.position FROM journey_steps s JOIN user_journeys u ON u.journey_id=s.journey_id AND u.user_id=? LEFT JOIN user_issue_progress p ON p.issue_id=s.issue_id AND p.user_id=u.user_id LEFT JOIN user_journey_steps us ON us.journey_id=s.journey_id AND us.step_id=s.id AND us.user_id=u.user_id WHERE s.journey_id=? AND s.active=1 AND COALESCE(p.completed,0)=0 AND COALESCE(us.skipped,0)=0 ORDER BY s.position LIMIT 1`, user, id).Scan(&position)
		return position, err
	}
	if direction != "next" && direction != "previous" {
		return 0, ErrJourneyInput
	}
	comparison, order := ">", "ASC"
	if direction == "previous" {
		comparison, order = "<", "DESC"
	}
	err := db.QueryRowContext(ctx, `SELECT s.position FROM journey_steps s JOIN user_journeys u ON u.journey_id=s.journey_id AND u.user_id=? WHERE s.journey_id=? AND s.active=1 AND s.position `+comparison+` (SELECT position FROM journey_steps WHERE journey_id=? AND id=?) ORDER BY s.position `+order+` LIMIT 1`, user, id, id, step).Scan(&position)
	return position, err
}

func journeyKey(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// StartCatalogJourney snapshots source identity, not transient numeric catalog IDs.
// Removed steps remain addressable so source refresh cannot delete personal state.
func StartCatalogJourney(ctx context.Context, db *sql.DB, user string, listID int64) (string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var source, path, name, version string
	var count int
	err = tx.QueryRowContext(ctx, `SELECT l.source_id,l.source_path,l.name,s.version,l.entry_count FROM catalog_reading_lists l JOIN catalog_sources s ON s.id=l.source_id WHERE l.id=?`, listID).Scan(&source, &path, &name, &version, &count)
	if err != nil {
		return "", err
	}
	if count > 10000 {
		return "", ErrJourneyInput
	}
	id := journeyKey(source + "\x00" + path)
	_, err = tx.ExecContext(ctx, `INSERT INTO reading_journeys(id,source_id,source_path,name,source_version) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,source_version=excluded.source_version`, id, source, path, name, version)
	if err != nil {
		return "", err
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.identity_hash,e.position FROM catalog_reading_entries e JOIN catalog_comics c ON c.id=e.comic_id WHERE e.list_id=? ORDER BY e.position LIMIT 10001`, listID)
	if err != nil {
		return "", err
	}
	type step struct {
		issue    string
		position int
	}
	steps := []step{}
	for rows.Next() {
		var s step
		if err = rows.Scan(&s.issue, &s.position); err != nil {
			rows.Close()
			return "", err
		}
		steps = append(steps, s)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return "", err
	}
	if len(steps) == 0 || len(steps) > 10000 {
		return "", ErrJourneyInput
	}
	if _, err = tx.ExecContext(ctx, `UPDATE journey_steps SET active=0 WHERE journey_id=?`, id); err != nil {
		return "", err
	}
	occurrences := map[string]int{}
	first := ""
	for _, s := range steps {
		occurrences[s.issue]++
		sid := journeyKey(fmt.Sprintf("%s:%d", s.issue, occurrences[s.issue]))
		if first == "" {
			first = sid
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO journey_steps(journey_id,id,issue_id,position,active) VALUES(?,?,?,?,1) ON CONFLICT(journey_id,id) DO UPDATE SET position=excluded.position,active=1`, id, sid, s.issue, s.position)
		if err != nil {
			return "", err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO user_journeys(user_id,journey_id,step_id) VALUES(?,?,?) ON CONFLICT(user_id,journey_id) DO NOTHING`, user, id, first)
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}

type IssueEdition struct {
	BookID           string `json:"bookId"`
	Title            string `json:"title"`
	Segment          int    `json:"segment"`
	PageStart        *int   `json:"pageStart"`
	PageEnd          *int   `json:"pageEnd"`
	CoverPage        *int   `json:"coverPage"`
	IdentityEvidence string `json:"identityEvidence"`
	StartEvidence    string `json:"startEvidence"`
	EndEvidence      string `json:"endEvidence"`
	CoverEvidence    string `json:"coverEvidence"`
	Modified         int64  `json:"modified"`
	Size             int64  `json:"size"`
	PageCount        int    `json:"pageCount"`
	Status           string `json:"status"`
	SharedPages      bool   `json:"sharedPages"`
}

type JourneyStep struct {
	Resume        *JourneyResume `json:"resume"`
	ID            string         `json:"id"`
	IssueID       string         `json:"issueId"`
	Position      int            `json:"position"`
	Comic         ComicReference `json:"comic"`
	Completed     bool           `json:"completed"`
	Skipped       bool           `json:"skipped"`
	PreferredBook string         `json:"preferredBook"`
	Status        string         `json:"status"`
	Editions      []IssueEdition `json:"editions"`
}

type JourneyResume struct {
	BookID   string `json:"bookId"`
	Page     int    `json:"page"`
	Modified int64  `json:"modified"`
	Size     int64  `json:"size"`
}

// sameModified compares at the precision of a browser: file times in nanoseconds
// exceed what JavaScript numbers hold exactly and come back rounded.
func sameModified(sent, stored int64) bool {
	return float64(sent) == float64(stored)
}

func SaveJourneyResume(ctx context.Context, db *sql.DB, user, id, step string, resume JourneyResume) error {
	var issue string
	if err := db.QueryRowContext(ctx, `SELECT s.issue_id FROM journey_steps s JOIN user_journeys u ON u.journey_id=s.journey_id AND u.user_id=? WHERE s.journey_id=? AND s.id=? AND s.active=1`, user, id, step).Scan(&issue); err != nil {
		return err
	}
	editions, err := journeyEditions(ctx, db, []string{issue})
	if err != nil {
		return err
	}
	valid := false
	for _, e := range editions[issue] {
		if e.BookID == resume.BookID && e.Status == "verified" && e.PageStart != nil && resume.Page >= *e.PageStart && resume.Page <= e.PageCount && (e.PageEnd == nil || resume.Page <= *e.PageEnd) && sameModified(resume.Modified, e.Modified) && resume.Size == e.Size {
			resume.Modified = e.Modified
			valid = true
			break
		}
	}
	if !valid {
		return ErrJourneyInput
	}
	result, err := db.ExecContext(ctx, `INSERT INTO user_journey_resume(user_id,journey_id,step_id,book_id,page,source_modified,source_size) SELECT ?,?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM books WHERE id=? AND modified=? AND size=? AND available=1) ON CONFLICT(user_id,journey_id,step_id) DO UPDATE SET book_id=excluded.book_id,page=excluded.page,source_modified=excluded.source_modified,source_size=excluded.source_size`, user, id, step, resume.BookID, resume.Page, resume.Modified, resume.Size, resume.BookID, resume.Modified, resume.Size)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrJourneyInput
	}
	return nil
}

type Journey struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Source    string        `json:"source"`
	Version   string        `json:"version"`
	Current   string        `json:"current"`
	Total     int           `json:"total"`
	Completed int           `json:"completed"`
	Steps     []JourneyStep `json:"steps"`
	Offset    int           `json:"offset"`
}

func GetJourney(ctx context.Context, db *sql.DB, user, id string, offset, limit int) (Journey, error) {
	result := Journey{ID: id, Steps: []JourneyStep{}}
	limit, offset = catalogBrowseBounds(limit, offset, 48)
	result.Offset = offset
	err := db.QueryRowContext(ctx, `SELECT j.name,COALESCE(s.name,j.source_id),j.source_version,u.step_id FROM reading_journeys j JOIN user_journeys u ON u.journey_id=j.id AND u.user_id=? LEFT JOIN catalog_sources s ON s.id=j.source_id WHERE j.id=?`, user, id).Scan(&result.Name, &result.Source, &result.Version, &result.Current)
	if err != nil {
		return result, err
	}
	err = db.QueryRowContext(ctx, `SELECT count(*),COALESCE(sum(p.completed),0) FROM journey_steps s LEFT JOIN user_issue_progress p ON p.issue_id=s.issue_id AND p.user_id=? WHERE s.journey_id=? AND s.active=1`, user, id).Scan(&result.Total, &result.Completed)
	if err != nil {
		return result, err
	}
	rows, err := db.QueryContext(ctx, `SELECT s.id,s.issue_id,s.position,i.reference_json,COALESCE(p.completed,0),COALESCE(us.skipped,0),COALESCE(us.book_id,'') FROM journey_steps s JOIN issue_identities i ON i.id=s.issue_id LEFT JOIN user_issue_progress p ON p.issue_id=s.issue_id AND p.user_id=? LEFT JOIN user_journey_steps us ON us.journey_id=s.journey_id AND us.step_id=s.id AND us.user_id=? WHERE s.journey_id=? AND s.active=1 ORDER BY s.position LIMIT ? OFFSET ?`, user, user, id, limit, offset)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var step JourneyStep
		var encoded string
		err = rows.Scan(&step.ID, &step.IssueID, &step.Position, &encoded, &step.Completed, &step.Skipped, &step.PreferredBook)
		if err != nil {
			break
		}
		err = json.Unmarshal([]byte(encoded), &step.Comic)
		if err != nil {
			break
		}
		result.Steps = append(result.Steps, step)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	ids := make([]string, len(result.Steps))
	for i, s := range result.Steps {
		ids[i] = s.IssueID
	}
	editions, err := journeyEditions(ctx, db, ids)
	if err != nil {
		return result, err
	}
	for i := range result.Steps {
		step := &result.Steps[i]
		step.Editions = editions[step.IssueID]
		if step.Editions == nil {
			step.Editions = []IssueEdition{}
		}
		step.Status = "missing"
		if len(step.Editions) > 0 {
			step.Status = "unresolved"
		}
		for _, edition := range step.Editions {
			if edition.Status == "verified" {
				step.Status = "owned"
				break
			}
		}
	}
	rows, err = db.QueryContext(ctx, `SELECT r.step_id,r.book_id,r.page,r.source_modified,r.source_size FROM user_journey_resume r JOIN books b ON b.id=r.book_id AND b.modified=r.source_modified AND b.size=r.source_size AND b.available=1 WHERE r.user_id=? AND r.journey_id=? AND r.step_id IN (SELECT id FROM journey_steps WHERE journey_id=? AND active=1 ORDER BY position LIMIT ? OFFSET ?)`, user, id, id, limit, offset)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var step string
		var resume JourneyResume
		if err = rows.Scan(&step, &resume.BookID, &resume.Page, &resume.Modified, &resume.Size); err != nil {
			break
		}
		for i := range result.Steps {
			if result.Steps[i].ID == step {
				copy := resume
				result.Steps[i].Resume = &copy
				result.Steps[i].PreferredBook = resume.BookID
			}
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	return result, nil
}

// SetJourneyState changes only the session owner's progress, never archive progress.
func SetJourneyState(ctx context.Context, db *sql.DB, user, id, stepID, action, bookID string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var issue string
	err = tx.QueryRowContext(ctx, `SELECT s.issue_id FROM journey_steps s JOIN user_journeys u ON u.journey_id=s.journey_id AND u.user_id=? WHERE s.journey_id=? AND s.id=? AND s.active=1`, user, id, stepID).Scan(&issue)
	if err != nil {
		return err
	}
	switch action {
	case "complete", "uncomplete":
		_, err = tx.ExecContext(ctx, `INSERT INTO user_issue_progress(user_id,issue_id,completed) VALUES(?,?,?) ON CONFLICT(user_id,issue_id) DO UPDATE SET completed=excluded.completed,updated_at=unixepoch()`, user, issue, action == "complete")
	case "skip", "unskip":
		_, err = tx.ExecContext(ctx, `INSERT INTO user_journey_steps(user_id,journey_id,step_id,skipped) VALUES(?,?,?,?) ON CONFLICT(user_id,journey_id,step_id) DO UPDATE SET skipped=excluded.skipped`, user, id, stepID, action == "skip")
	case "select":
		_, err = tx.ExecContext(ctx, `UPDATE user_journeys SET step_id=?,updated_at=unixepoch() WHERE user_id=? AND journey_id=?`, stepID, user, id)
	default:
		return ErrJourneyInput
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
