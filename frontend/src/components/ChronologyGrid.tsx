import { useEffect, useRef, useState } from "react";
import { getBook, type Book } from "../lib/api";
import { createIssueReaderEntry } from "../lib/readerEntry";
import {
  getChronology,
  getChronologyArcs,
  getChronologyLocation,
  getTimelineArcProgress,
  lookupTimelineArcs,
  type ChronologyArc,
  type TimelineArcProgress,
  type ChronologyMode,
  type ChronologyNode,
  type ChronologyResult,
} from "../lib/universeApi";
import { formatFictionalYear } from "../lib/chronologyLayout";
import { readChronologyMode, writeUniversePreference } from "../lib/universePreferences";
import { takeTimelineFocus } from "../lib/timelineFocus";
import { isAdministrator } from "../lib/authSession";
import { useCover } from "../hooks/useCover";
import CatalogCover, { CatalogCoverToggle } from "./CatalogCover";
import ChronologyStoryInspector from "./ChronologyStoryInspector";
import ChronologyLines from "./ChronologyLines";
import "../chronology.css";
import "../chronology-map.css";
import "../timeline-cinematic.css";
import "../chronology-grid.css";

/** Entries loaded per request while scrolling. */
const CHUNK = 200;

/** The line map needs every entry and loads bigger parts. */
const LINE_CHUNK = 500;

type Props = {
  continuityId: string;
  refreshKey: number;
  onOpen: (book: Book) => void;
  /** Grid of covers, or lines per series in story order. */
  layout?: "grid" | "lines";
};

function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** Heading of the group an entry belongs to. */
function groupOf(node: ChronologyNode, mode: ChronologyMode, calendar: string): string {
  if (mode !== "chronology") {
    return node.seriesName || node.title;
  }

  if (node.fictionalStartYear !== null) {
    return formatFictionalYear(node.fictionalStartYear, calendar);
  }

  return node.dateLabel.trim();
}

