import { useEffect, useRef, useState } from "react";
import JourneyView from "./JourneyView";

import { getBook, type Book } from "../lib/api";

import {
  getCuratedOrders,
  getCuratedOrder,
  type CuratedOrderSummary,
  type CuratedOrdersResult,
  type CuratedOrderDetail,
} from "../lib/universeApi";

/** Reader integration for externally curated reading lists. */
type Props = {
  universeId: string;
  refreshKey: number;
  onOpen: (book: Book) => void;
};

const LIST_LIMIT = 24;
const ENTRY_LIMIT = 48;

/** Formats local matching outcomes without asserting ownership. */
function statusLabel(status: string): string {
  switch (status) {
    case "matched": return "Matched locally";
    case "missing": return "No local match";
    case "ambiguous": return "Multiple possible matches";
    case "uncertain": return "Identification required";
    case "pending": return "Matching pending";
    case "completed": return "All positions completed";
    default: return "Unknown status";
  }
}

/** Displays coverage separately from actual reading progress. */
function Coverage({ order }: { order: CuratedOrderSummary }) {
  return (
    <div className="curated-coverage">
      <span>
        {order.matchedCount} / {order.entryCount} matched positions
      </span>

      <progress
        aria-label="Local collection coverage"
        value={order.matchedCount}
        max={Math.max(order.entryCount, 1)}
      />

      <span>
        {order.completedCount} / {order.entryCount} read
      </span>

      <progress
        aria-label="Reading progress"
        value={order.completedCount}
        max={Math.max(order.entryCount, 1)}
      />

      <small>
        {order.missingCount} unmatched | {order.unresolvedCount} unresolved
      </small>
    </div>
  );
}

/** Controls bounded server-side result pages. */
function Pagination({
  page,
  limit,
  total,
  onChange,
}: {
  page: number;
  limit: number;
  total: number;
  onChange: (page: number) => void;
}) {
  const pages = Math.max(1, Math.ceil(total / limit));

  if (pages <= 1 && page === 0) return null;

  return (
    <div className="pagination">
      <button
        disabled={page === 0}
        onClick={() => onChange(page - 1)}
      >
        Previous
      </button>

      <span>Page {page + 1} of {pages}</span>

      <button
        disabled={page + 1 >= pages}
        onClick={() => onChange(page + 1)}
      >
        Next
      </button>
    </div>
  );
}

