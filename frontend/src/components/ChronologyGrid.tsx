import { useEffect, useMemo, useRef, useState } from "react";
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
import { formatFictionalYear, otherSeriesStation } from "../lib/chronologyLayout";
import { readChronologyMode, writeUniversePreference } from "../lib/universePreferences";
import { takeTimelineFocus } from "../lib/timelineFocus";
import { isAdministrator } from "../lib/authSession";
import { CatalogCoverToggle } from "./CatalogCover";
import ChronologyCard from "./ChronologyCard";
import ChronologyStoryInspector from "./ChronologyStoryInspector";
import ChronologyLines from "./ChronologyLines";
import ChronologyStation from "./ChronologyStation";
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
  // The line map loads without catalog issues, which take long to look
  // up. They are added for the entries on show; 0 means none is certain.
  const [catalogIssues, setCatalogIssues] = useState<ReadonlyMap<string, number>>(new Map());
  const [stationShown, setStationShown] = useState(0);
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
    if (lines && more && !loading && !error) setChunk(value => value + 1);
  }, [lines, more, loading, error]);

  // Load until the comic to show is there, then select and reveal it.
  useEffect(() => {
    if (!focusId || !result || loading) return;

    if (!result.nodes.some(node => node.id === focusId)) {
      // The line map already loads the next part by itself.
      if (!more) setFocusId("");
      else if (!lines && !error) setChunk(value => value + 1);
      return;
    }

    setSelectedId(focusId);
    setFocusId("");
    requestAnimationFrame(() => {
      document.querySelector(`[data-node="${CSS.escape(focusId)}"]`)
        ?.scrollIntoView({ block: "center", behavior: "smooth" });
    });
  }, [focusId, result, loading, more, lines, error]);

  useEffect(() => {
    if (!more || loading || error || !sentinel.current) return;

    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) {
        setChunk(value => value + 1);
      }
    }, { rootMargin: "800px" });

    observer.observe(sentinel.current);
    return () => observer.disconnect();
  }, [more, loading, error]);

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

  const withCatalogIssue = (node: ChronologyNode): ChronologyNode =>
    ({ ...node, catalogIssueId: node.catalogIssueId || catalogIssues.get(node.id) });

  const entry = result?.nodes.find(node => node.id === selectedId);
  const selected = entry && withCatalogIssue(entry);

  // Other series open below their line, everything else at the side.
  const station = useMemo(
    () => (lines && result ? otherSeriesStation(result.nodes, selectedId).map(withCatalogIssue) : []),
    [lines, result, selectedId, catalogIssues],
  );

  const firstShown = station[0]?.id ?? selectedId;
  const shownCount = station.length > 0 ? stationShown : 1;

  useEffect(() => {
    if (!lines || !result || !firstShown) return;

    const first = result.nodes.findIndex(node => node.id === firstShown);
    if (first < 0) return;

    const shown = result.nodes.slice(first, first + shownCount);
    const skip = shown.findIndex(node => !catalogIssues.has(node.id));
    if (skip < 0) return;

    const wanted = shown.slice(skip, skip + CHUNK);
    const controller = new AbortController();

    getChronology(continuityId, wanted.length, first + skip, controller.signal, viewMode)
      .then(data => {
        if (controller.signal.aborted) return;

        const found = new Map(data.nodes.map(node => [node.id, node.catalogIssueId ?? 0]));
        setCatalogIssues(previous => new Map([
          ...previous,
          ...wanted.map(node => [node.id, found.get(node.id) ?? 0] as const),
        ]));
      })
      .catch(() => {
        // The issue numbers stay in place of the covers.
      });

    return () => controller.abort();
  }, [continuityId, lines, viewMode, result, firstShown, shownCount, catalogIssues]);

  const inspector = selected && result && (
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
  );

  return (
    <div className="chronology-grid-view">
      <header className="chronology-viewer-header">
        {!lines && <div className="map-view-modes" role="group" aria-label="Chronology browsing mode">
          {([
            ["chronology", "Chronology"],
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

      {/* A missing part would leave a gap, so loading stops there. */}
      {error && result && (
        <p className="chronology-warning" role="alert">
          <span>{error}</span>{" "}
          <button type="button" onClick={() => setRevision(value => value + 1)}>Retry</button>
        </p>
      )}

      {result?.matchingPending && (
        <p className="chronology-warning" role="status">
          Your latest changes are still being compared. Refresh in a moment to see them.
        </p>
      )}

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
        <div className={`chronology-grid-body${selected && station.length === 0 ? " has-inspector" : ""}`}>
          {lines ? (
            <div className="chronology-grid-groups">
              <ChronologyLines
                nodes={result.nodes}
                arcs={arcs}
                calendar={result.continuity.calendar}
                selectedId={selectedId}
                onSelect={node => setSelectedId(node.id)}
              >
                {station.length > 0 && (
                  <ChronologyStation
                    key={station[0].id}
                    nodes={station}
                    selectedId={selectedId}
                    onSelect={setSelectedId}
                    onShown={setStationShown}
                  >
                    {inspector}
                  </ChronologyStation>
                )}
              </ChronologyLines>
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
                    <ChronologyCard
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

          {inspector && station.length === 0 && (
            <div className="timeline-inspector-dock">{inspector}</div>
          )}
        </div>
      )}
    </div>
  );
}
