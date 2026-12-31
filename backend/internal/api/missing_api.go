package api

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"slices"

	"hermes/internal/database"
	"hermes/internal/offline"
)

// seriesGap holds the issues of a catalog series that are not in the library.
type seriesGap struct {
	Series  offline.CatalogSeries  `json:"series"`
	Total   int                    `json:"total"`
	Missing []offline.CatalogIssue `json:"missing"`
}

type arcGapIssue struct {
	Series         string `json:"series"`
	StartYear      int    `json:"startYear"`
	Number         string `json:"number"`
	Date           string `json:"date"`
	CatalogIssueID int64  `json:"catalogIssueId"`
}

type arcGap struct {
	Name    string        `json:"name"`
	Total   int           `json:"total"`
	Missing []arcGapIssue `json:"missing"`
}

type missingOverview struct {
	Series []seriesGap `json:"series"`
	Arcs   []arcGap    `json:"arcs"`
	// Editions are German comics that hold missing original issues.
	Editions []offline.GermanEdition `json:"editions"`
	Complete int                     `json:"complete"`
	// Unmatched counts series that the catalog does not know.
	Unmatched int `json:"unmatched"`
}

// findSeriesGap judges by catalog identity and number, and also returns
// the catalog issues of the comics. sql.ErrNoRows means that the series
// is not identified.
func (a *API) findSeriesGap(ctx context.Context, seriesID string) (seriesGap, map[int64]bool, error) {
	var gap seriesGap

	issue, numbers, identified, err := database.SeriesCatalogIssues(ctx, a.db, seriesID)
	if err != nil {
		return gap, nil, err
	}

	series, issues, err := a.offlineProvider.SeriesIssues(ctx, issue)
	if err != nil {
		return gap, nil, err
	}

	// Issues inside collections are in the library, too.
	collected, err := database.CollectedNumbers(ctx, a.db, series.Name, series.StartYear)
	if err != nil {
		return gap, nil, err
	}

	gap = seriesGap{Series: series, Total: len(issues), Missing: make([]offline.CatalogIssue, 0)}

	for _, item := range issues {
		number := database.NormalizeIssueNumber(item.Number)

		if !identified[item.ID] && !numbers[number] && !collected[number] {
			gap.Missing = append(gap.Missing, item)
		}
	}

	return gap, identified, nil
}

// missingIssues lists the catalog issues of a series that are not in
// the library.
func (a *API) missingIssues(w http.ResponseWriter, r *http.Request) {
	if a.offlineProvider == nil {
		writeError(w, 409, "The comic catalog is not installed")
		return
	}

	gap, _, err := a.findSeriesGap(r.Context(), r.PathValue("id"))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Series not identified")
		return
	}

	if err != nil {
		log.Printf("Missing issues: %v", err)
		writeError(w, 500, "Unable to list missing issues")
		return
	}

	writeJSON(w, 200, gap)
}

// missingList lists the gaps of all series and of all begun story arcs.
func (a *API) missingList(w http.ResponseWriter, r *http.Request) {
	if a.offlineProvider == nil {
		writeError(w, 409, "The comic catalog is not installed")
		return
	}

	overview, err := a.findAllGaps(r.Context())
	if err != nil {
		log.Printf("Missing issues: %v", err)
		writeError(w, 500, "Unable to list missing issues")
		return
	}

	writeJSON(w, 200, overview)
}

func (a *API) findAllGaps(ctx context.Context) (missingOverview, error) {
	overview := missingOverview{Series: make([]seriesGap, 0), Arcs: make([]arcGap, 0)}

	ids, err := database.SeriesWithBooks(ctx, a.db)
	if err != nil {
		return overview, err
	}

	owned := make(map[int64]bool)

	for _, id := range ids {
		gap, identified, err := a.findSeriesGap(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			overview.Unmatched++
			continue
		}

		if err != nil {
			return overview, err
		}

		for issue := range identified {
			owned[issue] = true
		}

		// Two libraries can each hold a part of the same series.
		if at := slices.IndexFunc(overview.Series, func(other seriesGap) bool {
			return other.Series.ID == gap.Series.ID
		}); at >= 0 {
			other := &overview.Series[at]
			other.Missing = slices.DeleteFunc(other.Missing, func(issue offline.CatalogIssue) bool {
				return !slices.Contains(gap.Missing, issue)
			})

			continue
		}

		overview.Series = append(overview.Series, gap)
	}

	identified := len(overview.Series)
	overview.Series = slices.DeleteFunc(overview.Series, func(gap seriesGap) bool { return len(gap.Missing) == 0 })
	overview.Complete = identified - len(overview.Series)

	var wanted []int64

	for _, gap := range overview.Series {
		for _, issue := range gap.Missing {
			wanted = append(wanted, issue.ID)
		}
	}

	arcs, err := database.ListArcGaps(a.db)
	if err != nil {
		return overview, err
	}

	for _, arc := range arcs {
		gap := arcGap{Name: arc.Name, Total: arc.Total}

		for _, issue := range arc.Missing {
			id, err := a.offlineProvider.IssueByTitle(ctx, issue.Series, issue.StartYear, issue.Number)
			if err != nil {
				return overview, err
			}

			if id != 0 {
				wanted = append(wanted, id)
			}

			gap.Missing = append(gap.Missing, arcGapIssue{
				Series: issue.Series, StartYear: issue.StartYear, Number: issue.Number, CatalogIssueID: id,
			})
		}

		overview.Arcs = append(overview.Arcs, gap)
	}

	dates, err := a.offlineProvider.IssueDates(ctx, wanted)
	if err != nil {
		return overview, err
	}

	for _, arc := range overview.Arcs {
		for i := range arc.Missing {
			arc.Missing[i].Date = dates[arc.Missing[i].CatalogIssueID]
		}
	}

	overview.Editions, err = a.offlineProvider.GermanEditions(ctx, wanted)
	if err != nil {
		return overview, err
	}

	overview.Editions = slices.DeleteFunc(overview.Editions, func(edition offline.GermanEdition) bool {
		return owned[edition.ID]
	})

	return overview, nil
}