/** Browses the external catalog without loading it into browser memory. */
export default function CuratedOrdersPanel({
  universeId,
  refreshKey,
  onOpen,
}: Props) {
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(0);
  const [entryPage, setEntryPage] = useState(0);
  const [selectedId, setSelectedId] = useState<number | null>(null);

  const [result, setResult] =
    useState<CuratedOrdersResult | null>(null);

  const [detail, setDetail] =
    useState<CuratedOrderDetail | null>(null);

  const [revision, setRevision] = useState(0);
  const [loading, setLoading] = useState(true);
  const [opening, setOpening] = useState(false);
  const [error, setError] = useState("");
  const [actionError, setActionError] = useState("");

  const openRequest = useRef<AbortController | null>(null);

  useEffect(() => {
    const timer = setTimeout(() => {
      setQuery(search);
      setPage(0);
    }, 200);

    return () => clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    const controller = new AbortController();

    setLoading(true);
    setError("");

    async function load() {
      try {
        if (selectedId === null) {
          const data = await getCuratedOrders(
            universeId,
            query,
            LIST_LIMIT,
            page * LIST_LIMIT,
            controller.signal,
          );

          if (!controller.signal.aborted) {
            setResult(data);

            if (page > 0 && data.orders.length === 0 &&
                !data.matchingPending) {
              setPage(Math.max(
                0, Math.ceil(data.total / LIST_LIMIT) - 1,
              ));
            }
          }
        } else {
          const data = await getCuratedOrder(
            selectedId,
            ENTRY_LIMIT,
            entryPage * ENTRY_LIMIT,
            controller.signal,
          );

          if (!controller.signal.aborted) {
            setDetail(data);
          }
        }
      } catch (failure) {
        if (!controller.signal.aborted) {
          setError(
            failure instanceof Error
              ? failure.message
              : String(failure),
          );
        }
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    }

    void load();

    return () => controller.abort();
  }, [
    universeId,
    query,
    page,
    selectedId,
    entryPage,
    refreshKey,
    revision,
  ]);

  useEffect(() => {
    return () => openRequest.current?.abort();
  }, []);

  /** Opens only a currently retrievable local book. */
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
    } catch (failure) {
      if (!controller.signal.aborted) {
        setActionError(
          failure instanceof Error
            ? failure.message
            : String(failure),
        );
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

  const order = detail?.order;

  return (
    <section className="reading-orders-panel">
      <header className="reading-orders-header">
        <div>
          <span className="cosmic-kicker">
            CURATED COMIC READING ORDERS
          </span>

          <h2>Discover your next story</h2>

          <p>
            External reading sequences matched against your library.
            These are reading orders, not verified fictional dates.
            Issues available inside omnibuses open their parent book.
            Individual issue page locations and progress are not inferred.
          </p>
        </div>

        <button
          disabled={loading || opening}
          onClick={() => setRevision(value => value + 1)}
        >
          Refresh
        </button>
      </header>

      {actionError && (
        <p role="alert">{actionError}</p>
      )}

      {selectedId === null ? (
        <div className="reading-orders-toolbar">
          <input
            type="search"
            aria-label="Search curated reading orders"
            placeholder="Search events, characters, series..."
            value={search}
            maxLength={500}
            onChange={event => setSearch(event.target.value)}
          />
        </div>
      ) : (
        <button
          disabled={opening}
          onClick={() => {
            setSelectedId(null);
            setDetail(null);
            setEntryPage(0);
          }}
        >
          Back to recommendations
        </button>
      )}

      {error ? (
        <div className="cosmic-empty" role="alert">
          <p>{error}</p>
          <button onClick={() => setRevision(value => value + 1)}>
            Retry
          </button>
        </div>
      ) : loading ? (
        <div className="cosmic-empty" role="status">
          Loading curated reading orders...
        </div>
      ) : selectedId === null && result ? (
        result.matchingPending ? (
          <div className="cosmic-empty">
            <h3>Catalog matching pending</h3>
            <p>
              Hermes needs to refresh its local comic matches.
              Refresh this page after background processing.
            </p>
          </div>
        ) : (
          <>
            <p className="reading-order-meta">
              {result.total} relevant curated reading orders
            </p>

            {result.orders.length === 0 ? (
              <div className="cosmic-empty">
                <h3>No relevant curated lists</h3>
                <p>
                  The catalog may not be installed, or no compatible
                  local comics have been matched.
                </p>
              </div>
            ) : (
              <div className="reading-order-grid">
                {result.orders.map(item => (
                  <button
                    key={item.id}
                    className="reading-order-card"
                    onClick={() => {
                      setDetail(null);
                      setEntryPage(0);
                      setSelectedId(item.id);
                    }}
                  >
                    <span className="cosmic-kicker">
                      {item.publisherHint || "CURATED"}
                    </span>

                    <strong translate="no">{item.name}</strong>

                    <small>{item.sourceName}</small>

                    <Coverage order={item} />

                    <small>
                      Next: {statusLabel(item.nextStatus)}
                    </small>
                  </button>
                ))}
              </div>
            )}

            <Pagination
              page={page}
              limit={LIST_LIMIT}
              total={result.total}
              onChange={setPage}
            />
          </>
        )
      ) : detail && order ? (
        <div className="reading-order-detail curated-detail">
          <JourneyView key={selectedId!} orderId={selectedId!} onOpen={onOpen} refreshKey={refreshKey} />
          <details><summary>Original catalog coverage and source details</summary>
          <h3>{order.name}</h3>

          {order.description && <p>{order.description}</p>}

          <div className="curated-provenance">
            <strong>{order.sourceName}</strong>
            <small>{order.sourceReference}</small>
            <small>{order.sourcePath}</small>
            <small>Version: {order.sourceVersion || "Unknown"}</small>
          </div>

          {detail.matchingPending ? (
            <p>Local ownership statistics are being refreshed.</p>
          ) : (
            <Coverage order={order} />
          )}

          <div className="reading-order-notice">
            {order.nextStatus === "completed"
              ? "All source positions completed."
              : order.nextStatus === "pending"
                ? "Matching pending."
                : `Next required position ${order.nextPosition}: ${
                    statusLabel(order.nextStatus)
                  }`}

            {!detail.matchingPending &&
              order.nextStatus === "matched" &&
              order.nextBookId && (
                <button
                  className="curated-read-next"
                  disabled={opening}
                  onClick={() => void openComic(order.nextBookId)}
                >
                  {opening ? "Opening..." : "Open next book"}
                </button>
              )}
          </div>

          <div className="reading-order-entry-list">
            {detail.entries.map(entry => (
              <div
                className="reading-order-entry"
                key={entry.position}
              >
                <span className="reading-order-position">
                  {entry.position}
                </span>

                <div className="reading-order-entry-title">
                  <strong>
                    {entry.series}
                    {entry.number ? ` #${entry.number}` : ""}
                  </strong>

                  <small>
                    {entry.status === "matched" &&
                      entry.evidence === "collected_edition"
                      ? "In omnibus"
                      : entry.completed
                        ? "Completed"
                        : statusLabel(entry.status)}

                    {entry.publicationYear !== null &&
                      ` | Published ${entry.publicationYear}`}
                  </small>
                </div>

                {!detail.matchingPending &&
                  entry.status === "matched" &&
                  entry.bookId && (
                    <button
                      disabled={opening}
                      onClick={() => void openComic(entry.bookId)}
                    >
                      {entry.evidence === "collected_edition"
                        ? "Open omnibus"
                        : entry.completed
                          ? "Read again"
                          : "Read"}
                    </button>
                  )}
              </div>
            ))}
          </div>

          <Pagination
            page={entryPage}
            limit={ENTRY_LIMIT}
            total={detail.total}
            onChange={setEntryPage}
          />
          </details>
        </div>
      ) : null}
    </section>
  );
}
