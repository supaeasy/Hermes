import { useCover } from "../hooks/useCover";
import type { SeriesSummary } from "../lib/api";

/**
 * Series metadata and navigation callback.
 */
type Props = {
  series: SeriesSummary;
  onOpen: (series: SeriesSummary) => void;
};

/**
 * Displays a series using existing cached cover artwork,
 * publication information and aggregate reading progress.
 */
export default function SeriesCard({
  series,
  onOpen,
}: Props) {
  const cover = useCover(
    series.coverBookId,
    series.coverModified,
    series.coverSize,
    Boolean(series.coverBookId)
  );

  const completed =
    series.bookCount > 0 &&
    series.completedCount === series.bookCount;

  const percent = series.bookCount > 0
    ? Math.round(
        series.completedCount / series.bookCount * 100
      )
    : 0;

  const subtitle = [
    series.startYear,
    series.runVolume !== null
      ? `Run ${series.runVolume}`
      : null,
    series.publisher || null,
  ].filter(value => value !== null).join(" | ");

  return (
    <div className="book-card-wrapper">
      <button
        type="button"
        className="book-card series-card"
        onClick={() => onOpen(series)}
        title={series.name}
      >
        <div
          className="book-cover"
          ref={cover.containerRef}
        >
          {cover.state === "image" && series.coverBookId ? (
            <img
              src={cover.url}
              alt={series.name}
              loading="lazy"
              decoding="async"
              onLoad={event => {
                const image = event.currentTarget;
                image.classList.toggle(
                  "wide-cover",
                  image.naturalWidth > image.naturalHeight
                );
              }}
              onError={cover.onImageError}
            />
          ) : (
            <div className="cover-placeholder">
              <span>&#128218;</span>
              <strong>Series</strong>
              <small className="cover-generation-status">
                {cover.state === "pending"
                  ? "Generating cover..."
                  : cover.state === "deferred"
                    ? "Awaiting cover..."
                    : "Cover unavailable"}
              </small>
            </div>
          )}

          <span className="format-label">
            {series.bookCount} {series.bookCount === 1
              ? "BOOK"
              : "BOOKS"}
          </span>

          {completed ? (
            <span
              className="book-completed"
              title="Series completed"
            >READ</span>
          ) : percent > 0 ? (
            <div className="book-reading-progress">
              <div style={{ width: `${percent}%` }} />
            </div>
          ) : null}

          <div className="cover-overlay">
            View series
          </div>
        </div>

        <div className="book-info">
          <h3 translate="no">{series.name}</h3>

          {subtitle && <span>{subtitle}</span>}

          <span className="series-progress-label">
            {completed
              ? "Completed"
              : `${series.completedCount} / ${series.bookCount} read`}
            {series.readingCount > 0 &&
              ` | ${series.readingCount} in progress`}
          </span>
        </div>
      </button>
    </div>
  );
}
