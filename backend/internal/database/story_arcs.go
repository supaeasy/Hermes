package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// storyArcs knows the story arcs of the comics in the library.
type storyArcs struct {
	// names and lists hold the arcs whose issues are known, by arcName.
	names map[string]string
	lists map[string][]ArcIssue
	// books holds the arcs of each comic.
	books map[string][]string
	// holders lists the comics that are or contain an issue, by arcKey.
	// Single issues come first, then the smallest collection.
	holders map[string][]string
}

// arcName compares names of arcs the way both sources write them.
func arcName(name string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "the ")
}

// loadStoryArcs combines the issue lists of known arcs with the arcs in
// the metadata. An arc entered by hand replaces what was found.
func loadStoryArcs(executor comicCandidateQuerier) (storyArcs, error) {
	arcs := storyArcs{
		names:   make(map[string]string),
		lists:   make(map[string][]ArcIssue),
		books:   make(map[string][]string),
		holders: make(map[string][]string),
	}

	arcsOf := make(map[string][]string)

	if err := eachRow(executor, `
SELECT arc, series, start_year, number FROM metron_arc_issues ORDER BY arc, position`,
		func(scan func(...any) error) error {
			var arc string
			var issue ArcIssue

			if err := scan(&arc, &issue.Series, &issue.StartYear, &issue.Number); err != nil {
				return err
			}

			name := arcName(arc)
			arcs.names[name] = arc
			arcs.lists[name] = append(arcs.lists[name], issue)

			key := arcKey(issue.Series, issue.StartYear, issue.Number)
			arcsOf[key] = append(arcsOf[key], arc)

			return nil
		}); err != nil {
		return arcs, err
	}

	hold := func(book, key string) {
		if !slices.Contains(arcs.holders[key], book) {
			arcs.holders[key] = append(arcs.holders[key], book)
		}

		for _, arc := range arcsOf[key] {
			if !slices.Contains(arcs.books[book], arc) {
				arcs.books[book] = append(arcs.books[book], arc)
			}
		}
	}

	if err := eachRow(executor, `
SELECT b.id, s.name, COALESCE(s.start_year, 0), COALESCE(o.number, m.number, '')
`+currentSeriesMembership+`
  AND `+bookLanguage("b")+` != 'de'
ORDER BY b.id`,
		func(scan func(...any) error) error {
			var book, series, number string
			var start int

			if err := scan(&book, &series, &start, &number); err != nil {
				return err
			}

			hold(book, arcKey(series, start, number))

			return nil
		}); err != nil {
		return arcs, err
	}

	if err := eachRow(executor, `
SELECT i.book_id, i.reference_json
FROM collected_edition_issues i
JOIN books b ON b.id = i.book_id AND b.available = 1
ORDER BY COUNT(*) OVER (PARTITION BY i.book_id), i.book_id, i.position`,
		func(scan func(...any) error) error {
			var book, encoded string
			if err := scan(&book, &encoded); err != nil {
				return err
			}

			var issue ComicReference
			if err := json.Unmarshal([]byte(encoded), &issue); err != nil {
				return fmt.Errorf("invalid collected issue: %w", err)
			}

			if issue.StartYear != nil {
				hold(book, arcKey(issue.Series, *issue.StartYear, issue.Number))
			}

			return nil
		}); err != nil {
		return arcs, err
	}

	err := eachRow(executor, `
SELECT b.id, COALESCE(o.story_arc, m.story_arc), o.story_arc IS NOT NULL
FROM books b
JOIN book_metadata m ON m.book_id = b.id
LEFT JOIN book_metadata_overrides o ON o.book_id = b.id
WHERE b.available = 1 AND (m.story_arc != '' OR o.story_arc IS NOT NULL)`,
		func(scan func(...any) error) error {
			var book, text string
			var manual bool

			if err := scan(&book, &text, &manual); err != nil {
				return err
			}

			found := arcs.books[book]
			if manual {
				found = nil
			}

			// Names without a list are often another spelling of a known arc.
			known := len(found) > 0

			for name := range strings.SplitSeq(text, ",") {
				if name = strings.TrimSpace(name); name == "" {
					continue
				}

				if listed, ok := arcs.names[arcName(name)]; ok {
					name = listed
				} else if known {
					continue
				}

				if !slices.Contains(found, name) {
					found = append(found, name)
				}
			}

			arcs.books[book] = found

			return nil
		})

	return arcs, err
}

// eachRow runs a query and hands over every row.
func eachRow(
	executor comicCandidateQuerier,
	query string,
	read func(scan func(...any) error) error,
) error {
	rows, err := executor.Query(query)
	if err != nil {
		return err
	}

	defer rows.Close()

	for rows.Next() {
		if err := read(rows.Scan); err != nil {
			return err
		}
	}

	return rows.Err()
}

