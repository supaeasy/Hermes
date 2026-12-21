import { translate } from "../i18n/language";
import React, { useEffect, useRef, useState } from "react";
import type { Book } from "../lib/api";
import TimelineEntryEditor from "../components/TimelineEntryEditor";
import {
  createTimeline,
  deleteTimeline,
  getTimeline,
  getTimelines,
  updateTimeline,
  type TimelineDetail,
  type TimelineInput,
  type TimelineKind,
  type TimelineSummary,
} from "../lib/timelineApi";

/** Reader integration and external refresh trigger. */
type Props = {
  onOpen: (book: Book) => void;
  refreshKey: number;
};

/** Number of timeline summaries requested per page. */
const PAGE_SIZE = 48;

/** Human-readable reading timeline categories. */
const KIND_LABELS: Record<TimelineKind, string> = {
  custom: "Custom reading order",
  story_arc: "Story arc",
  crossover: "Crossover",
  chronological: "Chronological",
};

/** Creates an empty timeline editor draft. */
function emptyDraft(): TimelineInput {
  return {
    name: "",
    description: "",
    publisher: "",
    kind: "custom",
  };
}

/** Converts an unknown request failure into a display message. */
function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** Displays current progress without opening source archives. */
function TimelineProgress({
  completed,
  total,
}: {
  completed: number;
  total: number;
}) {
  const percent = total > 0
    ? Math.min(100, Math.round(completed / total * 100))
    : 0;

  return (
    <div className="universe-progress">
      <div className="universe-progress-label">
        <span>{completed} of {total} completed</span>
        <span>{percent}%</span>
      </div>
      <progress
        aria-label="Reading progress"
        value={completed}
        max={Math.max(total, 1)}
      />
    </div>
  );
}

/** Displays a persistent reading timeline in the universe browser. */
function TimelineCard({
  timeline,
  onSelect,
}: {
  timeline: TimelineSummary;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      className="universe-card"
      onClick={onSelect}
    >
      <span className="universe-card-decoration" aria-hidden="true">
        <svg viewBox="0 0 300 100" fill="none">
          <path d="M15 50 H285" stroke="currentColor" strokeWidth="2" />
          <path
            d="M65 50 C95 50 95 15 125 15 H195 C225 15 225 50 255 50"
            stroke="currentColor"
            strokeWidth="2"
            opacity=".65"
          />
          <path
            d="M125 50 C155 50 155 85 185 85 H265"
            stroke="currentColor"
            strokeWidth="2"
            opacity=".4"
          />
          {[35, 95, 155, 215, 275].map(x => (
            <circle key={x} cx={x} cy="50" r="5" fill="currentColor" />
          ))}
        </svg>
      </span>

      <span className="universe-eyebrow">
        {KIND_LABELS[timeline.kind]}
      </span>

      <strong className="universe-card-title">{timeline.name}</strong>

      <span className="universe-muted">
        {timeline.publisher || "Personal collection"}
      </span>

      {timeline.description && (
        <span className="universe-card-description">
          {timeline.description}
        </span>
      )}

      <span className="universe-card-stats">
        <span>{timeline.entryCount} issues</span>
        <span>{timeline.connectionCount} connections</span>
        {timeline.missingCount > 0 && (
          <span className="universe-missing">
            {timeline.missingCount} missing
          </span>
        )}
      </span>

      <TimelineProgress
        completed={timeline.completedCount}
        total={timeline.entryCount}
      />
    </button>
  );
}

