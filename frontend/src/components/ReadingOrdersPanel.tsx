import CuratedOrdersPanel from "./CuratedOrdersPanel";
import { useEffect, useMemo, useRef, useState } from "react";

import { getBook, type Book } from "../lib/api";

import {
  getAutomaticReadingOrders,
  type AutomaticReadingOrder,
  type AutomaticReadingOrdersResult,
} from "../lib/universeApi";

import {
  rankReadingOrders,
  readingOrderProgress,
  readingOrderSource,
  readingOrderState,
} from "../lib/readingOrderLogic";

import "../reading-orders.css";

/** Reader integration for local automatic reading suggestions. */
type Props = {
  universeId: string;
  refreshKey: number;
  onOpen: (book: Book) => void;
};

const ORDER_PAGE_SIZE = 24;
const ENTRY_PAGE_SIZE = 48;

/** Converts a request failure into a displayable message. */
function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** Labels reading suggestions without claiming complete lore coverage. */
function orderStatus(order: AutomaticReadingOrder): string {
  switch (readingOrderState(order)) {
    case "conflicting":
      return "Metadata conflicts - review required";

    case "blocked":
      return `Missing required position ${order.nextPosition}`;

    case "available":
      return order.completedCount > 0
        ? "Continue reading"
        : "Ready to explore";

    case "known-completed":
      return "All known local entries read";

    default:
      return "No confirmed next issue";
  }
}

/** Displays one generated plan with local reading progress. */
function ReadingOrderCard({
  order,
  selected,
  onSelect,
}: {
  order: AutomaticReadingOrder;
  selected: boolean;
  onSelect: () => void;
}) {
  const progress = readingOrderProgress(order);
  const state = readingOrderState(order);

  return (
    <button
      type="button"
      className="reading-order-card"
      aria-pressed={selected}
      onClick={onSelect}
    >
      <span className="cosmic-kicker">
        {order.kind === "series"
          ? "SERIES"
          : order.kind.replaceAll("_", " ").toUpperCase()}
      </span>

      <strong>{order.name}</strong>

      <small>{readingOrderSource(order)}</small>

      <span className={`reading-order-status status-${state}`}>
        {orderStatus(order)}
      </span>

      <progress
        aria-label={`${order.name} known reading progress`}
        value={progress.completed}
        max={Math.max(progress.total, 1)}
      />

      <span className="reading-order-meta">
        {progress.completed} / {progress.total} known positions

        {order.missingCount > 0 && (
          <> | {order.missingCount} missing</>
        )}
      </span>
    </button>
  );
}

