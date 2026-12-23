import { useEffect, useRef, useState, type FormEvent } from "react";
import { useArtworkUrl } from "../hooks/useArtworkRevision";
import { useBackdropClose } from "../hooks/useBackdropClose";
import { currentLanguage } from "../i18n/language";
import { catalogCoverURL } from "../lib/catalogCovers";
import {
  getBook,
  getOriginalCandidates,
  pageUrl,
  saveChosenOriginals,
  saveNoOriginals,
  type Book,
  type BookOriginals,
  type OriginalCandidate,
} from "../lib/api";
import FileDetails from "./FileDetails";

/** Tells why Hermes lists an issue. */
export function basisLabel({ basis, neighbour }: OriginalCandidate): string {
  switch (basis) {
    case "follows": return `Follows your issue ${neighbour}`;
    case "precedes": return `Comes before your issue ${neighbour}`;
    case "estimate": return `Estimated from your issue ${neighbour}`;
    case "title": return "Same title and number";
    case "double": return "Same title, if every issue contains two originals";
    default: return "";
  }
}

/** Writes a catalog date such as "2013-10-00"; the month may be missing. */
export function issueDate(date: string): string {
  const [year, month] = date.split("-").map(Number);
  if (!year) return "";
  if (!month) return String(year);

  return new Intl.DateTimeFormat(currentLanguage(), { month: "long", year: "numeric", timeZone: "UTC" })
    .format(Date.UTC(year, month - 1));
}

/** Pages that usually name the originals: after the cover and at the end. */
export function imprintPages(count: number): number[] {
  return Array.from({ length: count }, (_, index) => index + 1)
    .filter(page => page > 1 && (page <= 9 || page > count - 4));
}

/** One original issue with its published cover, loaded when in view. */
export function OriginalRow({ issue, linked, chosen, busy, onToggle }: {
  issue: OriginalCandidate;
  linked: boolean;
  chosen: boolean;
  busy: boolean;
  onToggle: () => void;
}) {
  const [failed, setFailed] = useState(false);
  const basis = basisLabel(issue);

  return (
    <li className="version-row originals-row">
      {failed ? (
        <div className="match-cover-missing">Cover unavailable</div>
      ) : (
        <img src={catalogCoverURL(issue.issueId)} alt="" loading="lazy" onError={() => setFailed(true)} />
      )}

      <div className="match-details">
        <strong translate="no">{issue.name}</strong>
        {issue.date && <span translate="no">{issueDate(issue.date)}</span>}
        {basis && <span>{basis}</span>}
      </div>

      <button
        type="button"
        className={chosen ? "filter-active" : ""}
        aria-pressed={chosen}
        disabled={busy || linked}
        onClick={onToggle}
      >
        {linked ? "✓ Linked" : chosen ? "✓ Chosen" : "+ Choose"}
      </button>
    </li>
  );
}

/**
 * Links a translation or collection to the US issues it contains.
 * Issues in linkedText, one per line, stay and are not offered again.
 */
