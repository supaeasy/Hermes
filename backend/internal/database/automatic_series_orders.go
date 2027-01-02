package database

import (
	"database/sql"
	"sort"
	"strings"
)

// automaticSeriesGroup contains current issues belonging
// to a specific series identity rather than a title alone.
type automaticSeriesGroup struct {
	ID        string
	Name      string
	Publisher string
	Books     []SeriesBook
}

// applyAutomaticOrderYears populates actual publication
// years and the known publication range of a reading plan.
//
// Missing dates remain unknown. Publication dates do not
// establish fictional chronology.
func applyAutomaticOrderYears(
	plan *AutomaticReadingOrder,
	years map[string]*int,
) {
	plan.StartYear = nil
	plan.EndYear = nil
	plan.DateBasis = "publication"

	for i := range plan.Entries {
		entry := &plan.Entries[i]

		entry.PublicationYear = nil

		if entry.Missing {
			continue
		}

		year := years[entry.BookID]

		if year == nil || *year < 1 || *year > 9999 {
			continue
		}

		entry.PublicationYear = year

		if plan.StartYear == nil ||
			*year < *plan.StartYear {
			plan.StartYear = year
		}

		if plan.EndYear == nil ||
			*year > *plan.EndYear {
			plan.EndYear = year
		}
	}
}

// buildAutomaticSeriesOrder creates an issue-number
// reading sequence for one existing series run.
//
// Duplicate issue identities, annual placement and unknown
// numbering require review rather than invented chronology.
func buildAutomaticSeriesOrder(
	group automaticSeriesGroup,
	memberships map[string][]string,
) AutomaticReadingOrder {
	plan := AutomaticReadingOrder{
		ID: automaticOrderID(
			"series", "", group.ID,
		),
		Name:        group.Name,
		Publisher:   group.Publisher,
		Kind:        "series",
		Provenance:  "series_numbering",
		Status:      "suggested",
		DateBasis:   "publication",
		Entries:     make([]AutomaticReadingEntry, 0),
		UniverseIDs: make([]string, 0),
	}

	books := append(
		[]SeriesBook(nil), group.Books...,
	)

	sort.SliceStable(books, func(i, j int) bool {
		return seriesBookLess(books[i], books[j])
	})

	universeSet := make(map[string]bool)
	positions := make(map[string]bool)
	years := make(map[string]*int)

	for _, book := range books {
		number := normalizeComicMatchNumber(book.Number)
		kind := book.NumberKind

		positionKey := kind + "\x00" + number

		if number == "" ||
			kind == "" ||
			kind == "unknown" ||
			kind == "annual" ||
			positions[positionKey] {
			plan.Status = "conflicting"
		}

		positions[positionKey] = true

		plan.Entries = append(
			plan.Entries,
			AutomaticReadingEntry{
				BookID:          book.ID,
				Title:           book.Title,
				Position:        book.Number,
				Completed:       book.Completed,
				PublicationYear: book.Year,
			},
		)

		years[book.ID] = book.Year

		if book.Completed {
			plan.CompletedCount++
		}

		for _, id := range memberships[book.ID] {
			universeSet[id] = true
		}
	}

	for id := range universeSet {
		plan.UniverseIDs = append(
			plan.UniverseIDs, id,
		)
	}

	sort.Strings(plan.UniverseIDs)

	applyAutomaticOrderYears(&plan, years)

	if plan.Status != "conflicting" {
		for _, entry := range plan.Entries {
			if entry.Completed {
				continue
			}

			plan.NextBookID = entry.BookID
			plan.NextPosition = entry.Position
			break
		}
	}

	return plan
}

// matchesAutomaticUniverse reports whether a generated
// plan belongs to the requested universe collection.
func matchesAutomaticUniverse(
	plan AutomaticReadingOrder,
	universeID string,
) bool {
	universeID = strings.TrimSpace(universeID)

	if universeID == "" {
		return true
	}

	if universeID == UnclassifiedUniverseID {
		return len(plan.UniverseIDs) == 0
	}

	for _, id := range plan.UniverseIDs {
		if id == universeID {
			return true
		}
	}

	return false
}

// DiscoverAutomaticSeriesOrders generates issue-number
// reading plans using a single current membership query.
//
// No source archives are opened and no persistent timelines
// are modified.
func DiscoverAutomaticSeriesOrdersForUser(userID string,
	db *sql.DB,
	universeID string,
) ([]AutomaticReadingOrder, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	memberships := make(map[string][]string)

	rows, err := tx.Query(
		effectiveUniverseMembership,
		UniverseRuleVersion,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var universe, book, source, evidence string

		if err := rows.Scan(
			&universe, &book, &source, &evidence,
		); err != nil {
			return nil, err
		}

		memberships[book] = append(
			memberships[book], universe,
		)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	query := `
SELECT
    s.id,
    s.name,
    s.publisher,
    b.id,
    ` + bookDisplayTitle("b") + `,
    COALESCE(o.number, m.number),
    COALESCE(o.number_kind, c.number_kind),
    COALESCE(o.year, m.year),
    COALESCE(rp.completed, 0)
` + strings.Replace(
		currentSeriesMembership,
		"WHERE b.available = 1",
		`LEFT JOIN `+progressSource(userID)+` rp
            ON rp.book_id = b.id
WHERE b.available = 1 AND EXISTS (
    SELECT 1 FROM libraries l
    WHERE l.id = b.library_id
      AND l.type IN ('comics', 'mixed')
) AND b.id NOT IN `+hiddenVersions(progressSource(userID)),
		1,
	) + `
ORDER BY s.id, b.id
`

	rows, err = tx.Query(query)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	groups := make(map[string]*automaticSeriesGroup)

	for rows.Next() {
		var id, name, publisher string
		var book SeriesBook

		if err := rows.Scan(
			&id,
			&name,
			&publisher,
			&book.ID,
			&book.Title,
			&book.Number,
			&book.NumberKind,
			&book.Year,
			&book.Completed,
		); err != nil {
			return nil, err
		}

		group := groups[id]

		if group == nil {
			group = &automaticSeriesGroup{
				ID:        id,
				Name:      name,
				Publisher: publisher,
			}

			groups[id] = group
		}

		group.Books = append(group.Books, book)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	result := make([]AutomaticReadingOrder, 0)

	for _, group := range groups {
		plan := buildAutomaticSeriesOrder(
			*group, memberships,
		)

		if matchesAutomaticUniverse(
			plan, universeID,
		) {
			result = append(result, plan)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]

		left := strings.ToLower(a.Name)
		right := strings.ToLower(b.Name)

		if left != right {
			return left < right
		}

		return a.ID < b.ID
	})

	return result, nil
}
func DiscoverAutomaticSeriesOrders(db *sql.DB, universeID string) ([]AutomaticReadingOrder, error) {
	return DiscoverAutomaticSeriesOrdersForUser("", db, universeID)
}
