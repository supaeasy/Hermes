import {
  readChronologyCache,
  writeChronologyCache,
} from "../lib/chronologyCache";

import {
  readChronologyMode,
  readUniversePreference,
  writeUniversePreference,
} from "../lib/universePreferences";

import { useEffect, useRef, useState } from "react";

import { getBook, type Book } from "../lib/api";
import { createIssueReaderEntry } from "../lib/readerEntry";
import {
  getChronology,
  getChronologyLocation,
  type ChronologyNode,
  type ChronologyResult,
  type ChronologyMode,
} from "../lib/universeApi";

import ChronologyStoryInspector from "./ChronologyStoryInspector";
import ChronologyGraph from "./ChronologyGraph";
import { useChronologyBranches } from "../hooks/useChronologyBranches";

/** Reader integration for an individual fictional continuity. */
type Props = {
  continuityId: string;
  refreshKey: number;
  onOpen: (book: Book) => void;
};

/** Limits comic nodes and cover requests to a single page. */
const PAGE_SIZE = 48;

/** Reads a bounded saved page index for a continuity and mode. */
function readSavedPage(
  continuityId: string,
  mode: ChronologyMode,
): number {
  const page = Number(readUniversePreference(
    `page.${continuityId}.${mode}`, "0",
  ));

  return Number.isSafeInteger(page) && page >= 0 && page <= 100000
    ? page
    : 0;
}

/** Formats errors without exposing internal application state. */
function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/**
 * Loads bounded chronology pages and presents source-backed
 * fictional dates, local ownership and reader integration.
 */
