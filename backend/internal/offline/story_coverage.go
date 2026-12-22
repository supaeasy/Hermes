package offline

import "context"

// listMostlyReprinted returns the original issues whose stories an
// edition reprints for the most part. Translations drop or add single
// pages and leave out backup stories; a story split between two
// editions does not count.
func (p *Provider) listMostlyReprinted(ctx context.Context, editionID int64) (map[int64]bool, error) {
	// A story of unknown length may be the main one.
	rows, err := p.db.QueryContext(ctx, `
WITH reprinted AS (
    SELECT DISTINCT origin.issue_id, origin.id, origin.page_count
    FROM stories target
    JOIN reprints r ON r.target_id = target.id
    JOIN stories origin ON origin.id = r.origin_id
    JOIN issues oi ON oi.id = origin.issue_id
    JOIN series os ON os.id = oi.series_id
    JOIN issues ti ON ti.id = target.issue_id
    JOIN series ts ON ts.id = ti.series_id
    WHERE target.issue_id = ?
      AND origin.issue_id != target.issue_id
      AND origin.type_id = 19
      AND target.type_id = 19
      AND TRIM(COALESCE(r.notes, '')) = ''
      AND origin.page_count > 0
      AND target.page_count >= 0.9 * origin.page_count
      -- An earlier translation is not the original.
      AND (os.language_id = 25 OR os.language_id IS NOT ts.language_id)
)
SELECT issue_id
FROM reprinted
GROUP BY issue_id
HAVING 2 * SUM(page_count) > (
    SELECT SUM(COALESCE(st.page_count, 1000))
    FROM stories st
    WHERE st.issue_id = reprinted.issue_id AND st.type_id = 19
)`, editionID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make(map[int64]bool)

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}

		result[id] = true
	}

	return result, rows.Err()
}
