import { useEffect, useState } from "react";
import MatchDialog from "./MatchDialog";
import {
  checkIntensively,
  controlCoverRecognition,
  getCoverRecognition,
  getCoverRecognitionResults,
} from "../lib/api";
import type {
  CoverRecognitionResult,
  CoverRecognitionStatus,
} from "../lib/api";

const REASONS: Record<string, string> = {
  range: "Collection of several issues",
  title: "Title or number not found in the catalog",
  cover: "No published cover looks the same",
  intensive: "Not found by the intensive check either",
};

/** Describes the live worker state in a few words. */
export function recognitionLabel(status: CoverRecognitionStatus): string {
  switch (status.state) {
    case "off": return "Not enabled";
    case "paused": return "Paused";
    case "working": return "Identifying";
    case "reading": return "Linking originals";
    case "waiting": return "Waiting";
    default: return status.pending > 0 ? "Queued" : "Up to date";
  }
}

/** Formats a waiting period such as "2 min" or "45 s". */
export function waitLabel(seconds: number): string {
  return seconds >= 60 ? `${Math.ceil(seconds / 60)} min` : `${seconds} s`;
}

/** Joins the identified issue, leaving out unknown parts. */
export function issueLabel(result: CoverRecognitionResult): string {
  if (!result.series) return REASONS[result.reason] ?? "";
  const start = result.startYear ? ` (${result.startYear})` : "";
  const number = result.number ? ` #${result.number}` : "";
  return `${result.series}${start}${number}`;
}

/**
 * Shows cover recognition progress with pause, start and retry
 * controls, and lists its results for review.
 */