function ChronologyViewerSession({
  continuityId,
  refreshKey,
  onOpen,
}: Props) {
  const [viewMode, setViewMode] =
    useState<ChronologyMode>(readChronologyMode);

  const [page, setPage] = useState(() =>
    readSavedPage(continuityId, viewMode),
  );

  const [result, setResult] = useState<ChronologyResult | null>(
    () => readChronologyCache(
      `${continuityId}:${viewMode}:${page}`,
    ),
  );

  /** Persists pagination independently for each browsing mode. */
  useEffect(() => {
    writeUniversePreference(
      `page.${continuityId}.${viewMode}`,
      String(page),
    );
  }, [continuityId, viewMode, page]);

  useEffect(() => {
    writeUniversePreference("mode", viewMode);
  }, [viewMode]);

  /** Changes browsing mode and resets pagination. */
  function changeViewMode(mode: ChronologyMode) {
    if (mode === viewMode) return;

    const nextPage = readSavedPage(continuityId, mode);

    setPage(nextPage);
    setSelectedId(readUniversePreference(
      `selection.${continuityId}:${mode}:${nextPage}`,
    ));
    setActionError("");
    setViewMode(mode);
  }
  const pageIdentity = `${continuityId}:${viewMode}:${page}`;
  const loadedIdentity = useRef(result ? pageIdentity : "");
  const multiverse = useChronologyBranches(
    loadedIdentity.current === pageIdentity ? result : null,
    pageIdentity,
  );
  const [revision, setRevision] = useState(0);
  const [loading, setLoading] = useState(!result);
  const [showLoading, setShowLoading] = useState(false);

  /** Avoids flashing a loading indicator for fast requests. */
  useEffect(() => {
    if (!loading) {
      setShowLoading(false);
      return;
    }

    const timer = window.setTimeout(
      () => setShowLoading(true),
      200,
    );

    return () => window.clearTimeout(timer);
  }, [loading]);
  const [error, setError] = useState("");
  const [actionError, setActionError] = useState("");
  const [selectedId, setSelectedId] = useState(() =>
    readUniversePreference(`selection.${pageIdentity}`),
  );

  /** Retains the selected story independently for each page. */
  useEffect(() => {
    writeUniversePreference(
      `selection.${pageIdentity}`,
      selectedId,
    );
  }, [pageIdentity, selectedId]);
  const [opening, setOpening] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);

  const root = useRef<HTMLDivElement>(null);
  const openRequest = useRef<AbortController | null>(null);

  useEffect(() => {
    const controller = new AbortController();

    const cached = readChronologyCache(pageIdentity);

    if (cached && loadedIdentity.current !== pageIdentity) {
      loadedIdentity.current = pageIdentity;
      setResult(cached);
    }

    setLoading(loadedIdentity.current !== pageIdentity);
    setError("");

    getChronology(
      continuityId,
      PAGE_SIZE,
      page * PAGE_SIZE,
      controller.signal,
      viewMode,
    )
      .then(data => {
        if (controller.signal.aborted) return;

        if (data.nodes.length === 0 && page > 0) {
          setSelectedId(readUniversePreference(
            `selection.${continuityId}:${viewMode}:0`,
          ));
          setPage(0);
          return;
        }

        writeChronologyCache(pageIdentity, data);
        loadedIdentity.current = pageIdentity;
        setResult(data);


      })
      .catch(error => {
        if (!controller.signal.aborted) {
          setError(messageOf(error));
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      });

    return () => controller.abort();
  }, [continuityId, page, revision, refreshKey, viewMode, pageIdentity]);

  useEffect(() => {
    setOpening(false);

    return () => {
      openRequest.current?.abort();
      openRequest.current = null;
    };
  }, []);

  useEffect(() => {
    /** Tracks native fullscreen transitions, including Escape. */
    function fullscreenChanged() {
      setFullscreen(document.fullscreenElement === root.current);
    }

    document.addEventListener(
      "fullscreenchange", fullscreenChanged,
    );

    return () => document.removeEventListener(
      "fullscreenchange", fullscreenChanged,
    );
  }, []);

  /** Opens a current local comic without using a stale book snapshot. */
  async function openComic(
    node: ChronologyNode,
    atIssue = false,
  ) {
    if (!node.bookId || openRequest.current || loading) return;

    const controller = new AbortController();

    openRequest.current = controller;

    setOpening(true);
    setActionError("");

    try {
      const [book, location] = await Promise.all([
        getBook(node.bookId, controller.signal),
        atIssue
          ? getChronologyLocation(node.id, controller.signal)
          : Promise.resolve(null),
      ]);

      if (controller.signal.aborted) return;

      const entry = atIssue
        ? createIssueReaderEntry(book, location)
        : null;

      if (atIssue && !entry) {
        throw new Error(
          "The issue location is no longer available. Check its location again.",
        );
      }

      if (!controller.signal.aborted) {
        if (document.fullscreenElement === root.current) {
          await document.exitFullscreen();
        }

        if (!controller.signal.aborted) {
          onOpen(entry
            ? { ...book, readerEntry: entry }
            : book);
        }
      }
    } catch (error) {
      if (!controller.signal.aborted) {
        setActionError(messageOf(error));
      }
    } finally {
      if (openRequest.current === controller) {
        openRequest.current = null;
      }

      if (!controller.signal.aborted) {
        setOpening(false);
      }
    }
  }

  /** Enters or exits native fullscreen when supported. */
  async function toggleFullscreen() {
    setActionError("");

    try {
      if (document.fullscreenElement === root.current) {
        await document.exitFullscreen();
      } else if (root.current?.requestFullscreen) {
        await root.current.requestFullscreen();
      } else {
        setActionError("Fullscreen is unavailable in this browser.");
      }
    } catch {
      setActionError("Unable to change fullscreen mode.");
    }
  }

  const visiblePages = [
    ...(result ? [result] : []),
    ...multiverse.expanded.map(item => item.result),
  ];

  const selectedPage = visiblePages.find(item =>
    item.nodes.some(node => node.id === selectedId),
  );

  const selected = selectedPage?.nodes.find(
    node => node.id === selectedId,
  );

  return (
    <div ref={root} className="chronology-viewer">
      <header className="chronology-viewer-header">
        <div className="map-view-modes" role="group"
        aria-label="Chronology browsing mode">
        {([
          ["chronology", "Chronology"],
          ["sequence", "Issues"],
          ["collection", "Owned"],
        ] as const).map(([mode, label]) => (
          <button
            key={mode}
            type="button"
            aria-pressed={viewMode === mode}
            disabled={opening}
            onClick={() => changeViewMode(mode)}
          >
            {label}
          </button>
        ))}
      </div>

        <div className="chronology-viewer-actions">
          <button
            type="button"
            disabled={loading || opening}
            onClick={() => setRevision(value => value + 1)}
          >
            Refresh
          </button>

          <button
            type="button"
            onClick={() => void toggleFullscreen()}
          >
            {fullscreen ? "Exit fullscreen" : "Fullscreen"}
          </button>
        </div>
      </header>



{multiverse.error && (
        <p className="chronology-warning" role="alert">
          {multiverse.error}
        </p>
      )}

      {actionError && (
        <p className="chronology-warning" role="alert">
          {actionError}
        </p>
      )}

      {error && loadedIdentity.current !== pageIdentity ? (
        <div className="chronology-empty" role="alert">
          <p>{error}</p>

          <button onClick={() => setRevision(value => value + 1)}>
            Retry
          </button>
        </div>
      ) : loading ||
          loadedIdentity.current !== pageIdentity ||
          multiverse.restoring ? (
        <div className="chronology-empty" role="status">
          {showLoading ? "Loading fictional chronology..." : null}
        </div>
      ) : !result || result.total === 0 ? (
        <div className="chronology-empty">
          <div className="chronology-empty-orbit" aria-hidden="true" />

          <h3>
            {viewMode === "collection"
              ? "No matched local issues"
              : viewMode === "sequence"
                ? "No documented issue sequences"
                : "This chronology is not documented yet"}
          </h3>

          <p>
            {viewMode === "collection"
              ? "Local ownership may still be unresolved or matching may be pending."
              : viewMode === "sequence"
                ? "No catalog issue sequences are available for this reality."
                : "Administrators can download the reading lists under Settings, Databases. Not every continuity has a list."}
          </p>

          <small>
            Publication dates will never be substituted for fictional dates.
          </small>
        </div>
      ) : (
        <>
          {result.matchingPending && (
            <p className="chronology-warning" role="status">
              Local comic matching is pending.
              Previously matched links may temporarily be hidden.
            </p>
          )}

          {/* HERMES_TIMELINE_INSPECTOR_V2 */}
          <div className={`timeline-workspace-body${selected && selectedPage ? " has-inspector" : ""}`}>
            <div className="timeline-workspace-map">
          <ChronologyGraph
            key={`${continuityId}-${page}-${viewMode}`}
            viewMode={viewMode}
            nodes={result.nodes}
            connections={result.connections ?? []}
            branches={result.branches ?? []}
            continuityId={result.continuity.id}
            continuityName={result.continuity.name}
            expanded={multiverse.expanded}
            loadingBranchId={multiverse.loadingId}
            onToggleBranch={(parent, branch) =>
              void multiverse.toggle(parent, branch)
            }
            calendar={result.continuity.calendar}
            selectedId={selectedId}
            onSelect={node => {
              setSelectedId(node.id);
              setActionError("");
            }}
          />

          </div>
          {selected && selectedPage && (
            <div className="timeline-inspector-dock">
            <ChronologyStoryInspector
              key={selected.id}
              node={selected}
              page={selectedPage}
              pages={visiblePages}
              opening={opening || loading}
              onClose={() => setSelectedId("")}
              onSelect={setSelectedId}
              onOpen={() => void openComic(selected)}
              onOpenIssue={() => void openComic(selected, true)}
            />
            </div>
          )}
          </div>

          <div className="chronology-pagination">
            <button
              disabled={page === 0 || opening}
              onClick={() => {
                const nextPage = Math.max(0, page - 1);

                setSelectedId(readUniversePreference(
                  `selection.${continuityId}:${viewMode}:${nextPage}`,
                ));

                setPage(nextPage);
              }}
            >
              Previous
            </button>

            <span>
              Page {page + 1} of {
                Math.max(1, Math.ceil(result.total / PAGE_SIZE))
              }
              {" | "}
              {result.total} placements
            </span>

            <button
              disabled={
                opening || (page + 1) * PAGE_SIZE >= result.total
              }
              onClick={() => {
                const nextPage = page + 1;

                setSelectedId(readUniversePreference(
                  `selection.${continuityId}:${viewMode}:${nextPage}`,
                ));

                setPage(nextPage);
              }}
            >
              Next
            </button>
          </div>
        </>
      )}
    </div>
  );
}

/** Isolates each continuity's restorable navigation session. */
export default function ChronologyViewer(props: Props) {
  return (
    <ChronologyViewerSession
      key={props.continuityId}
      {...props}
    />
  );
}