export default function OriginalsDialog({ book: listed, linkedText = "", onClose, onSaved }: {
  book: Book;
  linkedText?: string;
  onClose: () => void;
  onSaved: (originals: BookOriginals) => void;
}) {
  const linked = new Set(linkedText.split("\n").map(line => line.trim()).filter(Boolean));
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [book, setBook] = useState(listed);
  const [imprint, setImprint] = useState(false);
  const [text, setText] = useState("");
  // Without a search Hermes guesses.
  const [search, setSearch] = useState("");
  const [candidates, setCandidates] = useState<OriginalCandidate[] | null>(null);
  const [chosen, setChosen] = useState<OriginalCandidate[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const cover = useArtworkUrl(book.id, book.modified, book.size);

  useEffect(() => {
    const dialog = dialogRef.current;
    dialog?.showModal();

    return () => dialog?.close();
  }, []);

  useEffect(() => {
    const controller = new AbortController();

    // Lists do not know the number of pages of a comic never opened.
    getBook(listed.id, controller.signal).then(setBook).catch(() => {
      // The candidates are still useful without the imprint.
    });

    return () => controller.abort();
  }, [listed.id]);

  useEffect(() => {
    const controller = new AbortController();

    setCandidates(null);
    setError("");

    getOriginalCandidates(listed.id, search, controller.signal)
      .then(found => {
        setCandidates(found);
        setChosen(current => [
          ...current,
          // Next to linked issues a guess is too uncertain to be chosen already.
          ...found.filter(issue => issue.suggested && (search || linked.size === 0) && !linked.has(issue.name) &&
            !current.some(other => other.issueId === issue.issueId)),
        ]);
      })
      .catch(failure => {
        if (!controller.signal.aborted) setError(messageOf(failure));
      });

    return () => controller.abort();
  }, [listed.id, search]);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (text.trim()) setSearch(text.trim());
  }

  function toggle(issue: OriginalCandidate) {
    setChosen(current => current.some(other => other.issueId === issue.issueId)
      ? current.filter(other => other.issueId !== issue.issueId)
      : [...current, issue]);
  }

  async function save(request: () => Promise<BookOriginals>) {
    setBusy(true);
    setError("");

    try {
      onSaved(await request());
      onClose();
    } catch (failure) {
      setError(messageOf(failure));
      setBusy(false);
    }
  }

  function close() {
    if (!busy) onClose();
  }

  return (
    <dialog
      ref={dialogRef}
      className="metadata-dialog match-dialog"
      aria-labelledby="originals-heading"
      {...useBackdropClose(close)}
      onCancel={event => {
        event.preventDefault();
        // React passes this on to the metadata editor behind.
        event.stopPropagation();
        close();
      }}
    >
      <div className="metadata-header">
        <div>
          <h2 id="originals-heading">{linked.size > 0 ? "Add original issues" : "Assign original issues"}</h2>
          <p>
            {linked.size > 0
              ? "Choose further US issues in this comic. The linked ones stay."
              : "Choose the US issues in this comic. Reading orders then know that you own them."}
          </p>
          {listed.originals === "pending" && (
            <p>Hermes has not searched this comic yet and may still find them itself.</p>
          )}
        </div>

        <button type="button" disabled={busy} onClick={close} aria-label="Close">
          &#215;
        </button>
      </div>

      <div className="version-row match-own">
        <img src={cover} alt="" />
        <div>
          <strong translate="no">{book.title}</strong>
          <FileDetails book={book} />
          {book.pageCount > 1 && (
            <div className="version-actions">
              <button type="button" aria-expanded={imprint} onClick={() => setImprint(open => !open)}>
                {imprint ? "Hide the imprint" : "Look at the imprint"}
              </button>
            </div>
          )}
        </div>
      </div>

      {imprint && <Imprint book={book} />}

      <form className="match-search" onSubmit={submit}>
        <input
          type="search"
          className="search-input"
          value={text}
          maxLength={200}
          aria-label="US series and numbers"
          placeholder="US series and numbers, such as Nightwing (2011) 22-23"
          onChange={event => setText(event.target.value)}
        />
        <button type="submit" disabled={busy || !text.trim()}>Search</button>
        {search && (
          <button type="button" disabled={busy} onClick={() => { setText(""); setSearch(""); }}>
            Show suggestions
          </button>
        )}
      </form>

      {error && <p className="metadata-error" role="alert">{error}</p>}

      {candidates === null ? !error && (
        <p className="version-loading" role="status">Searching the catalog...</p>
      ) : candidates.length === 0 ? (
        <p className="version-loading">No likely issues found. Search by series and number.</p>
      ) : (
        <ul className="version-list">
          {candidates.map(issue => (
            <OriginalRow
              key={issue.issueId}
              issue={issue}
              linked={linked.has(issue.name)}
              chosen={chosen.some(other => other.issueId === issue.issueId)}
              busy={busy}
              onToggle={() => toggle(issue)}
            />
          ))}
        </ul>
      )}

      <footer className="originals-footer">
        {chosen.length > 0 && (
          <ul className="originals-chosen" aria-label="Chosen issues">
            {chosen.map(issue => (
              <li key={issue.issueId}>
                <button type="button" disabled={busy} title="Remove" onClick={() => toggle(issue)}>
                  <span translate="no">{issue.name}</span> &#215;
                </button>
              </li>
            ))}
          </ul>
        )}

        <div className="version-actions">
          <button
            type="button"
            className="library-dialog-primary"
            disabled={busy || chosen.length === 0}
            onClick={() => void save(() => saveChosenOriginals(book.id, linkedText, chosen.map(issue => issue.issueId)))}
          >
            {busy ? "Saving..." : "Save original issues"}
          </button>
          {linked.size === 0 && (
            <button
              type="button"
              disabled={busy || chosen.length > 0}
              onClick={() => void save(() => saveNoOriginals(book.id))}
            >
              Contains no US issues
            </button>
          )}
        </div>
      </footer>
    </dialog>
  );
}

/** Shows the pages that usually name the originals, one at a time. */
function Imprint({ book }: { book: Book }) {
  const pages = imprintPages(book.pageCount);
  const [index, setIndex] = useState(0);
  const page = pages[index];

  return (
    <div className="originals-imprint">
      <div className="version-actions">
        <button type="button" disabled={index === 0} onClick={() => setIndex(index - 1)}>Previous</button>
        <span>Page {page}</span>
        <button type="button" disabled={index === pages.length - 1} onClick={() => setIndex(index + 1)}>Next</button>
      </div>
      <a href={pageUrl(book.id, page)} target="_blank" rel="noreferrer" title="Open in full size">
        <img key={page} src={pageUrl(book.id, page)} alt="" />
      </a>
    </div>
  );
}

function messageOf(failure: unknown) {
  return failure instanceof Error ? failure.message : String(failure);
}
