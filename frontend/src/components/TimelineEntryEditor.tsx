import { translate } from "../i18n/language";
import React, { useEffect, useRef, useState } from "react";
import { getBooks, type Book } from "../lib/api";
import {
  addTimelineEntry,
  updateTimelineEntry,
  removeTimelineEntry,
  type TimelineDetail,
  type TimelineEntry,
  type TimelineEntryInput,
} from "../lib/timelineApi";

/** Timeline entry management callbacks and current data. */
type Props = {
  detail: TimelineDetail;
  disabled: boolean;
  onOpen: (book: Book) => void;
  onChanged: () => void;
};

/** Number of entries and search results displayed per page. */
const ENTRY_PAGE_SIZE = 48;
const SEARCH_PAGE_SIZE = 20;

/** Creates a blank missing-issue draft. */
function emptyEntry(): TimelineEntryInput {
  return {
    bookId: null,
    title: "",
    seriesName: "",
    issueNumber: "",
    publisher: "",
    publicationYear: null,
    notes: "",
    optional: false,
  };
}

/** Copies editable fields without leaking server-only properties. */
function entryDraft(entry: TimelineEntry): TimelineEntryInput {
  return {
    bookId: entry.bookId,
    title: entry.title,
    seriesName: entry.seriesName,
    issueNumber: entry.issueNumber,
    publisher: entry.publisher,
    publicationYear: entry.publicationYear,
    notes: entry.notes,
    optional: entry.optional,
  };
}

/** Returns a human-readable error message. */
function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** Describes an entry's current library and reading status. */
function entryStatus(entry: TimelineEntry): string {
  if (entry.missing) return "Missing";
  if (entry.book?.completed) return "Completed";
  if (entry.book?.currentPage) return "In progress";
  return "Unread";
}