/** Presents one bounded portion of an automatically suggested sequence. */
function ReadingOrderDetail({
  order,
  opening,
  onOpen,
}: {
  order: AutomaticReadingOrder;
  opening: boolean;
  onOpen: (id: string) => void;
}) {
  const [page, setPage] = useState(0);

  const totalPages = Math.max(
    1,
    Math.ceil(order.entries.length / ENTRY_PAGE_SIZE),
  );

  const currentPage = Math.min(page, totalPages - 1);
  const state = readingOrderState(order);

  const entries = order.entries.slice(
    currentPage * ENTRY_PAGE_SIZE,
    (currentPage + 1) * ENTRY_PAGE_SIZE,
  );

  return (
    <section className="reading-order-detail">
      <header className="reading-order-detail-header">
        <div>
          <span className="cosmic-kicker">SUGGESTED READING ORDER</span>
          <h3>{order.name}</h3>

          <p>{order.publisher || "Local collection"}</p>

          <p>{readingOrderSource(order)}</p>
        </div>

        {state === "available" && (
          <button
            type="button"
            disabled={opening}
            onClick={() => onOpen(order.nextBookId)}
          >
            {opening ? "Opening..." : "Read next known issue"}
          </button>
        )}
      </header>

      <div className={`reading-order-notice status-${state}`}>
        {orderStatus(order)}.

        {order.expectedCount === null && (
          <> The complete original issue count is unknown.</>
        )}

        {order.kind === "series" && (
          <> Unowned issues may not be detected.</>
        )}

        {order.status === "conflicting" && (
          <> Review the sequence before relying on its order.</>
        )}
      </div>

      {order.dateBasis === "publication" &&
        order.startYear !== null && (
          <p className="reading-order-meta">
            Known publication years: {order.startYear}

            {order.endYear !== null &&
              order.endYear !== order.startYear && (
                <> - {order.endYear}</>
              )}
          </p>
        )}

      <div className="reading-order-entry-list">
        {entries.map((entry, index) => (
          <div
            key={`${entry.bookId}-${entry.position}-${index}`}
            className="reading-order-entry"
          >
            <span className="reading-order-position">
              {entry.position || "?"}
            </span>

            <div className="reading-order-entry-title">
              <strong translate="no">{entry.title}</strong>

              <small>
                {entry.missing
                  ? "Missing issue identity or local copy"
                  : entry.completed
                    ? "Completed"
                    : "Owned"}

                {entry.publicationYear !== null && (
                  <> | Published {entry.publicationYear}</>
                )}
              </small>
            </div>

            {!entry.missing && entry.bookId ? (
              <button
                type="button"
                disabled={opening}
                onClick={() => onOpen(entry.bookId)}
              >
                {entry.completed ? "Read again" : "Read"}
              </button>
            ) : (
              <span className="reading-order-missing">Missing</span>
            )}
          </div>
        ))}
      </div>

      {totalPages > 1 && (
        <div className="pagination">
          <button
            disabled={currentPage === 0}
            onClick={() => setPage(currentPage - 1)}
          >
            Previous
          </button>

          <span>Page {currentPage + 1} of {totalPages}</span>

          <button
            disabled={currentPage + 1 >= totalPages}
            onClick={() => setPage(currentPage + 1)}
          >
            Next
          </button>
        </div>
      )}
    </section>
  );
}

