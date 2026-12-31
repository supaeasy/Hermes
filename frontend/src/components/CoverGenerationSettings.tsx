import { useEffect, useState } from "react";
import {
  getCoverGenerationStats,
  pauseCoverGeneration,
  resumeCoverGeneration,
  retryCoverGeneration,
} from "../lib/api";
import type { CoverGenerationStats } from "../lib/api";

/** Explains the usual reason in plain words and keeps any other as it is. */
export function failureText(error: string): string {
  return error === "unrecognized archive signature"
    ? "The file is damaged or is not a CBZ, CBR or PDF."
    : error;
}

/**
 * Displays live cover queue progress and manual generation
 * controls using the application's selected theme.
 *
 * Statistics polling stops when the settings section closes.
 */
export default function CoverGenerationSettings() {
  const [stats, setStats] =
    useState<CoverGenerationStats | null>(null);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  // Refresh statistics without overlapping requests.
  useEffect(() => {
    if (busy) return;

    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;

    /**
     * Retrieves the latest queue state and schedules
     * another refresh after the current request finishes.
     */
    async function refresh() {
      try {
        const result = await getCoverGenerationStats(
          controller.signal
        );

        if (!controller.signal.aborted) {
          setStats(result);
          setError("");
        }
      } catch (e) {
        if (!controller.signal.aborted) {
          setError(String(e));
        }
      } finally {
        if (!controller.signal.aborted) {
          timer = setTimeout(refresh, 2000);
        }
      }
    }

    void refresh();

    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [busy]);

  /**
   * Pauses or resumes generation using the current server state.
   */
  async function toggleGeneration() {
    if (!stats || busy) return;

    setBusy(true);
    setError("");
    setMessage("");

    try {
      const result = stats.paused
        ? await resumeCoverGeneration()
        : await pauseCoverGeneration();

      setStats(result);
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  /**
   * Requests another attempt for failed cover generation jobs.
   */
  async function retryFailed() {
    if (!stats || busy || stats.failed === 0) return;

    setBusy(true);
    setError("");
    setMessage("");

    try {
      const result = await retryCoverGeneration();

      setMessage(
        `${result.retried.toLocaleString()} jobs requeued.`
      );

      setStats(await getCoverGenerationStats());
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  const percent = stats && stats.total > 0
    ? Math.min(
        100,
        Math.round(stats.completed / stats.total * 100)
      )
    : 0;

  const status = !stats
    ? "Loading"
    : stats.paused
      ? "Paused"
      : stats.readerBusy && stats.pending > 0
        ? "Reader priority"
        : stats.running > 0
          ? "Generating"
          : stats.pending > 0
            ? "Queued"
            : stats.failed > 0
              ? "Completed with failures"
              : "Idle";

  return (
    <section className="settings-section cover-generation-settings">
      <div className="settings-section-heading">
        <div>
          <h2>Cover generation</h2>
          <p>Manage background artwork generation.</p>
        </div>

        <span className="generation-state">
          {status}
        </span>
      </div>

      {error && (
        <div className="generation-error" role="alert">
          {error}
        </div>
      )}

      {!stats ? (
        <div className="settings-message" role="status">
          Loading generation statistics...
        </div>
      ) : (
        <>
          <div className="generation-panel">
            <div className="generation-progress-heading">
              <strong>
                {stats.completed.toLocaleString()} /{" "}
                {stats.total.toLocaleString()}
              </strong>
              <span>{percent}%</span>
            </div>

            <progress
              className="generation-progress"
              value={stats.completed}
              max={Math.max(1, stats.total)}
              aria-label="Completed cover generation jobs"
            />

            <p className="generation-description">
              Completed generation jobs
            </p>

            <div className="generation-stat-grid">
              {[
                ["Completed", stats.completed],
                ["Pending", stats.pending],
                ["Running", stats.running],
                ["Failed", stats.failed],
              ].map(([label, value]) => (
                <div
                  className="generation-stat"
                  key={label}
                  data-kind={String(label).toLowerCase()}
                >
                  <span>{label}</span>
                  <strong>{value.toLocaleString()}</strong>
                </div>
              ))}
            </div>

            <div className="generation-actions">
              <button
                type="button"
                className="library-dialog-primary"
                disabled={busy || Boolean(error)}
                onClick={toggleGeneration}
              >
                {stats.paused
                  ? "Resume generation"
                  : "Pause generation"}
              </button>

              <button
                type="button"
                disabled={
                  busy || Boolean(error) || stats.failed === 0
                }
                onClick={retryFailed}
              >
                Retry failed covers
              </button>
            </div>

            {message && (
              <p className="generation-message" role="status">
                {message}
              </p>
            )}
          </div>

          {stats.failures.length > 0 && (
            <div className="generation-panel">
              <h3>Comics without a cover</h3>
              {stats.failed > stats.failures.length && (
                <p>Only the latest 100 are listed.</p>
              )}
              <ul className="recognition-results">
                {stats.failures.map(failure => (
                  <li key={failure.bookId}>
                    <strong translate="no">{failure.file}</strong>
                    <span>{failureText(failure.error)}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}

          <div className="generation-panel">
            <h3>Reader priority</h3>
            <p>
              {stats.readerBusy
                ? "Reading activity detected. New background jobs are temporarily deferred."
                : "Background workers yield to interactive reading."}
            </p>

            <p>
              Active reader requests: {stats.activeReaders}
            </p>
          </div>

          <div className="generation-panel">
            <h3>Cover quality</h3>
            <div className="generation-quality">
              <span>600 px maximum width</span>
              <span>Lanczos resizing</span>
              <span>JPEG quality 95</span>
            </div>
            <p>
              Existing cached artwork is preserved.
              Statistics only include tracked generation jobs.
            </p>
          </div>
        </>
      )}
    </section>
  );
}
