package database

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
)

const (
	// recentlyFinished is how many finished comics lead to recommendations.
	recentlyFinished = 50
	// maxRecommendations is how many comics the home page offers.
	maxRecommendations = 8
)

// Recommendation is an unread comic that follows one the reader finished.
type Recommendation struct {
	// Kind is "arc", "timeline" or "series".
	Kind string `json:"kind"`
	NextRead
}

// readingPath is a series or timeline with its comics in reading order.
type readingPath struct {
	name  string
	steps [][]BookRecord
}

// RecommendationsForUser continues the story arcs, timelines and series of
// the comics finished last, newest first. Each of them is offered once,
// and not while its next comic is already being read.
func RecommendationsForUser(ctx context.Context, userID string, db *sql.DB) ([]Recommendation, error) {
	result := make([]Recommendation, 0)

	var finished, ids []string

	if err := eachRow(db, `
SELECT b.id, COALESCE(p.completed, 0)
FROM books b
LEFT JOIN `+progressSource(userID)+` p ON p.book_id = b.id
WHERE b.available = 1
ORDER BY p.updated_at DESC, b.id`,
		func(scan func(...any) error) error {
			var id string
			var completed bool

			if err := scan(&id, &completed); err != nil {
				return err
			}

			ids = append(ids, id)

			if completed && len(finished) < recentlyFinished {
				finished = append(finished, id)
			}

			return nil
		}); err != nil || len(finished) == 0 {
		return result, err
	}

	books, err := booksByID(ctx, userID, db, ids)
	if err != nil {
		return result, err
	}

	arcs, err := loadStoryArcs(db)
	if err != nil {
		return result, err
	}

	// Versions that lists do not show are missing here.
	shown := make(map[string]BookRecord, len(books))
	for _, book := range books {
		shown[book.ID] = book
	}

	timelines, err := timelinePaths(db, arcs, shown)
	if err != nil {
		return result, err
	}

	series, err := seriesPaths(db, shown)
	if err != nil {
		return result, err
	}

	offered := make(map[string]bool)

	offer := func(kind, key, name string, steps [][]BookRecord, after string) {
		if offered[kind+key] {
			return
		}

		next, ok := followingBook(steps, []BookRecord{{ID: after}})
		if !ok || next.Completed {
			return
		}

		offered[kind+key] = true

		if next.CurrentPage > 0 || offered[next.ID] {
			return
		}

		offered[next.ID] = true
		next.StoryArcs = arcs.books[next.ID]
		result = append(result, Recommendation{Kind: kind, NextRead: NextRead{Name: name, Book: next}})
	}

	for _, id := range finished {
		for _, name := range arcs.books[id] {
			arc, err := arcs.arrange(name, func(members []string) ([]BookRecord, error) {
				return slices.DeleteFunc(slices.Clone(books), func(book BookRecord) bool {
					return !slices.Contains(members, book.ID)
				}), nil
			})
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}

			if err != nil {
				return result, err
			}

			offer("arc", arcName(name), arc.Name, arc.steps(), id)
		}

		for _, key := range slices.Sorted(maps.Keys(timelines)) {
			offer("timeline", key, timelines[key].name, timelines[key].steps, id)
		}

		for _, key := range slices.Sorted(maps.Keys(series)) {
			offer("series", key, series[key].name, series[key].steps, id)
		}

		if len(result) >= maxRecommendations {
			return result[:maxRecommendations], nil
		}
	}

	return result, nil
}

// timelinePaths returns the comics of the library in each timeline.
func timelinePaths(db *sql.DB, arcs storyArcs, shown map[string]BookRecord) (map[string]*readingPath, error) {
	// Memberships in a reality have no story order.
	ordered, err := chronologyModePredicate("chronology")
	if err != nil {
		return nil, err
	}

	paths := make(map[string]*readingPath)

	err = eachRow(db, `
SELECT u.id, u.name, p.book_id, p.series_name, COALESCE(p.series_start_year, 0), p.issue_number
FROM chronology_placements p
JOIN universe_continuities u ON u.id = p.continuity_id
JOIN chronology_match_results r ON r.placement_id = p.id AND r.status = 'matched'
LEFT JOIN continuity_eras era ON era.id = p.era_id AND era.continuity_id = p.continuity_id
WHERE p.book_id IS NOT NULL`+ordered+`
ORDER BY `+storyOrder,
		func(scan func(...any) error) error {
			var id, name, matched, series, number string
			var start int

			if err := scan(&id, &name, &matched, &series, &start, &number); err != nil {
				return err
			}

			var step []BookRecord

			holders := arcs.holders[arcKey(series, start, number)]
			if !slices.Contains(holders, matched) {
				holders = append(slices.Clone(holders), matched)
			}

			for _, holder := range holders {
				if book, ok := shown[holder]; ok {
					step = append(step, book)
				}
			}

			if paths[id] == nil {
				paths[id] = &readingPath{name: name}
			}

			paths[id].steps = append(paths[id].steps, step)

			return nil
		})

	return paths, err
}

// seriesPaths returns the comics of each series by number.
func seriesPaths(db *sql.DB, shown map[string]BookRecord) (map[string]*readingPath, error) {
	paths := make(map[string]*readingPath)
	members := make(map[string][]SeriesBook)

	if err := eachRow(db, `
SELECT s.id, s.name, b.id, COALESCE(o.number, m.number), COALESCE(o.number_kind, c.number_kind)
`+currentSeriesMembership,
		func(scan func(...any) error) error {
			var id, name, book string
			var member SeriesBook

			if err := scan(&id, &name, &book, &member.Number, &member.NumberKind); err != nil {
				return err
			}

			if record, ok := shown[book]; ok {
				member.BookRecord = record
				paths[id] = &readingPath{name: name}
				members[id] = append(members[id], member)
			}

			return nil
		}); err != nil {
		return nil, err
	}

	for id, books := range members {
		slices.SortFunc(books, func(a, b SeriesBook) int {
			if seriesBookLess(a, b) {
				return -1
			}

			return 1
		})

		for _, book := range books {
			paths[id].steps = append(paths[id].steps, []BookRecord{book.BookRecord})
		}
	}

	return paths, nil
}