/** Browses local reading recommendations on demand. */
function LocalReadingOrdersPanel({
  universeId,
  refreshKey,
  onOpen,
}: Props) {
  const [result, setResult] =
    useState<AutomaticReadingOrdersResult | null>(null);

  const [category, setCategory] =
    useState<"all" | "events" | "series">("all");

  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState("");
  const [page, setPage] = useState(0);
  const [revision, setRevision] = useState(0);
  const [loading, setLoading] = useState(true);
  const [opening, setOpening] = useState(false);
  const [error, setError] = useState("");
  const [actionError, setActionError] = useState("");

  const openRequest = useRef<AbortController | null>(null);

  useEffect(() => {
    const controller = new AbortController();

    setLoading(true);
    setError("");

    getAutomaticReadingOrders(
      universeId,
      controller.signal,
    )
      .then(data => {
        if (!controller.signal.aborted) {
          setResult(data);
        }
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
  }, [universeId, refreshKey, revision]);

  useEffect(() => {
    return () => openRequest.current?.abort();
  }, []);

  const allOrders = useMemo(() => [
    ...(result?.events ?? []),
    ...(result?.series ?? []),
  ], [result]);

  const filtered = useMemo(() => {
    const source = category === "events"
      ? result?.events ?? []
      : category === "series"
        ? result?.series ?? []
        : allOrders;

    const query = search.trim().toLowerCase();

    return rankReadingOrders(source.filter(order =>
      `${order.name} ${order.publisher}`
        .toLowerCase()
        .includes(query)
    ));
  }, [category, search, result, allOrders]);

  const totalPages = Math.max(
    1,
    Math.ceil(filtered.length / ORDER_PAGE_SIZE),
  );

  const currentPage = Math.min(page, totalPages - 1);

  const visible = filtered.slice(
    currentPage * ORDER_PAGE_SIZE,
    (currentPage + 1) * ORDER_PAGE_SIZE,
  );

  const selected = allOrders.find(
    order => order.id === selectedId,
  );

  /** Retrieves current book metadata before opening the reader. */
  async function openComic(id: string) {
    if (!id || openRequest.current || loading) return;

    const controller = new AbortController();

    openRequest.current = controller;
    setOpening(true);
    setActionError("");

    try {
      const book = await getBook(id, controller.signal);

      if (!controller.signal.aborted) {
        onOpen(book);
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

  return (
    <section className="reading-orders-panel">
      <header className="reading-orders-header">
        <div>
          <span className="cosmic-kicker">DISCOVER YOUR NEXT STORY</span>
          <h2>Reading orders</h2>
          <p>
            Suggestions generated from your comic collection.
            These sequences do not establish fictional chronology.
          </p>
        </div>

        <button
          type="button"
          disabled={loading || opening}
          onClick={() => setRevision(value => value + 1)}
        >
          Refresh
        </button>
      </header>

      {actionError && (
        <p role="alert" className="reading-order-notice status-blocked">
          {actionError}
        </p>
      )}

      <div className="reading-orders-toolbar">
        <nav className="cosmic-tabs" aria-label="Reading order filters">
          {(["all", "events", "series"] as const).map(item => (
            <button
              type="button"
              key={item}
              aria-pressed={category === item}
              onClick={() => {
                setCategory(item);
                setPage(0);
                setSelectedId("");
              }}
            >
              {item === "all"
                ? "All orders"
                : item === "events"
                  ? "Story arcs and events"
                  : "Series"}
            </button>
          ))}
        </nav>

        <input
          type="search"
          placeholder="Search reading orders..."
          aria-label="Search reading orders"
          value={search}
          maxLength={500}
          onChange={event => {
            setSearch(event.target.value);
            setPage(0);
            setSelectedId("");
          }}
        />
      </div>

      {error ? (
        <div className="cosmic-empty" role="alert">
          <p>{error}</p>

          <button onClick={() => setRevision(value => value + 1)}>
            Retry
          </button>
        </div>
      ) : loading ? (
        <div className="cosmic-empty" role="status">
          Discovering local reading orders...
        </div>
      ) : (
        <>
          {selected && (
            <div className="reading-order-selected">
              <button
                type="button"
                onClick={() => setSelectedId("")}
              >
                &larr; Back to all results
              </button>

              <ReadingOrderDetail
                key={selected.id}
                order={selected}
                opening={opening}
                onOpen={id => void openComic(id)}
              />
            </div>
          )}

          {!selected && (
            <>
              <p className="reading-order-meta">
                {filtered.length} suggested reading orders
              </p>

              {visible.length === 0 ? (
                <div className="cosmic-empty">
                  <h3>No matching reading orders</h3>
                  <p>
                    Scan more comics or allow metadata extraction
                    to finish.
                  </p>
                </div>
              ) : (
                <div className="reading-order-grid">
                  {visible.map(order => (
                    <ReadingOrderCard
                      key={order.id}
                      order={order}
                      selected={false}
                      onSelect={() => setSelectedId(order.id)}
                    />
                  ))}
                </div>
              )}

              {totalPages > 1 && (
                <div className="pagination">
                  <button
                    disabled={currentPage === 0}
                    onClick={() => setPage(currentPage - 1)}
                  >
                    Previous
                  </button>

                  <span>
                    Page {currentPage + 1} of {totalPages}
                  </span>

                  <button
                    disabled={currentPage + 1 >= totalPages}
                    onClick={() => setPage(currentPage + 1)}
                  >
                    Next
                  </button>
                </div>
              )}
            </>
          )}
        </>
      )}
    </section>
  );
}

/** Switches between local and externally curated reading plans. */
export default function ReadingOrdersPanel(props: Props) {
  const [mode, setMode] = useState<"curated" | "local">("curated");

  return (
    <div className="reading-orders-container">
      <nav className="reading-orders-mode" aria-label="Reading order source">
        <button
          type="button"
          aria-pressed={mode === "curated"}
          onClick={() => setMode("curated")}
        >
          Curated catalog
        </button>

        <button
          type="button"
          aria-pressed={mode === "local"}
          onClick={() => setMode("local")}
        >
          Local suggestions
        </button>
      </nav>

      {mode === "curated"
        ? <CuratedOrdersPanel {...props} />
        : <LocalReadingOrdersPanel {...props} />}
    </div>
  );
}