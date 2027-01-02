package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

func GetIssueEditions(ctx context.Context, db *sql.DB, id string) ([]IssueEdition, error) {
	all, err := loadIssueEditions(ctx, db, []string{id})
	result := all[id]
	if result == nil {
		result = []IssueEdition{}
	}
	return result, err
}

// loadIssueEditions batches the bounded visible page. No per-issue archive or
// database requests are needed. Explicit corrections override automatic evidence.
func loadIssueEditions(ctx context.Context, db *sql.DB, ids []string) (map[string][]IssueEdition, error) {
	result := map[string][]IssueEdition{}
	if len(ids) == 0 {
		return result, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	manual := map[string]bool{}
	rows, err := db.QueryContext(ctx, `SELECT s.issue_id,b.id,b.title,s.segment,s.page_start,s.page_end,s.cover_page,s.identity_evidence,s.start_evidence,s.end_evidence,s.cover_evidence,b.modified,b.size,b.page_count,s.shared_pages,
 CASE WHEN s.source_modified=b.modified AND s.source_size=b.size AND (s.page_start IS NULL OR s.page_start<=b.page_count) AND (s.page_end IS NULL OR s.page_end<=b.page_count) AND (s.cover_page IS NULL OR s.cover_page<=b.page_count) THEN 'verified' ELSE 'stale' END
 FROM issue_edition_segments s JOIN books b ON b.id=s.book_id AND b.available=1 WHERE s.issue_id IN (`+marks+`) ORDER BY s.issue_id,b.id,s.segment`, args...)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var id string
		var e IssueEdition
		err = rows.Scan(&id, &e.BookID, &e.Title, &e.Segment, &e.PageStart, &e.PageEnd, &e.CoverPage, &e.IdentityEvidence, &e.StartEvidence, &e.EndEvidence, &e.CoverEvidence, &e.Modified, &e.Size, &e.PageCount, &e.SharedPages, &e.Status)
		if err != nil {
			break
		}
		if e.PageStart == nil && e.Status == "verified" {
			e.Status = "unresolved"
		}
		manual[id+":"+e.BookID] = true
		result[id] = append(result[id], e)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	// Existing standalone matches are playable archives, not verified cover pages.
	rows, err = db.QueryContext(ctx, `SELECT c.identity_hash,b.id,b.title,b.modified,b.size,b.page_count FROM catalog_comics c JOIN catalog_comic_matches m ON m.comic_id=c.id AND m.status='matched' AND m.evidence NOT LIKE '%collected%' JOIN books b ON b.id=m.book_id AND b.available=1 CROSS JOIN catalog_matching_state state WHERE state.id=1 AND state.dirty=0 AND c.identity_hash IN (`+marks+`) ORDER BY b.id`, args...)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var id string
		var e IssueEdition
		err = rows.Scan(&id, &e.BookID, &e.Title, &e.Modified, &e.Size, &e.PageCount)
		if err != nil {
			break
		}
		if manual[id+":"+e.BookID] {
			continue
		}
		e.Segment = 1
		e.IdentityEvidence = "catalog_match"
		e.StartEvidence = "standalone_archive"
		e.EndEvidence = "standalone_archive"
		start := 1
		e.PageStart = &start
		e.Status = "verified"
		// Pages are only counted when a comic is first opened.
		if e.PageCount > 0 {
			end := e.PageCount
			e.PageEnd = &end
		}
		result[id] = append(result[id], e)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	// Collected candidates retain the existing conservative identity matcher.
	rows, err = db.QueryContext(ctx, `SELECT c.id,c.reference_json,ci.reference_json,b.id,b.title,ci.position,ci.page_start,loc.page_start,loc.cover_page,COALESCE(loc.evidence,''),b.modified,b.size,b.page_count
 FROM issue_identities c JOIN collected_edition_issues ci ON ci.reference_json=c.reference_json
 JOIN collected_editions ce ON ce.book_id=ci.book_id
 JOIN books b ON b.id=ci.book_id AND b.available=1 AND b.modified=ce.source_modified AND b.size=ce.source_size
 LEFT JOIN collected_issue_locations loc ON loc.book_id=ci.book_id AND loc.position=ci.position AND loc.source_modified=b.modified AND loc.source_size=b.size
 WHERE c.id IN (`+marks+`) ORDER BY c.id,b.id,ci.position LIMIT 2001`, args...)
	if err != nil {
		return result, err
	}
	count := 0
	for rows.Next() {
		count++
		if count > 2000 {
			err = ErrJourneyInput
			break
		}
		var id, refJSON, candidateJSON, evidence string
		var legacy *int
		var e IssueEdition
		err = rows.Scan(&id, &refJSON, &candidateJSON, &e.BookID, &e.Title, &e.Segment, &legacy, &e.PageStart, &e.CoverPage, &evidence, &e.Modified, &e.Size, &e.PageCount)
		if err != nil {
			break
		}
		if manual[id+":"+e.BookID] {
			continue
		}
		var ref, candidate ComicReference
		if json.Unmarshal([]byte(refJSON), &ref) != nil || json.Unmarshal([]byte(candidateJSON), &candidate) != nil {
			continue
		}
		match := MatchComicCandidates(ref, []ComicMatchCandidate{{BookID: e.BookID, Series: candidate.Series, Number: candidate.Number, NumberKind: candidate.NumberKind, Publisher: candidate.Publisher, StartYear: candidate.StartYear, RunVolume: candidate.RunVolume, PublicationYear: candidate.PublicationYear}})
		if match.Status != "matched" {
			continue
		}
		e.IdentityEvidence = "collected_edition"
		e.Status = "unresolved"
		if legacy != nil && e.PageStart != nil && *legacy != *e.PageStart {
			e.PageStart = nil
			e.CoverPage = nil
			e.Status = "conflict"
		} else {
			if e.PageStart == nil {
				e.PageStart = legacy
				if legacy != nil {
					evidence = "existing_verified_location"
				}
			}
			if e.PageStart != nil && *e.PageStart >= 1 && *e.PageStart <= e.PageCount {
				e.Status = "verified"
				e.StartEvidence = evidence
			} else {
				e.PageStart = nil
			}
			if e.CoverPage != nil && *e.CoverPage >= 1 && *e.CoverPage <= e.PageCount {
				e.CoverEvidence = evidence
			} else {
				e.CoverPage = nil
			}
		}
		result[id] = append(result[id], e)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	return result, err
}

// journeyEditions adds the comics that contain an issue, such as its translation.
// They open at their first page as long as the page the issue starts on is unknown.
func journeyEditions(ctx context.Context, db *sql.DB, ids []string) (map[string][]IssueEdition, error) {
	result, err := loadIssueEditions(ctx, db, ids)
	if err != nil || len(ids) == 0 {
		return result, err
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := db.QueryContext(ctx, `SELECT c.identity_hash,b.id,b.title,b.modified,b.size,b.page_count FROM catalog_comics c JOIN catalog_comic_matches m ON m.comic_id=c.id AND m.status='matched' AND m.evidence LIKE '%collected%' JOIN books b ON b.id=m.book_id AND b.available=1 CROSS JOIN catalog_matching_state state WHERE state.id=1 AND state.dirty=0 AND c.identity_hash IN (`+marks+`) ORDER BY b.id`, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		start := 1
		e := IssueEdition{Segment: 1, PageStart: &start, IdentityEvidence: "collected_edition", StartEvidence: "archive_start", Status: "verified"}
		if err = rows.Scan(&id, &e.BookID, &e.Title, &e.Modified, &e.Size, &e.PageCount); err != nil {
			return result, err
		}
		known := false
		for i, existing := range result[id] {
			if existing.BookID != e.BookID {
				continue
			}
			known = true
			if existing.Status == "unresolved" && existing.IdentityEvidence == "collected_edition" {
				e.Segment, e.CoverPage, e.CoverEvidence = existing.Segment, existing.CoverPage, existing.CoverEvidence
				result[id][i] = e
			}
		}
		if !known {
			result[id] = append(result[id], e)
		}
	}
	return result, rows.Err()
}

// SaveIssueSegment validates a deliberate administrator correction against the
// current archive identity. Unknown boundaries remain NULL; overlaps need consent.
func SaveIssueSegment(ctx context.Context, db *sql.DB, issue string, e IssueEdition) error {
	if e.Segment < 1 || e.Segment > 1000 || e.IdentityEvidence != "manual" {
		return ErrJourneyInput
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var pages int
	var modified, size int64
	err = tx.QueryRowContext(ctx, `SELECT b.page_count,b.modified,b.size FROM books b JOIN libraries l ON l.id=b.library_id WHERE b.id=? AND b.available=1 AND l.type IN ('comics', 'mixed') AND lower(b.format) IN ('cbz','cbr','pdf')`, e.BookID).Scan(&pages, &modified, &size)
	if err != nil {
		return err
	}
	if !sameModified(e.Modified, modified) || size != e.Size {
		return ErrJourneyInput
	}
	for _, p := range []*int{e.PageStart, e.PageEnd, e.CoverPage} {
		if p != nil && (*p < 1 || *p > pages) {
			return ErrJourneyInput
		}
	}
	if e.PageEnd != nil && (e.PageStart == nil || *e.PageEnd < *e.PageStart) {
		return ErrJourneyInput
	}
	if e.PageStart != nil && e.PageEnd != nil && !e.SharedPages {
		var overlaps int
		err = tx.QueryRowContext(ctx, `SELECT count(*) FROM issue_edition_segments WHERE book_id=? AND source_modified=? AND source_size=? AND NOT(issue_id=? AND segment=?) AND page_start<=? AND page_end>=?`, e.BookID, modified, size, issue, e.Segment, *e.PageEnd, *e.PageStart).Scan(&overlaps)
		if err != nil {
			return err
		}
		if overlaps > 0 {
			return ErrJourneyInput
		}
	}
	evidence := func(p *int) string {
		if p != nil {
			return "manual"
		}
		return ""
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO issue_edition_segments(issue_id,book_id,segment,page_start,page_end,cover_page,identity_evidence,start_evidence,end_evidence,cover_evidence,source_modified,source_size,shared_pages) VALUES(?,?,?,?,?,?,'manual',?,?,?,?,?,?) ON CONFLICT(issue_id,book_id,segment) DO UPDATE SET page_start=excluded.page_start,page_end=excluded.page_end,cover_page=excluded.cover_page,identity_evidence=excluded.identity_evidence,start_evidence=excluded.start_evidence,end_evidence=excluded.end_evidence,cover_evidence=excluded.cover_evidence,source_modified=excluded.source_modified,source_size=excluded.source_size,shared_pages=excluded.shared_pages,updated_at=unixepoch()`, issue, e.BookID, e.Segment, e.PageStart, e.PageEnd, e.CoverPage, evidence(e.PageStart), evidence(e.PageEnd), evidence(e.CoverPage), modified, size, e.SharedPages)
	if err != nil {
		return err
	}
	return tx.Commit()
}
