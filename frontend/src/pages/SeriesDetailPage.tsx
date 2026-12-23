import { useEffect, useState } from "react";
import BookCard from "../components/BookCard";
import BatchArtworkEditor from "../components/BatchArtworkEditor";
import MissingIssues from "../components/MissingIssues";
import { useCover } from "../hooks/useCover";
import {
  getSeriesDetail,
  type Book,
  type SeriesDetail,
} from "../lib/api";

/**
 * Series selection, reader navigation and refresh callbacks.
 */
type Props = {
  seriesId: string;
  refreshKey: number;
  onBack: () => void;
  backLabel: string;
  onOpen: (book: Book) => void;
  onProgressChange: () => void;
};

/**
 * Displays versioned series artwork using the shared
 * lazy-loading and cover-generation hook.
 */
function SeriesArtwork({ series }: { series: SeriesDetail }) {
  const cover = useCover(
    series.coverBookId,
    series.coverModified,
    series.coverSize,
    Boolean(series.coverBookId)
  );

  return (
    <div
      className="book-cover series-detail-cover"
      ref={cover.containerRef}
    >
      {cover.state === "image" && series.coverBookId ? (
        <img
          src={cover.url}
          alt={series.name}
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
          <small>
            {cover.state === "pending"
              ? "Generating cover..."
              : cover.state === "deferred"
                ? "Awaiting cover..."
                : "Cover unavailable"}
          </small>
        </div>
      )}
    </div>
  );
}

/**
 * Displays a series overview, reading continuation and
 * naturally ordered books without opening source archives.
 */
export default function SeriesDetailPage({
  seriesId,
  refreshKey,
  onBack,
  backLabel,
  onOpen,
  onProgressChange,
}: Props) {
  const [series, setSeries] =
    useState<SeriesDetail | null>(null);

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [retryKey, setRetryKey] = useState(0);
  const [batchArtworkOpen, setBatchArtworkOpen] = useState(false);

  // Preserve existing details during progress refreshes.
  // Cancel obsolete requests when navigating away.
  useEffect(() => {
    const controller = new AbortController();

    setLoading(true);
    setError("");

    getSeriesDetail(seriesId, controller.signal)
      .then(result => {
        if (!controller.signal.aborted) {
          setSeries(result);
        }
      })
      .catch(err => {
        if (controller.signal.aborted) return;

        // The last comic of the open series was deleted.
        if (series?.id === seriesId && String(err).endsWith("Request failed: 404")) {
          onBack();
        } else {
          setError(String(err));
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      });

    return () => controller.abort();
  }, [seriesId, refreshKey, retryKey]);

  const current =
    series?.id === seriesId ? series : null;

  const nextBook = current?.books.find(
    book => book.id === current.nextBookId
  );

  const percent = current && current.bookCount > 0
    ? Math.round(
        current.completedCount / current.bookCount * 100
      )
    : 0;

  const subtitle = current
    ? [
        current.startYear,
        current.runVolume !== null
          ? `Run ${current.runVolume}`
          : null,
        current.publisher || null,
      ].filter(value => value !== null).join(" | ")
    : "";

  return (
    <>
      <button
        type="button"
        className="series-back-link"
        onClick={onBack}
      >
        <svg
          width="18"
          height="18"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.8"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          <path d="M19 12H5M12 19L5 12L12 5" />
        </svg>
        <span>{backLabel}</span>
      </button>

      {error && (
        <div className="library-message" role="alert">
          <p>{error}</p>
          <button
            className="browse-library"
            onClick={() => setRetryKey(value => value + 1)}
          >
            Retry
          </button>
        </div>
      )}

      {!current ? (
        loading && (
          <div className="library-message">
            Loading series...
          </div>
        )
      ) : (
        <>
          <section className="series-detail-header">
            <SeriesArtwork series={current} />

            <div className="series-detail-info">
              <div className="series-title-row">
                <h1 translate="no">{current.name}</h1>

                <details className="series-action-menu">
                  <summary aria-label="Series actions">
                    <svg
                      width="20"
                      height="20"
                      viewBox="0 0 24 24"
                      fill="currentColor"
                      aria-hidden="true"
                    >
                      <circle cx="5" cy="12" r="1.8" />
                      <circle cx="12" cy="12" r="1.8" />
                      <circle cx="19" cy="12" r="1.8" />
                    </svg>
                  </summary>

                  <div className="series-action-dropdown">
                    <button
                      type="button"
                      onClick={event => {
                        event.currentTarget
                          .closest("details")
                          ?.removeAttribute("open");

                        setBatchArtworkOpen(true);
                      }}
                    >
                      Edit artwork in batch
                    </button>
                  </div>
                </details>
              </div>

              {subtitle && <p>{subtitle}</p>}

              <div className="series-detail-stats">
                <span>{current.bookCount} books</span>
                <span>{current.completedCount} completed</span>
                <span>{current.readingCount} in progress</span>
              </div>

              <div
                className="series-detail-progress"
                role="progressbar"
                aria-label="Series completion"
                aria-valuenow={percent}
                aria-valuemin={0}
                aria-valuemax={100}
              >
                <div style={{ width: `${percent}%` }} />
              </div>

              <p>{percent}% completed</p>

              {nextBook ? (
                <button
                  type="button"
                  className="browse-library"
                  onClick={() => onOpen(nextBook)}
                >
                  {nextBook.currentPage > 0 ||
                  current.completedCount > 0
                    ? "Continue reading"
                    : "Start reading"}
                </button>
              ) : (
                <strong>Series completed &#10003;</strong>
              )}

              {nextBook && (
                <small>
                  Next: {nextBook.title}
                </small>
              )}
            </div>
          </section>

          <div className="library-heading series-books-heading">
            <div>
              <h2>Books</h2>
              <p>Reading order</p>
            </div>


          </div>

          {batchArtworkOpen && (
            <BatchArtworkEditor
              key={current.id}
              series={current}
              onClose={() => setBatchArtworkOpen(false)}
            />
          )}

          <div className="book-grid">
            {current.books.map(book => (
              <BookCard
                key={book.id}
                book={book}
                onOpen={onOpen}
                onProgressChange={onProgressChange}
              />
            ))}
          </div>

          <MissingIssues seriesId={current.id} refreshKey={refreshKey} />
        </>
      )}
    </>
  );
}
