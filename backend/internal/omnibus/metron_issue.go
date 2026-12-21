package omnibus

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// MetronIssue is what Metron knows about one original issue.
type MetronIssue struct {
	Summary    string
	StoryArcs  []string
	Characters []string
	Teams      []string
	Rating     string
	// Credits maps lower-case roles such as "editor" to creators.
	Credits map[string][]string
}

type metronNamed struct {
	Name string `json:"name"`
}

type metronListedIssue struct {
	ID     int64           `json:"id"`
	GCDID  json.RawMessage `json:"gcd_id"`
	Number string          `json:"number"`
	Series struct {
		Name      string `json:"name"`
		YearBegan int    `json:"year_began"`
	} `json:"series"`
}

// LookupIssue finds an issue by its Grand Comics Database number or,
// if Metron does not know that number, by series, start year and
// issue number. It returns nil without an unambiguous match and
// spends at most three requests.
func (p *MetronHashProvider) LookupIssue(
	ctx context.Context,
	gcdID int64,
	series string,
	startYear int,
	number string,
) (*MetronIssue, error) {
	if p == nil {
		return nil, ErrMetronDisabled
	}

	listed, err := p.listIssues(ctx, url.Values{"gcd_id": {strconv.FormatInt(gcdID, 10)}})
	if err != nil {
		return nil, err
	}

	if len(listed) != 1 && series != "" && startYear > 0 && number != "" {
		found, err := p.listIssues(ctx, url.Values{
			"series_name":       {series},
			"series_year_began": {strconv.Itoa(startYear)},
			"number":            {number},
		})

		if err != nil {
			return nil, err
		}

		listed = listed[:0]

		for _, issue := range found {
			if strings.EqualFold(metronSeriesName(issue.Series.Name), metronSeriesName(series)) &&
				issue.Series.YearBegan == startYear && issue.Number == number {
				listed = append(listed, issue)
			}
		}
	}

	if len(listed) != 1 || listed[0].ID < 1 {
		return nil, nil
	}

	body, err := p.getJSON(ctx, p.address("/api/issue/"+strconv.FormatInt(listed[0].ID, 10)+"/", nil))
	if err != nil {
		return nil, err
	}

	var detail struct {
		GCDID      json.RawMessage `json:"gcd_id"`
		Desc       string          `json:"desc"`
		Arcs       []metronNamed   `json:"arcs"`
		Characters []metronNamed   `json:"characters"`
		Teams      []metronNamed   `json:"teams"`
		Rating     metronNamed     `json:"rating"`
		Credits    []struct {
			Creator string        `json:"creator"`
			Role    []metronNamed `json:"role"`
		} `json:"credits"`
	}

	if err := json.Unmarshal(body, &detail); err != nil {
		return nil, fmt.Errorf("decode Metron issue: %w", err)
	}

	// Never mix up issues if Metron names a different one.
	if known := decodeMetronID(detail.GCDID); known != "" && known != "0" && known != strconv.FormatInt(gcdID, 10) {
		return nil, nil
	}

	result := &MetronIssue{
		Summary:    strings.TrimSpace(detail.Desc),
		StoryArcs:  metronNames(detail.Arcs),
		Characters: metronNames(detail.Characters),
		Teams:      metronNames(detail.Teams),
		Credits:    make(map[string][]string),
	}

	if !strings.EqualFold(detail.Rating.Name, "unknown") {
		result.Rating = strings.TrimSpace(detail.Rating.Name)
	}

	for _, credit := range detail.Credits {
		for _, role := range credit.Role {
			key := strings.ToLower(strings.TrimSpace(role.Name))
			result.Credits[key] = append(result.Credits[key], metronNames([]metronNamed{{credit.Creator}})...)
		}
	}

	return result, nil
}

func (p *MetronHashProvider) address(path string, query url.Values) string {
	endpoint := *p.baseURL
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + path
	endpoint.RawQuery = query.Encode()

	return endpoint.String()
}

func (p *MetronHashProvider) listIssues(ctx context.Context, query url.Values) ([]metronListedIssue, error) {
	body, err := p.getJSON(ctx, p.address("/api/issue/", query))
	if err != nil {
		return nil, err
	}

	var page struct {
		Results []metronListedIssue `json:"results"`
	}

	if err := json.Unmarshal(body, &page); err != nil {
		return nil, fmt.Errorf("decode Metron issues: %w", err)
	}

	return page.Results, nil
}

// metronSeriesName ignores a leading article, which the databases
// treat differently.
func metronSeriesName(name string) string {
	name = strings.TrimSpace(name)

	if len(name) > 4 && strings.EqualFold(name[:4], "the ") {
		name = name[4:]
	}

	return name
}

// metronNames lists names without the commas that separate them in
// the metadata of a comic.
func metronNames(items []metronNamed) []string {
	names := make([]string, 0, len(items))

	for _, item := range items {
		if name := strings.TrimSpace(strings.ReplaceAll(item.Name, ", ", " ")); name != "" {
			names = append(names, name)
		}
	}

	return names
}