// StoryArcIssue is an issue of a story arc and the comics that hold it.
// Series is empty for a comic that the list of the arc does not name.
type StoryArcIssue struct {
	Series         string       `json:"series"`
	StartYear      int          `json:"startYear"`
	Number         string       `json:"number"`
	CatalogIssueID int64        `json:"catalogIssueId,omitempty"`
	Books          []BookRecord `json:"books"`
}

// StoryArc lists the issues of an arc in its order. Without Listed only
// the comics of the library are known.
type StoryArc struct {
	Name   string          `json:"name"`
	Listed bool            `json:"listed"`
	Issues []StoryArcIssue `json:"issues"`
}

// steps returns the comics of each issue in order.
func (arc StoryArc) steps() [][]BookRecord {
	steps := make([][]BookRecord, 0, len(arc.Issues))
	for _, issue := range arc.Issues {
		steps = append(steps, issue.Books)
	}

	return steps
}

// GetStoryArcForUser returns a story arc with the comics of the library;
// sql.ErrNoRows means that no comic and no list has this name.
func GetStoryArcForUser(ctx context.Context, userID string, db *sql.DB, name string) (StoryArc, error) {
	arcs, err := loadStoryArcs(db)
	if err != nil {
		return StoryArc{}, err
	}

	return arcs.issues(ctx, userID, db, name)
}

// issues returns one arc with the comics of the library.
func (arcs storyArcs) issues(ctx context.Context, userID string, db *sql.DB, name string) (StoryArc, error) {
	return arcs.arrange(name, func(ids []string) ([]BookRecord, error) {
		return booksByID(ctx, userID, db, ids)
	})
}

// arrange puts the comics of one arc in its order.
func (arcs storyArcs) arrange(name string, load func(ids []string) ([]BookRecord, error)) (StoryArc, error) {
	key := arcName(name)
	list, listed := arcs.lists[key]
	result := StoryArc{Name: strings.TrimSpace(name), Listed: listed, Issues: make([]StoryArcIssue, 0, len(list))}

	if listed {
		result.Name = arcs.names[key]
	}

	var members []string
	for book, names := range arcs.books {
		if slices.ContainsFunc(names, func(other string) bool { return arcName(other) == key }) {
			members = append(members, book)
		}
	}

	for _, issue := range list {
		members = append(members, arcs.holders[arcKey(issue.Series, issue.StartYear, issue.Number)]...)
	}

	books, err := load(members)
	if err != nil {
		return StoryArc{}, err
	}

	slices.SortStableFunc(books, byTitleAndNumber)

	placed := make(map[string]bool)

	for _, issue := range list {
		entry := StoryArcIssue{
			Series: issue.Series, StartYear: issue.StartYear, Number: issue.Number, Books: make([]BookRecord, 0),
		}

		for _, id := range arcs.holders[arcKey(issue.Series, issue.StartYear, issue.Number)] {
			placed[id] = true

			if at := slices.IndexFunc(books, func(b BookRecord) bool { return b.ID == id }); at >= 0 {
				entry.Books = append(entry.Books, books[at])
			}
		}

		result.Issues = append(result.Issues, entry)
	}

	for _, book := range books {
		if !placed[book.ID] {
			result.Issues = append(result.Issues, StoryArcIssue{Books: []BookRecord{book}})
		}
	}

	if len(result.Issues) == 0 {
		return result, sql.ErrNoRows
	}

	return result, nil
}

// byTitleAndNumber puts #9 before #10.
func byTitleAndNumber(a, b BookRecord) int {
	left, leftNumber, _ := strings.Cut(strings.ToLower(a.Title), "#")
	right, rightNumber, _ := strings.Cut(strings.ToLower(b.Title), "#")

	if order := strings.Compare(left, right); order != 0 {
		return order
	}

	return CompareIssueNumbers(leftNumber, rightNumber)
}

// booksByID loads the given comics by title. A version that another one
// stands for is left out.
func booksByID(ctx context.Context, userID string, db *sql.DB, ids []string) ([]BookRecord, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}

	versions, hidden, err := loadVersions(db, userID)
	if err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(ctx, `
SELECT b.id, `+bookDisplayTitle("b")+` AS display_title, b.path, b.relative_path,
    b.format, b.size, b.modified, b.page_count,
    COALESCE(p.current_page, 0), COALESCE(p.completed, 0)
FROM books b
LEFT JOIN `+progressSource(userID)+` p ON p.book_id = b.id
WHERE b.available = 1
  AND b.id IN (SELECT value FROM json_each(?))
  AND b.id NOT IN (SELECT value FROM json_each(?))
ORDER BY display_title COLLATE NOCASE, b.id`, string(encoded), hidden)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var books []BookRecord

	for rows.Next() {
		var book BookRecord

		if err := rows.Scan(
			&book.ID, &book.Title, &book.Path, &book.RelativePath,
			&book.Format, &book.Size, &book.Modified, &book.PageCount,
			&book.CurrentPage, &book.Completed,
		); err != nil {
			return nil, err
		}

		book.Versions = versions[book.ID]
		books = append(books, book)
	}

	return books, rows.Err()
}
