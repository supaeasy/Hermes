import { useEffect, useRef, useState, type FormEvent } from "react";
import { useArtworkUrl } from "../hooks/useArtworkRevision";
import { useBackdropClose } from "../hooks/useBackdropClose";
import { catalogCoverURL } from "../lib/catalogCovers";
import {
  assignMatch,
  assignOwnSeries,
  getBook,
  getMatchCandidates,
  getMatchSimilarity,
  pageUrl,
  rejectSuggestion,
  type Book,
  type MatchCandidate,
  type MatchSimilarity,
  type OwnSeries,
} from "../lib/api";
import FileDetails from "./FileDetails";
import OwnSeriesForm, { seriesLabel } from "./OwnSeriesForm";

const SIMILARITY: Record<MatchSimilarity, string> = {
  same: "Same cover",
  similar: "Similar cover",
  different: "Different cover",
};

/** Names a catalog issue, such as "Lobo (1997) #4". */
export function candidateLabel(issue: MatchCandidate): string {
  const start = issue.startYear ? ` (${issue.startYear})` : "";
  const number = issue.number ? ` #${issue.number}` : "";
  return `${issue.series}${start}${number}`;
}

/** One catalog issue with its published cover, loaded when in view. */
export function CandidateRow({ bookId, issue, busy, onAssign, onReject }: {
  bookId: string;
  issue: MatchCandidate;
  busy: boolean;
  onAssign: () => void;
  onReject: () => void;
}) {
  const [failed, setFailed] = useState(false);
  const [similarity, setSimilarity] = useState<MatchSimilarity | null>(null);
  const year = Number(issue.date.slice(0, 4));

  return (
    <li className="version-row" data-suggested={issue.suggestedPage > 0 || undefined}>
      {failed ? (
        <div className="match-cover-missing">Cover unavailable</div>
      ) : (
        <img
          src={catalogCoverURL(issue.issueId)}
          alt=""
          loading="lazy"
          onError={() => setFailed(true)}
          onLoad={() => {
            getMatchSimilarity(bookId, issue.issueId)
              .then(found => setSimilarity(found.similarity))
              .catch(() => {
                // The covers can still be compared by eye.
              });
          }}
        />
      )}

      <div className="match-details">
        {issue.suggestedPage > 0 && <span className="match-suggested">Suggested by the intensive check</span>}
        <strong translate="no">{candidateLabel(issue)}</strong>
        {issue.title && <span translate="no">{issue.title}</span>}
        <span>
          <span translate="no">{[issue.publisher, year || ""].filter(Boolean).join(", ")}</span>
          {issue.language && <> &middot; <span>{issue.language === "de" ? "German" : "English"}</span></>}
        </span>
        {issue.suggestedPage > 0 ? (
          <>
            <span>Fits page {issue.suggestedPage} of your comic</span>
            {issue.suggestedPage > 1 && (
              <img className="match-page" src={pageUrl(bookId, issue.suggestedPage)} alt="" />
            )}
          </>
        ) : similarity && (
          <span className="match-similarity" data-kind={similarity}>{SIMILARITY[similarity]}</span>
        )}

        <div className="version-actions">
          <button type="button" className="browse-library" disabled={busy} onClick={onAssign}>
            {issue.suggestedPage > 0 ? "Yes, this is it" : "Assign this issue"}
          </button>
          {issue.suggestedPage > 0 && (
            <button type="button" disabled={busy} onClick={onReject}>No, does not fit</button>
          )}
        </div>
      </div>
    </li>
  );
}

