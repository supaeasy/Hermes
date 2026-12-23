import { ReactiveCoverImage } from "./ReactiveCoverImage";
import StoryArcs from "./StoryArcs";
import { useEffect, useState } from "react";
import {
  Book,
  ContinueReadingBook,
  getContinueReading,
  markAsRead,
  markAsUnread,
} from "../lib/api";

/**
 * Controls resume and progress callbacks, refresh triggers, result limit, empty state and expanded layout.
 */
type Props = {
  onOpen: (book: Book) => void;
  onProgressChange: () => void;
  refreshKey: number;
  limit?: number;
  showEmpty?: boolean;
  expanded?: boolean;
};

/**
 * Fetches incomplete reading history and renders resumable books with progress indicators and buttons to mark them read or unread. Cancels the request on effect cleanup.
 * @param props - Display options and parent callbacks.
 */
export default function ContinueReading({
  onOpen,
  onProgressChange,
  refreshKey,
  limit = 12,
  showEmpty = false,
  expanded = false,
}: Props) {
  const [books, setBooks] = useState<ContinueReadingBook[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();

    getContinueReading(limit, controller.signal)
      .then(setBooks)
      .catch(error => {
        if (!controller.signal.aborted) {
          console.error("Continue reading:", error);
        }
      });

    return () => controller.abort();
  }, [refreshKey, limit]);

  /**
   * Saves the status and refreshes the parent, which removes the book from this list.
   * @param change - API call that marks a book read or unread.
   * @param id - Book identifier.
   */
  async function changeStatus(change: typeof markAsRead, id: string) {
    setBusy(true);
    setError("");

    try {
      await change(id);
      onProgressChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  if (books.length === 0) {
    if (!showEmpty) return null;

    return (
      <section className="continue-reading">
        <div className="continue-heading">
          <h2>Continue reading</h2>
        </div>
        <div className="library-message">
          No comics in progress. Open a comic to start reading.
        </div>
      </section>
    );
  }

  return (
    <section className="continue-reading">
      <div className="continue-heading">
        <h2>Continue reading</h2>
        <span>{books.length} in progress</span>
      </div>

      {error && <div className="library-message" role="alert">{error}</div>}

      <div className={expanded ? "continue-grid continue-expanded" : "continue-grid"}>
        {books.map(book => {
          const percent = Math.min(
            100,
            Math.round(book.currentPage / book.pageCount * 100)
          );

          return (
            <div key={book.id} className="continue-item">
              <button
                className="continue-card"
                onClick={() => onOpen(book)}
              >
                <ReactiveCoverImage
                  bookId={book.id}
                  modified={book.modified}
                  size={book.size}
                  alt={book.title}
                  loading="lazy"
                  decoding="async"
                />

                <div className="continue-info">
                  <h3 translate="no">{book.title}</h3>

                  <div className="continue-progress">
                    <div style={{ width: `${percent}%` }} />
                  </div>

                  <div className="continue-details">
                    <span>
                      Page {book.currentPage} / {book.pageCount}
                    </span>
                    <strong>{percent}%</strong>
                  </div>

                  <span className="continue-resume">
                    Resume reading
                  </span>
                </div>
              </button>

              {book.storyArcs && (
                <div>
                  <StoryArcs arcs={book.storyArcs} onOpen={onOpen} />
                </div>
              )}

              <div className="continue-status">
                <button
                  type="button"
                  disabled={busy}
                  title="Mark as read"
                  onClick={() => changeStatus(markAsRead, book.id)}
                >
                  &#10003; Read
                </button>

                <button
                  type="button"
                  disabled={busy}
                  title="Mark as unread"
                  onClick={() => changeStatus(markAsUnread, book.id)}
                >
                  &#8634; Unread
                </button>
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}
