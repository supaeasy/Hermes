package database

import (
	"database/sql"
	"strings"
)

// attachChronologyIssueState joins only exact, unique catalog identities. Similar
// titles and incomplete matches never inherit another issue's completion.
func attachChronologyIssueState(tx *sql.Tx, user string, nodes []ChronologyNode) error {
	if user == "" || len(nodes) == 0 {
		return nil
	}
	args := []any{user}
	for _, n := range nodes {
		args = append(args, n.ID)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(nodes)), ",")
	rows, err := tx.Query(`SELECT p.id,min(i.id),count(i.id),COALESCE(max(up.completed),0)
 FROM chronology_placements p JOIN issue_identities i ON i.reference_json=json_object('series',p.series_name,'number',p.issue_number,'numberKind',p.number_kind,'publisher',p.publisher,'startYear',p.series_start_year,'runVolume',p.run_volume,'publicationYear',p.publication_year)
 LEFT JOIN user_issue_progress up ON up.issue_id=i.id AND up.user_id=? WHERE p.id IN (`+marks+`) GROUP BY p.id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var placement, id string
		var count int
		var completed bool
		if err = rows.Scan(&placement, &id, &count, &completed); err != nil {
			return err
		}
		if count != 1 {
			continue
		}
		for n := range nodes {
			if nodes[n].ID == placement {
				nodes[n].IssueID = id
				// A comic read outside of a reading order counts as well.
				nodes[n].Completed = nodes[n].Completed || completed
			}
		}
	}
	return rows.Err()
}
