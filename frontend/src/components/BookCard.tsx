import { getBookTimelines, showInTimeline, type BookTimeline } from "../lib/timelineFocus";
import MatchDialog from "./MatchDialog";
import MetadataEditor from "./MetadataEditor";
import OriginalsDialog from "./OriginalsDialog";
import StoryArcs from "./StoryArcs";
import { isAdministrator } from "../lib/authSession";
import { useArchivePreparation } from "../hooks/useArchivePreparation";
import { useEffect, useRef, useState } from "react";
import { useCover } from "../hooks/useCover";
import { useDropdownPosition } from "../hooks/useDropdownPosition";
import { translate } from "../i18n/language";
import {
  Book,
  deleteBook,
  formatSize,
  markAsRead,
  markAsUnread,
  setFavourite,
  isReadable,
} from "../lib/api";

/**
 * Book metadata and callbacks for opening a book or refreshing its reading status.
 */
type Props = {
  book: Book;
  onOpen: (book: Book) => void;
  onProgressChange: () => void;
};

/**
 * Renders a lazy-loaded cover, format, progress and action menu.
 * @param props - Book and parent callbacks.
 */
export default function BookCard({
  book,
  onOpen,
  onProgressChange,
}: Props) {

  const [menuOpen, setMenuOpen] = useState(false);
  const [metadataOpen, setMetadataOpen] = useState(false);
  const [matchOpen, setMatchOpen] = useState(false);
  const [originalsOpen, setOriginalsOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [timelines, setTimelines] = useState<BookTimeline[] | null>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const dropdown = useDropdownPosition(menuOpen);

  const readable = isReadable(book.format);
  const stacked = (book.versions ?? 1) > 1;

  const archivePreparation = useArchivePreparation(
    book.id,
    book.format,
    book.size
  );

  // Load cached artwork directly and monitor missing covers.
  const cover = useCover(
    book.id,
    book.modified,
    book.size,
    readable
  );

  const percent = book.completed
    ? 100
    : book.pageCount > 0
      ? Math.min(100, Math.round(
          (book.currentPage || 0) / book.pageCount * 100
        ))
      : 0;

  useEffect(() => {
    if (!menuOpen) return;

    /**
     * Closes the action menu when the pointer event occurs outside its container.
     * @param event - Document pointer event.
     */
    function closeOutside(event: PointerEvent) {
      if (!menuRef.current?.contains(event.target as Node)) {
        setMenuOpen(false);
      }
    }

    /**
     * Closes the action menu on Escape.
     * @param event - Keyboard event.
     */
    function onKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setMenuOpen(false);
      }
    }

    document.addEventListener("pointerdown", closeOutside);
    document.addEventListener("keydown", onKey);

    return () => {
      document.removeEventListener("pointerdown", closeOutside);
      document.removeEventListener("keydown", onKey);
    };
  }, [menuOpen]);

  /**
   * Changes the book through the API, prevents duplicate in-flight actions and refreshes the parent after success.
   * @param change - API call that changes the book.
   */
  async function run(change: () => Promise<unknown>) {
    if (busy) return;

    setBusy(true);
    setError("");

    try {
      await change();
      setMenuOpen(false);
      onProgressChange();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  /** Deletes the comic after a confirmation; a stack asks for the version. */
  function remove() {
    if (stacked) {
      setMenuOpen(false);
      onOpen(book);
    } else if (window.confirm(
      `${translate("Delete this file for good? This cannot be undone.")}\n\n${book.relativePath}`,
    )) {
      run(() => deleteBook(book.id, true));
    }
  }

  return (
    <div className={stacked ? "book-card-wrapper book-stack" : "book-card-wrapper"}>
      <button
        className="book-card"
        onPointerEnter={event => {
          if (event.pointerType === "mouse") {
            archivePreparation.schedule();
          }
        }}
        onPointerLeave={archivePreparation.cancel}
        onPointerCancel={archivePreparation.cancel}
        onClick={() => {
          archivePreparation.cancel();
          onOpen(book);
        }}
        title={book.title}
      >
        <div className="book-cover" ref={cover.containerRef}>
          {readable && cover.state === "image" ? (
            <img
              src={cover.url}
              alt={book.title}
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
              <span>&#128214;</span>
              <strong>{book.format.toUpperCase()}</strong>
              {readable && cover.state !== "image" && (
                <small className="cover-generation-status">
                  {cover.state === "pending"
                    ? "Generating cover..."
                    : cover.state === "deferred"
                      ? "Awaiting cover..."
                      : "Cover unavailable"}
                </small>
              )}
            </div>
          )}

          <span className="format-label">
            {book.format.toUpperCase()}
          </span>

          {book.completed ? (
            <span className="book-completed" title="Completed">READ</span>
          ) : book.currentPage > 0 ? (
            <div className="book-reading-progress">
              <div style={{ width: `${percent}%` }} />
            </div>
          ) : null}

          {stacked && (
            <span className="book-stack-count">{book.versions} versions</span>
          )}

          <div className="cover-overlay">
            {!readable
              ? "Coming soon"
              : stacked
                ? "Choose a version"
              : book.completed
                ? "Read again"
                : book.currentPage > 0
                  ? "Resume reading"
                  : "Read now"}
          </div>
        </div>

        <div className="book-info">
          <h3 translate="no">{book.title}</h3>
          <span>
            {formatSize(book.size)}
            {book.completed
              ? " | Completed"
              : book.currentPage > 0
                ? ` | ${percent}% read`
                : ""}
          </span>
        </div>
      </button>

      <StoryArcs arcs={book.storyArcs} onOpen={onOpen} />

      {book.originals && isAdministrator() && (
        <button
          type="button"
          className="originals-open"
          data-kind={book.originals}
          title="Assign original issues"
          onClick={() => setOriginalsOpen(true)}
        >
          {book.originals === "missing" ? "Originals missing" : "Search pending"}
        </button>
      )}

      {error && !menuOpen && <small role="alert">{error}</small>}

      <button
        type="button"
        className="book-favourite"
        aria-label={`Favourite: ${book.title}`}
        aria-pressed={Boolean(book.favourite)}
        title={book.favourite ? "Remove from favourites" : "Add to favourites"}
        disabled={busy}
        onClick={() => run(() => setFavourite(book.id, !book.favourite))}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true">
          <path d="M12 21C5 15 2 11.5 2 7.8A5.3 5.3 0 0 1 12 5a5.3 5.3 0 0 1 10 2.8C22 11.5 19 15 12 21Z" />
        </svg>
      </button>

      {readable && (
        <div className="book-actions" ref={menuRef}>
          <button
            type="button"
            className="book-menu-trigger"
            ref={dropdown.triggerRef}
            aria-label={`Actions for ${book.title}`}
            aria-expanded={menuOpen}
            title="Book actions"
            onClick={() => {
              setError("");
              setTimelines(null);
              setMenuOpen(value => !value);
            }}
          >
            &#8942;
          </button>

          {menuOpen && (
            <div
              className="book-menu"
              ref={dropdown.dropdownRef}
              style={dropdown.style}
            >
              <button
                disabled={busy}
                onClick={() => {
                  setMenuOpen(false);
                  onOpen(book);
                }}
              >
                {stacked
                  ? "Choose a version"
                  : book.completed
                  ? "Read again"
                  : book.currentPage > 0
                    ? "Resume reading"
                    : "Read now"}
              </button>

              <button
                disabled={busy || book.completed}
                onClick={() => run(() => markAsRead(book.id))}
              >
                &#10003; Mark as read
              </button>

              <button
                disabled={busy || (!book.currentPage && !book.completed)}
                onClick={() => run(() => markAsUnread(book.id))}
              >
                &#8634; Mark as unread
              </button>

              {timelines === null ? (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    setError("");
                    getBookTimelines(book.id)
                      .then(found => {
                        if (found.length === 1) {
                          setMenuOpen(false);
                          showInTimeline(found[0]);
                        } else {
                          setTimelines(found);
                        }
                      })
                      .catch(failure => setError(String(failure instanceof Error ? failure.message : failure)));
                  }}
                >
                  &#8605; Show in timeline
                </button>
              ) : timelines.length === 0 ? (
                <small>Not in any timeline</small>
              ) : (
                timelines.map(timeline => (
                  <button
                    key={timeline.continuityId}
                    type="button"
                    onClick={() => {
                      setMenuOpen(false);
                      showInTimeline(timeline);
                    }}
                  >
                    &#8605; <span translate="no">{timeline.continuityName}</span>
                  </button>
                ))
              )}

              <button
                type="button"
                hidden={!isAdministrator()}
                disabled={busy}
                onClick={() => {
                  setMenuOpen(false);
                  setMetadataOpen(true);
                }}
              >
                &#9998; Edit metadata
              </button>

              <button
                type="button"
                hidden={!isAdministrator()}
                disabled={busy}
                onClick={() => {
                  setMenuOpen(false);
                  setMatchOpen(true);
                }}
              >
                &#8981; Assign an issue
              </button>

              <button
                type="button"
                className="version-delete"
                hidden={!isAdministrator()}
                disabled={busy}
                onClick={remove}
              >
                &#10005; Delete comic
              </button>

              {busy && <small>Saving...</small>}
              {error && <small role="alert">{error}</small>}
            </div>
          )}
        </div>
      )}

      {originalsOpen && (
        <OriginalsDialog
          book={book}
          onClose={() => setOriginalsOpen(false)}
          onSaved={onProgressChange}
        />
      )}

      {matchOpen && (
        <MatchDialog
          bookId={book.id}
          file={book.relativePath}
          onClose={() => setMatchOpen(false)}
          onSaved={onProgressChange}
        />
      )}

      {metadataOpen && (
        <MetadataEditor
          book={book}
          onClose={() => setMetadataOpen(false)}
          onSaved={onProgressChange}
        />
      )}
    </div>
  );
}
