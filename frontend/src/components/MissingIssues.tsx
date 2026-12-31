import { useEffect, useState } from "react";
import { getMissingIssues, type MissingIssues as Missing } from "../lib/catalogCovers";
import { issueDate } from "../lib/missing";
import CatalogCover, { CatalogCoverToggle } from "./CatalogCover";
import "../chronology-grid.css";

/** Issues of the series that the library does not contain. */
export default function MissingIssues({ seriesId, refreshKey }: { seriesId: string; refreshKey: number }) {
  const [data, setData] = useState<Missing | null>(null);

  useEffect(() => {
    const controller = new AbortController();

    getMissingIssues(seriesId, controller.signal)
      .then(result => {
        if (!controller.signal.aborted) setData(result);
      })
      .catch(() => {
        if (!controller.signal.aborted) setData(null);
      });

    return () => controller.abort();
  }, [seriesId, refreshKey]);

  if (!data) return null;

  return (
    <section className="missing-issues">
      <div className="library-heading series-books-heading">
        <div>
          <h2>Missing issues</h2>
          <p>
            <span>{data.total - data.missing.length}</span>
            {" / "}
            <span>{data.total}</span>
            {" "}
            <span>issues in your library</span>
            {" · "}
            <span translate="no">{data.series.name}</span>
            {data.series.startYear !== null && <span translate="no"> ({data.series.startYear})</span>}
          </p>
        </div>
        {data.missing.length > 0 && <CatalogCoverToggle />}
      </div>

      {data.missing.length === 0 ? (
        <p>Every issue of this series is in your library.</p>
      ) : (
        <div className="chronology-grid">
          {data.missing.map(issue => (
            <div key={issue.catalogIssueId} className="chronology-grid-card chronology-grid-missing">
              <span className="chronology-grid-cover">
                <CatalogCover issueId={issue.catalogIssueId} missing>
                  <span className="chronology-grid-placeholder">
                    <strong translate="no">#{issue.number}</strong>
                  </span>
                </CatalogCover>
                <span className="chronology-grid-status chronology-grid-absent">Not owned</span>
              </span>
              <span className="chronology-grid-title" translate="no">
                #{issue.number}{issue.date ? ` · ${issueDate(issue.date)}` : ""}
                {issue.title && <><br />{issue.title}</>}
              </span>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