export default function CoverRecognitionSettings() {
  const [status, setStatus] = useState<CoverRecognitionStatus | null>(null);
  const [view, setView] = useState<"unmatched" | "matched">("unmatched");
  const [results, setResults] = useState<CoverRecognitionResult[] | null>(null);
  const [matching, setMatching] = useState<CoverRecognitionResult | null>(null);
  const [reload, setReload] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // Refresh the status without overlapping requests.
  useEffect(() => {
    if (busy) return;

    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;

    async function refresh() {
      try {
        const next = await getCoverRecognition(controller.signal);
        if (!controller.signal.aborted) {
          setStatus(next);
          setError("");
        }
      } catch (e) {
        if (!controller.signal.aborted) setError(String(e));
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(refresh, 2000);
      }
    }

    void refresh();

    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [busy]);

  // Reload the visible list only when its count changes.
  const count = status?.[view];
  const queued = status?.intensive.length;

  useEffect(() => {
    if (count === undefined) return;

    const controller = new AbortController();

    getCoverRecognitionResults(view, controller.signal)
      .then(next => {
        if (!controller.signal.aborted) setResults(next);
      })
      .catch(e => {
        if (!controller.signal.aborted) setError(String(e));
      });

    return () => controller.abort();
  }, [view, count, queued, reload]);

  async function control(request: () => Promise<CoverRecognitionStatus>) {
    setBusy(true);
    setError("");

    try {
      setStatus(await request());
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  const done = status ? status.matched + status.unmatched : 0;
  const percent = status && status.total > 0
    ? Math.floor(done / status.total * 100)
    : 0;

  return (
    <section className="settings-section">
      <div className="settings-section-heading">
        <div>
          <h2>Cover recognition</h2>
          <p>Identify comics by comparing their cover with the Grand Comics Database.</p>
        </div>

        {status && (
          <span className="generation-state" role="status">
            {recognitionLabel(status)}
          </span>
        )}
      </div>

      {error && (
        <div className="generation-error" role="alert">{error}</div>
      )}

      {!status ? (
        <div className="settings-message" role="status">
          Loading recognition status...
        </div>
      ) : status.state === "off" ? (
        <div className="settings-message">{status.message}</div>
      ) : (
        <>
          <div className="generation-panel">
            <div className="generation-progress-heading">
              <strong>
                {done.toLocaleString()} / {status.total.toLocaleString()}
              </strong>
              <span>{percent}%</span>
            </div>

            <progress
              className="generation-progress"
              value={done}
              max={Math.max(1, status.total)}
              aria-label="Checked comics"
            />

            <div className="generation-stat-grid">
              {([
                ["Identified", status.matched, "completed"],
                ["Not identified", status.unmatched, "failed"],
                ["Remaining", status.pending, "pending"],
                ["Originals linked", status.linked, "linked"],
              ] as const).map(([label, value, kind]) => (
                <div className="generation-stat" key={label} data-kind={kind}>
                  <span>{label}</span>
                  <strong>{value.toLocaleString()}</strong>
                </div>
              ))}
            </div>

            {status.current && <p>Checking {status.current}</p>}
            {status.state === "reading" && status.message && <p>{status.message}</p>}

            {status.linkPending > 0 && (
              <p>
                {status.linkPending.toLocaleString()} translated comics and
                collections still need to be linked to their original issues.
              </p>
            )}

            {status.intensive.length > 0 && (
              <p>Waiting for the intensive check: {status.intensive.length}</p>
            )}

            {status.state === "waiting" && (
              <p>
                {status.message}. Continues in {waitLabel(status.waitSeconds)}.
              </p>
            )}

            {!status.login && (
              <p>
                Without a comics.org login only 30 requests per hour are
                possible. Set HERMES_GCD_USERNAME and HERMES_GCD_PASSWORD.
              </p>
            )}

            <div className="generation-actions">
              <button
                type="button"
                className="library-dialog-primary"
                disabled={busy}
                onClick={() => void control(() => controlCoverRecognition(
                  status.state === "paused" ? "resume" : "pause"
                ))}
              >
                {status.state === "paused" ? "Start recognition" : "Pause recognition"}
              </button>

              {status.state === "waiting" && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void control(() => controlCoverRecognition("resume"))}
                >
                  Continue now
                </button>
              )}

              <button
                type="button"
                disabled={busy || status.unmatched === 0}
                onClick={() => void control(() => controlCoverRecognition("retry"))}
              >
                Check unidentified again
              </button>

              <button
                type="button"
                disabled={busy || status.unmatched === 0}
                onClick={() => void control(checkIntensively)}
              >
                Intensive check for all
              </button>
            </div>
          </div>

          <div className="generation-panel">
            <div className="generation-actions" aria-label="Recognition results">
              <button
                type="button"
                aria-pressed={view === "unmatched"}
                onClick={() => { setResults(null); setView("unmatched"); }}
              >
                Not identified ({status.unmatched})
              </button>
              <button
                type="button"
                aria-pressed={view === "matched"}
                onClick={() => { setResults(null); setView("matched"); }}
              >
                Identified ({status.matched})
              </button>
            </div>

            {results === null ? (
              <p role="status">Loading results...</p>
            ) : results.length === 0 ? (
              <p>No comics in this list.</p>
            ) : (
              <>
                <p>
                  {view === "matched"
                    ? "The least similar covers come first."
                    : "Choose the right issue from similar ones, or search the catalog."}
                </p>
                {view === "unmatched" && (
                  <p>
                    The intensive check compares the first 6 pages with more covers and
                    also accepts similar titles. It only runs when you start it, and you decide
                    on its suggestions.
                  </p>
                )}
                <ul className="recognition-results">
                  {results.map(result => (
                    <li key={result.bookId}>
                      <span>{result.file}</span>
                      <strong>
                        {view === "matched"
                          ? [issueLabel(result), result.publisher].filter(Boolean).join(", ")
                          : result.suggestedIssue > 0
                            ? "Suggestion found, please confirm"
                            : REASONS[result.reason] ?? "Not identified"}
                      </strong>
                      {result.suggestedIssue > 0 && (
                        <span translate="no">
                          {[issueLabel(result), result.publisher].filter(Boolean).join(", ")}
                        </span>
                      )}
                      {result.reason === "name" && (
                        <span>Identified by name, because this cover is not published</span>
                      )}
                      {result.reason === "manual" && <span>Assigned by hand</span>}
                      {result.reason === "own" && <span>Own series</span>}
                      {result.contents && <span>Contains {result.contents}</span>}
                      <div className="generation-actions">
                        <button type="button" onClick={() => setMatching(result)}>
                          {view === "matched"
                            ? "Change issue"
                            : result.suggestedIssue > 0 ? "View suggestion" : "Assign an issue"}
                        </button>
                        {view === "unmatched" && result.reason !== "range" && !result.suggestedIssue && (
                          <button
                            type="button"
                            disabled={busy || status.intensive.includes(result.bookId)}
                            onClick={() => void control(() => checkIntensively(result.bookId))}
                          >
                            {status.intensive.includes(result.bookId) ? "Queued" : "Intensive check"}
                          </button>
                        )}
                      </div>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </div>
        </>
      )}

      {matching && (
        <MatchDialog
          bookId={matching.bookId}
          file={matching.file}
          onClose={() => setMatching(null)}
          onSaved={() => setReload(value => value + 1)}
        />
      )}
    </section>
  );
}
