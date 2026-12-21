import { useEffect, useRef, useState } from "react";
import { ReactiveCoverImage } from "./ReactiveCoverImage";
import { invalidateArtwork } from "../hooks/useArtworkRevision";
import { FULL_CROP } from "../lib/artworkCrop";

import {
  getBookArtwork,
  saveBookArtwork,
  resetBookArtwork,
  type ArtworkMode,
  type SeriesDetail,
  isReadable,
} from "../lib/api";

/** Properties for series-wide artwork editing. */
type Props = {
  series: SeriesDetail;
  onClose: () => void;
};

/** Available batch artwork operations. */
type BatchMode = Exclude<ArtworkMode, "custom"> | "reset";

/** Tracks the outcome of an individual artwork operation. */
type Result = {
  status: "saved" | "skipped" | "failed";
  message: string;
};

/** Applies artwork presets to selected books in a series. */
export default function BatchArtworkEditor({
  series,
  onClose,
}: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const stopRef = useRef(false);
  const runningRef = useRef(false);

  const [selected, setSelected] = useState(
    () => new Set(
      series.books
        .filter(book =>
          isReadable(book.format)
        )
        .map(book => book.id)
    )
  );

  const [mode, setMode] = useState<BatchMode>("smart");
  const [skipExisting, setSkipExisting] = useState(true);
  const [running, setRunning] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [total, setTotal] = useState(0);
  const [activeId, setActiveId] = useState("");
  const [results, setResults] = useState<Record<string, Result>>({});

  const eligible = series.books.filter(book =>
    isReadable(book.format)
  );

  const processed = Object.keys(results).length;

  const saved = Object.values(results)
    .filter(result => result.status === "saved").length;

  const skipped = Object.values(results)
    .filter(result => result.status === "skipped").length;

  const failed = Object.values(results)
    .filter(result => result.status === "failed").length;

  useEffect(() => {
    const dialog = dialogRef.current;
    dialog?.showModal();

    return () => {
      stopRef.current = true;
      dialog?.close();
    };
  }, []);

  /** Toggles selection for one book. */
  function toggleBook(id: string) {
    setSelected(current => {
      const next = new Set(current);

      if (next.has(id)) {
        next.delete(id);
      } else {
        next.add(id);
      }

      return next;
    });
  }

  /** Selects or deselects every supported book. */
  function toggleAll() {
    setSelected(
      selected.size === eligible.length
        ? new Set<string>()
        : new Set(eligible.map(book => book.id))
    );
  }

  /** Processes selected books sequentially to limit NAS load. */
  async function apply() {
    if (runningRef.current || selected.size === 0) return;

    const books = eligible.filter(book => selected.has(book.id));

    runningRef.current = true;
    stopRef.current = false;

    setRunning(true);
    setStopping(false);
    setTotal(books.length);
    setResults({});

    try {
      for (const book of books) {
        if (stopRef.current) break;

        setActiveId(book.id);

        let result: Result;

        try {
          const existing = await getBookArtwork(book.id);

          if (stopRef.current) break;

          if (mode === "reset") {
            if (!existing) {
              result = {
                status: "skipped",
                message: "Already original",
              };
            } else {
              await resetBookArtwork(book.id);
              invalidateArtwork(book.id);

              result = {
                status: "saved",
                message: "Original restored",
              };
            }
          } else if (existing && skipExisting) {
            result = {
              status: "skipped",
              message: "Custom artwork preserved",
            };
          } else if (existing?.source === "upload") {
            result = {
              status: "skipped",
              message: "Uploaded artwork preserved",
            };
          } else {
            await saveBookArtwork(book.id, {
              mode,
              sourcePage: existing?.sourcePage ?? 1,
              crop: { ...FULL_CROP },
            });

            invalidateArtwork(book.id);

            result = {
              status: "saved",
              message: "Artwork updated",
            };
          }
        } catch (err) {
          result = {
            status: "failed",
            message: String(err),
          };
        }

        setResults(current => ({
          ...current,
          [book.id]: result,
        }));
      }
    } finally {
      runningRef.current = false;
      setActiveId("");
      setRunning(false);
      setStopping(false);
    }
  }

  /** Stops processing after the current book finishes. */
  function stop() {
    stopRef.current = true;
    setStopping(true);
  }

  return (
    <dialog
      ref={dialogRef}
      className="metadata-dialog batch-artwork-dialog"
      aria-labelledby="batch-artwork-heading"
      onClick={event => {
        if (
          event.target === event.currentTarget &&
          !runningRef.current
        ) {
          onClose();
        }
      }}
      onCancel={event => {
        event.preventDefault();
        if (!runningRef.current) onClose();
      }}
    >
      <div className="metadata-header">
        <div>
          <h2 id="batch-artwork-heading">Batch artwork</h2>
          <p>{series.name} - {eligible.length} books</p>
        </div>

        <button
          type="button"
          disabled={running}
          onClick={onClose}
          aria-label="Close batch artwork editor"
        >
          &#215;
        </button>
      </div>

      <div className="batch-artwork-body">
        <div className="batch-artwork-settings">
          <label>
            Crop preset
            <select
              value={mode}
              disabled={running}
              onChange={event =>
                setMode(event.target.value as BatchMode)
              }
            >
              <option value="smart">Smart Crop</option>
              <option value="right">Right cover</option>
              <option value="left">Left cover</option>
              <option value="center">Center crop</option>
              <option value="original">Full source artwork</option>
              <option value="reset">Restore automatic covers</option>
            </select>
          </label>

          <label className="batch-artwork-check">
            <input
              type="checkbox"
              checked={skipExisting}
              disabled={running || mode === "reset"}
              onChange={event =>
                setSkipExisting(event.target.checked)
              }
            />
            Preserve existing custom artwork
          </label>
        </div>

        <p className="artwork-hint">
          {mode === "smart"
            ? "Smart Crop analyzes each source independently. Portrait artwork is preserved and wide artwork is cropped automatically."
            : mode === "reset"
              ? "Removes manual artwork overrides from the selected books."
              : "Applies the selected preset to each book individually."}
        </p>

        <div className="batch-artwork-selection">
          <label className="batch-artwork-check">
            <input
              type="checkbox"
              checked={
                eligible.length > 0 &&
                selected.size === eligible.length
              }
              disabled={running}
              onChange={toggleAll}
            />
            Select all
          </label>

          <span>{selected.size} selected</span>
        </div>

        <div className="batch-artwork-grid">
          {eligible.map(book => (
            <label
              key={book.id}
              className={
                `batch-artwork-book ${
                  selected.has(book.id) ? "selected" : ""
                }`
              }
            >
              <div className="batch-artwork-image">
                <ReactiveCoverImage
                  bookId={book.id}
                  modified={book.modified}
                  size={book.size}
                  alt={book.title}
                  loading="lazy"
                  decoding="async"
                />

                <input
                  type="checkbox"
                  checked={selected.has(book.id)}
                  disabled={running}
                  onChange={() => toggleBook(book.id)}
                  aria-label={`Select ${book.title}`}
                />
              </div>

              <strong title={book.title} translate="no">
                {book.title}
              </strong>

              {activeId === book.id ? (
                <small>Processing...</small>
              ) : results[book.id] ? (
                <small
                  className={
                    `batch-result-${results[book.id].status}`
                  }
                  title={results[book.id].message}
                >
                  {results[book.id].message}
                </small>
              ) : null}
            </label>
          ))}
        </div>

        {total > 0 && (
          <div className="batch-artwork-progress" role="status">
            <progress value={processed} max={total} />

            <span>
              {processed} of {total} processed
              {" | "}{saved} updated
              {" | "}{skipped} skipped
              {" | "}{failed} failed
            </span>
          </div>
        )}
      </div>

      <footer className="metadata-footer">
        <small>Original archives are never modified.</small>

        <div className="metadata-footer-actions">
          {running ? (
            <button
              type="button"
              disabled={stopping}
              onClick={stop}
            >
              {stopping ? "Stopping..." : "Stop after current"}
            </button>
          ) : (
            <button type="button" onClick={onClose}>
              Close
            </button>
          )}

          <button
            type="button"
            className="filter-active"
            disabled={running || selected.size === 0}
            onClick={apply}
          >
            {running
              ? "Processing..."
              : `Apply to ${selected.size} books`}
          </button>
        </div>
      </footer>
    </dialog>
  );
}