/** One story with its cover and whether it is in the library. */
function GridCard({
  node,
  selected,
  onSelect,
}: {
  node: ChronologyNode;
  selected: boolean;
  onSelect: () => void;
}) {
  const standalone = Boolean(node.bookId) && !node.collectedEdition;
  const cover = useCover(node.bookId || "", node.coverModified, node.coverSize, standalone);
  const owned = Boolean(node.bookId);

  const status = !owned
    ? "Not owned"
    : node.completed
      ? "Completed"
      : node.currentPage > 0
        ? "In progress"
        : node.collectedEdition
          ? "In collection"
          : "Owned";

  const placeholder = (
    <span className="chronology-grid-placeholder">
      <span translate="no">{node.seriesName || node.title}</span>
      {node.issueNumber && <strong translate="no">#{node.issueNumber}</strong>}
    </span>
  );

  return (
    <button
      type="button"
      className={`chronology-grid-card${owned ? "" : " chronology-grid-missing"}`}
      data-node={node.id}
      aria-pressed={selected}
      onClick={onSelect}
      title={node.title}
    >
      <span className="chronology-grid-cover" ref={cover.containerRef}>
        {standalone && cover.state === "image" ? (
          <img src={cover.url} alt="" loading="lazy" decoding="async" onError={cover.onImageError} />
        ) : (
          <CatalogCover issueId={node.catalogIssueId} missing={!owned}>
            {placeholder}
          </CatalogCover>
        )}
        <span className={`chronology-grid-status chronology-grid-${owned ? "owned" : "absent"}`}>
          {status}
        </span>
      </span>
      <span className="chronology-grid-title" translate="no">
        {node.issueNumber ? `${node.seriesName} #${node.issueNumber}` : node.title}
      </span>
    </button>
  );
}

/**
 * Shows a whole continuity as a wrapping grid, grouped by fictional
 * year or by series, and loads further entries while scrolling.
 */
export default function ChronologyGrid({ continuityId, refreshKey, onOpen, layout = "grid" }: Props) {
  const lines = layout === "lines";
  // A comic to show: its entry is found in story order.
  const [focusId, setFocusId] = useState(() => takeTimelineFocus(continuityId));
  const [chosenMode, setViewMode] = useState<ChronologyMode>(
    () => (focusId ? "chronology" : readChronologyMode()),
  );
  // Lines always follow the story.
  const viewMode: ChronologyMode = lines ? "chronology" : chosenMode;
  const size = lines ? LINE_CHUNK : CHUNK;
  const [arcs, setArcs] = useState<ChronologyArc[]>([]);
  const [arcProgress, setArcProgress] = useState<TimelineArcProgress | null>(null);
  const [arcRevision, setArcRevision] = useState(0);
  const [result, setResult] = useState<ChronologyResult | null>(null);
  const [chunk, setChunk] = useState(0);
  const [revision, setRevision] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [selectedId, setSelectedId] = useState("");
  const [opening, setOpening] = useState(false);
  const [actionError, setActionError] = useState("");
  const sentinel = useRef<HTMLDivElement>(null);

  useEffect(() => {
    writeUniversePreference("mode", chosenMode);
  }, [chosenMode]);

  useEffect(() => {
    if (!lines) return;

    const controller = new AbortController();
    getChronologyArcs(continuityId, controller.signal)
      .then(result => {
        if (!controller.signal.aborted) setArcs(result);
      })
      .catch(() => {
        if (!controller.signal.aborted) setArcs([]);
      });

    getTimelineArcProgress(continuityId, controller.signal)
      .then(result => {
        if (!controller.signal.aborted) setArcProgress(result);
      })
      .catch(() => {
        if (!controller.signal.aborted) setArcProgress(null);
      });

    return () => controller.abort();
  }, [continuityId, lines, refreshKey, arcRevision]);

  // A new mode or a refresh starts from the beginning.
  useEffect(() => {
    setChunk(0);
    setResult(null);
  }, [continuityId, viewMode, refreshKey, revision, lines]);

  useEffect(() => {
    const controller = new AbortController();

    setLoading(true);
    setError("");

    getChronology(continuityId, size, chunk * size, controller.signal, viewMode, !lines)
      .then(data => {
        if (controller.signal.aborted) return;

        setResult(previous => chunk === 0 || !previous
          ? data
          : { ...data, nodes: [...previous.nodes, ...data.nodes] });
      })
      .catch(error => {
        if (!controller.signal.aborted) setError(messageOf(error));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });

    return () => controller.abort();
  }, [continuityId, viewMode, chunk, refreshKey, revision, size, lines]);

  const loaded = result?.nodes.length ?? 0;
  const more = Boolean(result) && loaded < (result?.total ?? 0);

  // The line map loads everything, one part after another.
  useEffect(() => {
    if (lines && more && !loading) setChunk(value => value + 1);
  }, [lines, more, loading]);

  // Load until the comic to show is there, then select and reveal it.
  useEffect(() => {
    if (!focusId || !result || loading) return;

    if (!result.nodes.some(node => node.id === focusId)) {
      if (more) setChunk(value => value + 1);
      else setFocusId("");
      return;
    }

    setSelectedId(focusId);
    setFocusId("");
    requestAnimationFrame(() => {
      document.querySelector(`[data-node="${CSS.escape(focusId)}"]`)
        ?.scrollIntoView({ block: "center", behavior: "smooth" });
    });
  }, [focusId, result, loading, more]);

  useEffect(() => {
    if (!more || loading || !sentinel.current) return;

    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) {
        setChunk(value => value + 1);
      }
    }, { rootMargin: "800px" });

    observer.observe(sentinel.current);
    return () => observer.disconnect();
  }, [more, loading]);

  async function openComic(node: ChronologyNode, atIssue = false) {
    if (!node.bookId || opening) return;

    setOpening(true);
    setActionError("");

    try {
      const [book, location] = await Promise.all([
        getBook(node.bookId),
        atIssue ? getChronologyLocation(node.id) : Promise.resolve(null),
      ]);
      const entry = atIssue ? createIssueReaderEntry(book, location) : null;

      if (atIssue && !entry) {
        throw new Error("The issue location is no longer available. Check its location again.");
      }

      onOpen(entry ? { ...book, readerEntry: entry } : book);
    } catch (error) {
      setActionError(messageOf(error));
    } finally {
      setOpening(false);
    }
  }

  const groups: { label: string; nodes: ChronologyNode[] }[] = [];
  for (const node of result?.nodes ?? []) {
    const label = groupOf(node, viewMode, result?.continuity.calendar ?? "");
    const last = groups[groups.length - 1];

    if (last && last.label === label) last.nodes.push(node);
    else groups.push({ label, nodes: [node] });
  }

  const selected = result?.nodes.find(node => node.id === selectedId);

  return (
    <div className="chronology-grid-view">
      <header className="chronology-viewer-header">
        {!lines && <div className="map-view-modes" role="group" aria-label="Chronology browsing mode">
          {([
            ["chronology", "Chronology"],
            ["sequence", "Issues"],
            ["collection", "Owned"],
          ] as const).map(([mode, label]) => (
            <button
              key={mode}
              type="button"
              aria-pressed={viewMode === mode}
              onClick={() => setViewMode(mode)}
            >
              {label}
            </button>
          ))}
        </div>}

        <div className="chronology-viewer-actions">
          <CatalogCoverToggle />
          <button type="button" disabled={loading} onClick={() => setRevision(value => value + 1)}>
            Refresh
          </button>
        </div>
      </header>

      {actionError && <p className="chronology-warning" role="alert">{actionError}</p>}

      {lines && arcProgress && (
        <p className="chronology-arc-progress">
          {arcProgress.issues > 0 ? (
            <>
              <span>Story arcs at Metron</span>
              {": "}
              <span>{arcProgress.checked}</span>
              {" / "}
              <span>{arcProgress.issues}</span>
              {" "}
              <span>issues of this timeline checked</span>
            </>
          ) : (
            <span>Story arcs come from the issues in your library.</span>
          )}
          {isAdministrator() && arcProgress.checked >= arcProgress.issues && (
            <button
              type="button"
              title="Asks Metron about every issue of this timeline, behind the issues of your library. Issues inside a known arc are skipped."
              onClick={() => {
                setActionError("");
                lookupTimelineArcs(continuityId)
                  .then(() => setArcRevision(value => value + 1))
                  .catch(error => setActionError(messageOf(error)));
              }}
            >
              Look up story arcs of this timeline
            </button>
          )}
        </p>
      )}

      {error && !result ? (
        <div className="chronology-empty" role="alert">
          <p>{error}</p>
          <button onClick={() => setRevision(value => value + 1)}>Retry</button>
        </div>
      ) : !result ? (
        <div className="chronology-empty" role="status">Loading fictional chronology...</div>
      ) : result.total === 0 ? (
        <div className="chronology-empty">
          <h3>
            {viewMode === "collection"
              ? "No matched local issues"
              : "This chronology is not documented yet"}
          </h3>
        </div>
      ) : (
        <div className={`chronology-grid-body${selected ? " has-inspector" : ""}`}>
          {lines ? (
            <div className="chronology-grid-groups">
              <ChronologyLines
                nodes={result.nodes}
                arcs={arcs}
                calendar={result.continuity.calendar}
                selectedId={selectedId}
                onSelect={node => setSelectedId(node.id)}
              />
              <div className="chronology-grid-footer" role="status">
                {loading ? "Loading more..." : null}
                <span>{loaded}</span>
                {" / "}
                <span>{result.total}</span>
              </div>
            </div>
          ) : (
          <div className="chronology-grid-groups">
            {groups.map((group, index) => (
              <section key={`${group.label}-${index}`} className="chronology-grid-group">
                {/* Series names stay as they are, date labels are translated. */}
                {!group.label ? (
                  <h3>Undated</h3>
                ) : viewMode === "chronology" ? (
                  <h3>{group.label}</h3>
                ) : (
                  <h3 translate="no">{group.label}</h3>
                )}
                <div className="chronology-grid">
                  {group.nodes.map(node => (
                    <GridCard
                      key={node.id}
                      node={node}
                      selected={node.id === selectedId}
                      onSelect={() => setSelectedId(node.id)}
                    />
                  ))}
                </div>
              </section>
            ))}

            <div ref={sentinel} className="chronology-grid-footer" role="status">
              {loading ? "Loading more..." : null}
              <span>{loaded}</span>
              {" / "}
              <span>{result.total}</span>
            </div>
          </div>
          )}

          {selected && (
            <div className="timeline-inspector-dock">
              <ChronologyStoryInspector
                key={selected.id}
                node={selected}
                page={result}
                pages={[result]}
                opening={opening}
                onClose={() => setSelectedId("")}
                onSelect={setSelectedId}
                onOpen={() => void openComic(selected)}
                onOpenIssue={() => void openComic(selected, true)}
              />
            </div>
          )}
        </div>
      )}
    </div>
  );
}