/** Browses and manages persistent local reading timelines. */
export default function ManualTimelinePage({
  onOpen,
  refreshKey,
}: Props) {
  const [timelines, setTimelines] = useState<TimelineSummary[]>([]);
  const [selectedId, setSelectedId] = useState("");
  const [detail, setDetail] = useState<TimelineDetail | null>(null);
  const [page, setPage] = useState(0);
  const [revision, setRevision] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [mutationError, setMutationError] = useState("");
  const [draft, setDraft] = useState<TimelineInput | null>(null);
  const [editingId, setEditingId] = useState("");
  const [busy, setBusy] = useState(false);
  const mutationLock = useRef(false);

  // Query only the visible universe view and cancel obsolete reads.
  useEffect(() => {
    const controller = new AbortController();

    setLoading(true);
    setError("");

    async function load() {
      try {
        if (selectedId) {
          const result = await getTimeline(
            selectedId,
            controller.signal
          );

          if (!controller.signal.aborted) {
            setDetail(result);
          }
        } else {
          const result = await getTimelines(
            PAGE_SIZE,
            page * PAGE_SIZE,
            controller.signal
          );

          if (!controller.signal.aborted) {
            if (result.length === 0 && page > 0) {
              setPage(value => value - 1);
            } else {
              setTimelines(result);
            }
          }
        }
      } catch (error) {
        if (!controller.signal.aborted) {
          setError(errorMessage(error));
        }
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    }

    void load();

    return () => controller.abort();
  }, [selectedId, page, revision, refreshKey]);

  /** Opens a timeline without displaying a previous selection. */
  function selectTimeline(id: string) {
    setDetail(null);
    setError("");
    setMutationError("");
    setLoading(true);
    setSelectedId(id);
    window.scrollTo(0, 0);
  }

  /** Returns to the saved timeline collection. */
  function goBack() {
    setDetail(null);
    setDraft(null);
    setMutationError("");
    setError("");
    setLoading(true);
    setSelectedId("");
  }

  /** Opens the creation form. */
  function beginCreate() {
    setEditingId("");
    setMutationError("");
    setDraft(emptyDraft());
  }

  /** Opens the editor using current descriptive metadata. */
  function beginEdit(timeline: TimelineDetail) {
    setEditingId(timeline.id);
    setMutationError("");
    setDraft({
      name: timeline.name,
      description: timeline.description,
      publisher: timeline.publisher,
      kind: timeline.kind,
    });
  }

  /** Persists timeline metadata and reloads the affected view. */
  async function saveDraft(event: React.FormEvent) {
    event.preventDefault();

    if (!draft || mutationLock.current) return;

    mutationLock.current = true;
    setBusy(true);
    setMutationError("");

    try {
      if (editingId) {
        await updateTimeline(editingId, draft);
      } else {
        const created = await createTimeline(draft);
        selectTimeline(created.id);
      }

      setDraft(null);
      setRevision(value => value + 1);
    } catch (error) {
      setMutationError(errorMessage(error));
    } finally {
      mutationLock.current = false;
      setBusy(false);
    }
  }

  /** Removes a timeline after explicit confirmation. */
  async function removeTimeline() {
    if (!detail || mutationLock.current) return;

    if (!window.confirm(translate(
      `Delete "${detail.name}"? Your comics and reading progress will remain untouched.`
    ))) return;

    mutationLock.current = true;
    setBusy(true);
    setMutationError("");

    try {
      await deleteTimeline(detail.id);
      goBack();
      setRevision(value => value + 1);
    } catch (error) {
      setMutationError(errorMessage(error));
    } finally {
      mutationLock.current = false;
      setBusy(false);
    }
  }

  const nextEntry = detail?.entries.find(
    entry => entry.id === detail.nextEntryId
  );

  return (
    <section className="reading-universe">
      <header className="universe-header">
        <div>
          <span className="universe-eyebrow">YOUR COLLECTION, CONNECTED</span>
          <h1>Reading Universe</h1>
          <p className="universe-muted">
            Explore stories, crossovers and personal reading orders.
          </p>
        </div>

        {!selectedId && (
          <button
            className="universe-primary"
            disabled={busy || Boolean(draft)}
            onClick={beginCreate}
          >
            + New timeline
          </button>
        )}
      </header>

      {mutationError && (
        <div className="universe-error" role="alert">
          {mutationError}
        </div>
      )}

      {draft && (
        <form className="universe-editor" onSubmit={saveDraft}>
          <h2>{editingId ? "Edit timeline" : "Create timeline"}</h2>

          <fieldset disabled={busy}>
            <label>
              Name
              <input
                required
                maxLength={200}
                value={draft.name}
                onChange={event => setDraft({
                  ...draft, name: event.target.value,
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
              Category
              <select
                value={draft.kind}
                onChange={event => setDraft({
                  ...draft,
                  kind: event.target.value as TimelineKind,
                })}
              >
                {Object.entries(KIND_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>{label}</option>
                ))}
              </select>
            </label>

            <label>
              Description
              <textarea
                rows={3}
                maxLength={10000}
                value={draft.description}
                onChange={event => setDraft({
                  ...draft, description: event.target.value,
                })}
              />
            </label>

            <div className="universe-actions">
              <button
                type="button"
                onClick={() => {
                  setDraft(null);
                  setMutationError("");
                }}
              >
                Cancel
              </button>

              <button type="submit" className="universe-primary">
                {busy ? "Saving..." : "Save timeline"}
              </button>
            </div>
          </fieldset>
        </form>
      )}

      {selectedId && (
        <button
          className="universe-back"
          disabled={busy}
          onClick={goBack}
        >
          &larr; All timelines
        </button>
      )}

      {error ? (
        <div className="universe-empty" role="alert">
          <p>{error}</p>
          <button onClick={() => setRevision(value => value + 1)}>
            Retry
          </button>
        </div>
      ) : loading && (!selectedId || !detail) ? (
        <div className="library-message" role="status">
          Loading timelines...
        </div>
      ) : selectedId && detail ? (
        <>
          <section className="universe-detail-header">
            <span className="universe-eyebrow">
              {KIND_LABELS[detail.kind]}
            </span>

            <h2 translate="no">{detail.name}</h2>

            <p className="universe-muted">
              {detail.publisher || "Personal collection"} · {detail.source}
            </p>

            {detail.description && (
              <p className="universe-description">{detail.description}</p>
            )}

            <div className="universe-stat-grid">
              <div>
                <span>Issues</span>
                <strong>{detail.entryCount}</strong>
              </div>
              <div>
                <span>Completed</span>
                <strong>{detail.completedCount}</strong>
              </div>
              <div>
                <span>Missing</span>
                <strong className="universe-missing">
                  {detail.missingCount}
                </strong>
              </div>
              <div>
                <span>Connections</span>
                <strong>{detail.connections.length}</strong>
              </div>
            </div>

            <TimelineProgress
              completed={detail.completedCount}
              total={detail.entryCount}
            />

            <div className="universe-actions">
              {nextEntry?.book && (
                <button
                  className="universe-primary"
                  disabled={busy || Boolean(draft) || loading}
                  onClick={() => {
                    if (nextEntry.book) onOpen(nextEntry.book);
                  }}
                >
                  Continue reading
                </button>
              )}

              <button
                disabled={busy || Boolean(draft)}
                onClick={() => beginEdit(detail)}
              >
                Edit timeline
              </button>

              <button
                className="universe-danger"
                disabled={busy || Boolean(draft)}
                onClick={() => void removeTimeline()}
              >
                Delete timeline
              </button>
            </div>

            {nextEntry?.missing && (
              <p className="universe-missing">
                Next required issue is missing: {nextEntry.title}
              </p>
            )}
          </section>

          <TimelineEntryEditor
            key={detail.id}
            detail={detail}
            disabled={busy || Boolean(draft) || loading}
            onOpen={onOpen}
            onChanged={() => setRevision(value => value + 1)}
          />
        </>
      ) : (
        <>
          {timelines.length === 0 ? (
            <div className="universe-empty">
              <h2>No reading universes yet</h2>
              <p>
                Create a timeline to organize your comics into a personal
                reading order.
              </p>
              <button
                className="universe-primary"
                disabled={busy || Boolean(draft)}
                onClick={beginCreate}
              >
                Create your first timeline
              </button>
            </div>
          ) : (
            <div className="universe-card-grid">
              {timelines.map(timeline => (
                <TimelineCard
                  key={timeline.id}
                  timeline={timeline}
                  onSelect={() => {
                    if (!busy && !draft) selectTimeline(timeline.id);
                  }}
                />
              ))}
            </div>
          )}

          {(page > 0 || timelines.length === PAGE_SIZE) && (
            <div className="pagination">
              <button
                disabled={page === 0 || busy || Boolean(draft)}
                onClick={() => setPage(value => value - 1)}
              >
                Previous
              </button>
              <span>Page {page + 1}</span>
              <button
                disabled={timelines.length < PAGE_SIZE || busy || Boolean(draft)}
                onClick={() => setPage(value => value + 1)}
              >
                Next
              </button>
            </div>
          )}
        </>
      )}
    </section>
  );
}