/** Lists catalog issues close to a comic, to identify it by hand. */
export default function MatchDialog({ bookId, file, onClose, onSaved }: {
  bookId: string;
  file: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [book, setBook] = useState<Book | null>(null);
  const [text, setText] = useState(
    () => file.slice(file.lastIndexOf("/") + 1).replace(/\.[^.]+$/, ""),
  );
  // Without a search Hermes reads the file name.
  const [search, setSearch] = useState("");
  const [candidates, setCandidates] = useState<MatchCandidate[] | null>(null);
  const [own, setOwn] = useState(false);
  const [assigned, setAssigned] = useState("");
  const [rejected, setRejected] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const dialog = dialogRef.current;
    dialog?.showModal();

    return () => dialog?.close();
  }, []);

  useEffect(() => {
    const controller = new AbortController();

    getBook(bookId, controller.signal).then(setBook).catch(() => {
      // The candidates are still useful without the own cover.
    });

    return () => controller.abort();
  }, [bookId]);

  useEffect(() => {
    const controller = new AbortController();

    setCandidates(null);
    setError("");

    getMatchCandidates(bookId, search, controller.signal)
      .then(setCandidates)
      .catch(failure => {
        if (!controller.signal.aborted) setError(messageOf(failure));
      });

    return () => controller.abort();
  }, [bookId, search]);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (text.trim()) setSearch(text.trim());
  }

  async function assign(request: () => Promise<unknown>, label: string) {
    setBusy(true);
    setError("");

    try {
      await request();
      setAssigned(label);
    } catch (failure) {
      setError(messageOf(failure));
    } finally {
      setBusy(false);
    }
  }

  async function reject(issueId: number) {
    setBusy(true);
    setError("");

    try {
      await rejectSuggestion(bookId);
      setRejected(true);
      setCandidates(list => list && list.filter(issue => issue.issueId !== issueId));
    } catch (failure) {
      setError(messageOf(failure));
    } finally {
      setBusy(false);
    }
  }

  function assignOwn(entry: OwnSeries) {
    const number = entry.number.trim();
    const label = seriesLabel({ name: entry.series.trim(), startYear: entry.startYear });
    void assign(() => assignOwnSeries(bookId, entry), number ? `${label} #${number.replace(/^#/, "")}` : label);
  }

  function close() {
    if (busy) return;
    if (assigned || rejected) onSaved();
    onClose();
  }

  return (
    <dialog
      ref={dialogRef}
      className="metadata-dialog match-dialog"
      aria-labelledby="match-heading"
      {...useBackdropClose(close)}
      onCancel={event => {
        event.preventDefault();
        close();
      }}
    >
      <div className="metadata-header">
        <div>
          <h2 id="match-heading">{own ? "Own series" : "Assign an issue"}</h2>
          {!own && <p>Choose the issue this comic is. Hermes takes its title and details from the catalog.</p>}
        </div>

        <button type="button" disabled={busy} onClick={close} aria-label="Close">
          &#215;
        </button>
      </div>

      {book && <OwnComic book={book} />}

      {error && <p className="metadata-error" role="alert">{error}</p>}

      {assigned ? (
        <div className="match-done" role="status">
          <p>
            <span>Assigned:</span> <strong translate="no">{assigned}</strong>
          </p>
          <p>The title and details appear in a moment.</p>
          <button type="button" className="browse-library" onClick={close}>Close</button>
        </div>
      ) : own ? (
        <OwnSeriesForm bookId={bookId} busy={busy} onSubmit={assignOwn} onBack={() => setOwn(false)} />
      ) : (
        <>
          <div className="own-series-offer">
            <span>Not in the catalog, such as a fan edition?</span>
            <button type="button" disabled={busy} onClick={() => { setError(""); setOwn(true); }}>
              Use an own series
            </button>
          </div>

          <form className="match-search" onSubmit={submit}>
            <input
              type="search"
              className="search-input"
              value={text}
              maxLength={200}
              aria-label="Title and number"
              placeholder="Title and number, such as Batman 20"
              onChange={event => setText(event.target.value)}
            />
            <button type="submit" disabled={busy || !text.trim()}>Search</button>
          </form>

          {candidates === null ? !error && (
            <p className="version-loading" role="status">Searching the catalog...</p>
          ) : candidates.length === 0 ? (
            <p className="version-loading">Nothing similar found. Search with fewer words, or by title and number.</p>
          ) : (
            <ul className="version-list">
              {candidates.map(issue => (
                <CandidateRow
                  key={issue.issueId}
                  bookId={bookId}
                  issue={issue}
                  busy={busy}
                  onAssign={() => void assign(() => assignMatch(bookId, issue.issueId), candidateLabel(issue))}
                  onReject={() => void reject(issue.issueId)}
                />
              ))}
            </ul>
          )}
        </>
      )}
    </dialog>
  );
}

function OwnComic({ book }: { book: Book }) {
  const cover = useArtworkUrl(book.id, book.modified, book.size);

  return (
    <div className="version-row match-own">
      <img src={cover} alt="" />
      <FileDetails book={book} />
    </div>
  );
}

function messageOf(failure: unknown) {
  return failure instanceof Error ? failure.message : String(failure);
}
