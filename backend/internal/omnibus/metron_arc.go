package omnibus

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// maxArcPages bounds the issue list of one story arc.
const maxArcPages = 20

// MetronArcIssue is one issue of a story arc, in reading order.
type MetronArcIssue struct {
	Series    string
	StartYear int
	Number    string
}

// LookupArc returns the issues of the story arc with exactly this name.
// It returns nothing when Metron knows no such arc or several of them.
func (p *MetronHashProvider) LookupArc(ctx context.Context, name string) ([]MetronArcIssue, error) {
	body, err := p.getJSON(ctx, p.address("/api/arc/", url.Values{"name": {name}}))
	if err != nil {
		return nil, err
	}

	var arcs struct {
		Results []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"results"`
	}

	if err := json.Unmarshal(body, &arcs); err != nil {
		return nil, fmt.Errorf("decode Metron arcs: %w", err)
	}

	var id int64
	for _, arc := range arcs.Results {
		if strings.EqualFold(strings.TrimSpace(arc.Name), strings.TrimSpace(name)) {
			if id != 0 {
				return nil, nil
			}
			id = arc.ID
		}
	}

	if id == 0 {
		return nil, nil
	}

	var issues []MetronArcIssue
	target := p.address("/api/arc/"+strconv.FormatInt(id, 10)+"/issue_list/", nil)

	for page := 0; target != "" && page < maxArcPages; page++ {
		body, err := p.getJSON(ctx, target)
		if err != nil {
			return nil, err
		}

		var list struct {
			Next    string `json:"next"`
			Results []struct {
				Series struct {
					Name      string `json:"name"`
					YearBegan int    `json:"year_began"`
				} `json:"series"`
				Number string `json:"number"`
			} `json:"results"`
		}

		if err := json.Unmarshal(body, &list); err != nil {
			return nil, fmt.Errorf("decode Metron arc issues: %w", err)
		}

		for _, item := range list.Results {
			issues = append(issues, MetronArcIssue{
				Series: item.Series.Name, StartYear: item.Series.YearBegan, Number: item.Number,
			})
		}

		target = ""

		// Only follow pages of the same server, never another address.
		if next, err := url.Parse(list.Next); err == nil && list.Next != "" &&
			next.Scheme == p.baseURL.Scheme && next.Host == p.baseURL.Host {
			target = next.String()
		}
	}

	return issues, nil
}