/** Searches available library books with bounded pagination. */
function BookPicker({
  onSelect,
  onClose,
}: {
  onSelect: (book: Book) => void;
  onClose: () => void;
}) {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const [books, setBooks] = useState<Book[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Debounce typing and cancel obsolete queries.
  useEffect(() => {
    const controller = new AbortController();

    setLoading(true);
    setError("");

    const timer = window.setTimeout(async () => {
      try {
        const result = await getBooks(
          search,
          "",
          SEARCH_PAGE_SIZE,
          page * SEARCH_PAGE_SIZE,
          controller.signal
        );

        if (controller.signal.aborted) return;

        setBooks(result.books);
        setTotal(result.total);
      } catch (error) {
        if (!controller.signal.aborted) {
          setError(errorMessage(error));
        }
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    }, 200);

    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [search, page]);

  return (
    <section className="universe-picker">
      <div className="universe-picker-heading">
        <h3>Select a comic</h3>
        <button type="button" onClick={onClose}>Close</button>
      </div>

      <input
        type="search"
        aria-label="Search available comics"
        placeholder="Search your entire collection..."
        value={search}
        autoFocus
        onChange={event => {
          setLoading(true);
          setSearch(event.target.value);
          setPage(0);
        }}
      />

      {error ? (
        <p role="alert" className="universe-error">{error}</p>
      ) : loading ? (
        <p role="status">Searching collection...</p>
      ) : books.length === 0 ? (
        <p>No matching books.</p>
      ) : (
        <div className="universe-picker-results">
          {books.map(book => (
            <button
              type="button"
              key={book.id}
              className="universe-picker-result"
              onClick={() => onSelect(book)}
            >
              <strong translate="no">{book.title}</strong>
              <span className="universe-muted">
                {book.relativePath}
              </span>
              <span className="universe-muted">
                {book.format.toUpperCase()}
                {book.completed ? " · Completed" : ""}
              </span>
            </button>
          ))}
        </div>
      )}

      <div className="pagination">
        <button
          type="button"
          disabled={loading || page === 0}
          onClick={() => {
            setLoading(true);
            setPage(value => value - 1);
          }}
        >
          Previous
        </button>

        <span>{total} results</span>

        <button
          type="button"
          disabled={
            loading ||
            (page + 1) * SEARCH_PAGE_SIZE >= total
          }
          onClick={() => {
            setLoading(true);
            setPage(value => value + 1);
          }}
        >
          Next
        </button>
      </div>
    </section>
  );
}

/** Adds, edits, relinks and removes persistent timeline entries. */
export default function TimelineEntryEditor({
  detail,
  disabled,
  onOpen,
  onChanged,
}: Props) {
  const [draft, setDraft] = useState<TimelineEntryInput | null>(null);
  const [editingId, setEditingId] = useState("");
  const [selectedBook, setSelectedBook] = useState<Book | null>(null);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [page, setPage] = useState(0);
  const lock = useRef(false);

  const blocked = busy || disabled;
  const pageCount = Math.max(
    1, Math.ceil(detail.entries.length / ENTRY_PAGE_SIZE)
  );

  const currentPage = Math.min(page, pageCount - 1);

  const visibleEntries = detail.entries.slice(
    currentPage * ENTRY_PAGE_SIZE,
    (currentPage + 1) * ENTRY_PAGE_SIZE
  );

  /** Starts a new owned-book or missing-issue entry. */
  function beginAdd(owned: boolean) {
    setEditingId("");
    setDraft(emptyEntry());
    setSelectedBook(null);
    setError("");
    setPickerOpen(owned);
  }

  /** Opens an existing entry without changing its identity. */
  function beginEdit(entry: TimelineEntry) {
    setEditingId(entry.id);
    setDraft(entryDraft(entry));
    setSelectedBook(entry.book);
    setPickerOpen(false);
    setError("");
  }

  /** Selects an explicit library book while preserving existing notes. */
  function selectBook(book: Book) {
    setSelectedBook(book);

    setDraft(previous => previous ? {
      ...previous,
      bookId: book.id,
      title: previous.title || book.title,
    } : previous);

    setPickerOpen(false);
  }

  /** Closes the editor without writing unsaved changes. */
  function cancel() {
    setDraft(null);
    setEditingId("");
    setSelectedBook(null);
    setPickerOpen(false);
    setError("");
  }

  /** Saves the complete editable entry payload. */
  async function save(event: React.FormEvent) {
    event.preventDefault();

    if (!draft || disabled || lock.current) return;

    lock.current = true;
    setBusy(true);
    setError("");

    try {
      if (editingId) {
        await updateTimelineEntry(detail.id, editingId, draft);
      } else {
        await addTimelineEntry(detail.id, draft);
        setPage(Math.floor(detail.entries.length / ENTRY_PAGE_SIZE));
      }

      cancel();
      onChanged();
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }

  /** Removes an entry without deleting its original comic. */
  async function remove(entry: TimelineEntry) {
    if (disabled || lock.current) return;

    if (!window.confirm(translate(
      `Remove "${entry.title}" from this timeline? Its timeline connections will also be removed. Your comic and reading progress will remain untouched.`
    ))) return;

    lock.current = true;
    setBusy(true);
    setError("");

    try {
      await removeTimelineEntry(detail.id, entry.id);
      onChanged();
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }

  return (
    <section className="universe-entry-section">
      <div className="universe-picker-heading">
        <h2 className="universe-section-title">Reading order</h2>

        <div className="universe-entry-actions">
          <button
            className="universe-primary"
            disabled={blocked || Boolean(draft)}
            onClick={() => beginAdd(true)}
          >
            + Add comic
          </button>

          <button
            disabled={blocked || Boolean(draft)}
            onClick={() => beginAdd(false)}
          >
            + Missing issue
          </button>
        </div>
      </div>

      {error && (
        <div className="universe-error" role="alert">{error}</div>
      )}

      {draft && (
        <form className="universe-editor" onSubmit={save}>
          <h3>{editingId ? "Edit issue" : "Add issue"}</h3>

          <fieldset disabled={blocked}>
            <div className="universe-linked-book">
              <strong>
                {selectedBook?.title ||
                  (draft.bookId ? "Unavailable linked book" : "No linked comic")}
              </strong>

              <div className="universe-entry-actions">
                <button
                  type="button"
                  onClick={() => setPickerOpen(value => !value)}
                >
                  {draft.bookId ? "Change comic" : "Link comic"}
                </button>

                {draft.bookId && (
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedBook(null);
                      setDraft({ ...draft, bookId: null });
                    }}
                  >
                    Unlink
                  </button>
                )}
              </div>
            </div>

            {pickerOpen && (
              <BookPicker
                onSelect={selectBook}
                onClose={() => setPickerOpen(false)}
              />
            )}

            <label>
              Issue title
              <input
                required
                maxLength={500}
                value={draft.title}
                onChange={event => setDraft({
                  ...draft, title: event.target.value,
                })}
              />
            </label>

            <div className="universe-editor-grid">
              <label>
                Series name
                <input
                  maxLength={500}
                  value={draft.seriesName}
                  onChange={event => setDraft({
                    ...draft, seriesName: event.target.value,
                  })}
                />
              </label>

              <label>
                Issue number
                <input
                  maxLength={100}
                  value={draft.issueNumber}
                  onChange={event => setDraft({
                    ...draft, issueNumber: event.target.value,
                  })}
                />
              </label>

              <label>
                Publisher
                <input
                  maxLength={200}
                  value={draft.publisher}
                  onChange={event => setDraft({
                    ...draft, publisher: event.target.value,
                  })}
                />
              </label>

              <label>
                Publication year
                <input
                  type="number"
                  min={1}
                  max={9999}
                  step={1}
                  value={draft.publicationYear ?? ""}
                  onChange={event => setDraft({
                    ...draft,
                    publicationYear: event.target.value
                      ? Number(event.target.value)
                      : null,
                  })}
                />
              </label>
            </div>

            <label>
              Reading notes
              <textarea
                rows={3}
                maxLength={10000}
                value={draft.notes}
                onChange={event => setDraft({
                  ...draft, notes: event.target.value,
                })}
              />
            </label>

            <label className="universe-checkbox">
              <input
                type="checkbox"
                checked={draft.optional}
                onChange={event => setDraft({
                  ...draft, optional: event.target.checked,
                })}
              />
              Optional issue or tie-in
            </label>

            <div className="universe-actions">
              <button type="button" onClick={cancel}>
                Cancel
              </button>

              <button
                type="submit"
                className="universe-primary"
                disabled={pickerOpen}
              >
                {busy ? "Saving..." : "Save issue"}
              </button>
            </div>
          </fieldset>
        </form>
      )}

      {detail.entries.length === 0 ? (
        <div className="universe-empty">
          <h3>Your universe starts here</h3>
          <p>Add owned comics or create missing issue placeholders.</p>
        </div>
      ) : (
        <div className="universe-order">
          {visibleEntries.map((entry, index) => (
            <div className="universe-order-row" key={entry.id}>
              <span className="universe-position">
                {currentPage * ENTRY_PAGE_SIZE + index + 1}
              </span>

              <div className="universe-order-title">
                <strong translate="no">{entry.title}</strong>
                <span className={
                  entry.missing ? "universe-missing" : "universe-muted"
                }>
                  {entryStatus(entry)}
                  {entry.optional ? " · Optional" : ""}
                </span>

                {entry.notes && (
                  <span className="universe-entry-notes">
                    {entry.notes}
                  </span>
                )}
              </div>

              <div className="universe-entry-actions">
                {entry.book && (
                  <button
                    disabled={blocked || Boolean(draft)}
                    onClick={() => {
                      if (entry.book) onOpen(entry.book);
                    }}
                  >
                    Read
                  </button>
                )}

                <button
                  disabled={blocked || Boolean(draft)}
                  onClick={() => beginEdit(entry)}
                >
                  {entry.missing ? "Edit / Link" : "Edit"}
                </button>

                <button
                  className="universe-danger"
                  disabled={blocked || Boolean(draft)}
                  onClick={() => void remove(entry)}
                >
                  Remove
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {pageCount > 1 && (
        <div className="pagination">
          <button
            disabled={blocked || currentPage === 0 || Boolean(draft)}
            onClick={() => setPage(currentPage - 1)}
          >
            Previous
          </button>

          <span>Page {currentPage + 1} of {pageCount}</span>

          <button
            disabled={
              blocked ||
              currentPage + 1 >= pageCount ||
              Boolean(draft)
            }
            onClick={() => setPage(currentPage + 1)}
          >
            Next
          </button>
        </div>
      )}
    </section>
  );
}