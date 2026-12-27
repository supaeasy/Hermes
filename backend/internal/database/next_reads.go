package database

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// NextRead is the comic that follows in a story arc or a series.
type NextRead struct {
	Name string     `json:"name"`
	Book BookRecord `json:"book"`
}

// NextReads holds what can be read after a comic.
type NextReads struct {
	Arcs   []NextRead `json:"arcs"`
	Series *NextRead  `json:"series"`
}

// NextReadsForUser finds the comics that follow a book in each of its
// story arcs and in its series.
func NextReadsForUser(ctx context.Context, userID string, db *sql.DB, id string) (NextReads, error) {
	result := NextReads{Arcs: make([]NextRead, 0)}

	// Lists show one version of an issue, not always the one just read.
	versions, err := BookVersionsForUser(userID, db, id)
	if err != nil {
		return result, err
	}

	arcs, err := loadStoryArcs(db)
	if err != nil {
		return result, err
	}

	for _, name := range arcs.books[id] {
		arc, err := GetStoryArcForUser(ctx, userID, db, name)
		if err != nil {
			return result, err
		}

		steps := make([][]BookRecord, 0, len(arc.Issues))
		for _, issue := range arc.Issues {
			steps = append(steps, issue.Books)
		}

		if book, ok := followingBook(steps, versions); ok {
			result.Arcs = append(result.Arcs, NextRead{Name: arc.Name, Book: book})
		}
	}

	seriesID, err := SeriesOfBook(db, id)
	if err != nil || seriesID == "" {
		return result, err
	}

	series, err := GetSeriesDetailForUser(userID, db, seriesID)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}

	if err != nil {
		return result, err
	}

	steps := make([][]BookRecord, 0, len(series.Books))
	for _, book := range series.Books {
		steps = append(steps, []BookRecord{book.BookRecord})
	}

	if book, ok := followingBook(steps, versions); ok {
		result.Series = &NextRead{Name: series.Name, Book: book}
	}

	return result, nil
}

// followingBook returns the first comic after the current one that is not
// finished, else simply the next one. Steps are the issues in reading
// order with the comics that hold them. A collection can hold several
// issues with others in between.
func followingBook(steps [][]BookRecord, current []BookRecord) (BookRecord, bool) {
	holdsCurrent := func(books []BookRecord) bool {
		return slices.ContainsFunc(books, func(book BookRecord) bool {
			return slices.ContainsFunc(current, func(version BookRecord) bool { return version.ID == book.ID })
		})
	}

	first := slices.IndexFunc(steps, holdsCurrent)
	if first < 0 {
		return BookRecord{}, false
	}

	var next []BookRecord

	for _, books := range steps[first+1:] {
		if holdsCurrent(books) {
			// What came before the last issue held is behind the reader.
			next = nil
			continue
		}

		if len(books) == 0 {
			continue
		}

		if !slices.ContainsFunc(books, func(book BookRecord) bool { return book.Completed }) {
			return books[0], true
		}

		if next == nil {
			next = books
		}
	}

	if next == nil {
		return BookRecord{}, false
	}

	return next[0], true
}
