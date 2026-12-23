import { useEffect, useState } from "react";

import {
  getBook,
  getBookMetadata,
  getBookOriginals,
  pageUrl,
  type Book,
} from "../lib/api";
import { showSeries } from "../lib/timelineFocus";
import { useCover } from "../hooks/useCover";
import FileDetails from "./FileDetails";

import type {
  ChronologyArc,
  ChronologyNode,
  ChronologyResult,
} from "../lib/universeApi";

import { formatPlacementDate } from "../lib/chronologyLayout";

import { useIssueSynopsis } from "../hooks/useIssueSynopsis";
import { ChronologyCover, nodeStatus } from "./ChronologyCard";
import { synopsisExcerpt } from "../lib/synopsisExcerpt";

import { useIssueLocation } from "../hooks/useIssueLocation";
import { resolveIssuePreview } from "../lib/issueLocation";
import type { ChronologyIssueLocation } from "../lib/universeApi";

import "../chronology-inspector.css";

/** Properties for the selected story encyclopedia panel. */
type Props = {
  node: ChronologyNode;
  page: ChronologyResult;
  pages: ChronologyResult[];
  opening: boolean;
  /** Story arcs of this timeline that the story is part of. */
  arcs: ChronologyArc[];
  arcColor: (arc: ChronologyArc) => string;
  activeArc: string;
  onToggleArc: (arc: ChronologyArc) => void;
  /** Neighbours in the order on show. */
  previous?: ChronologyNode;
  next?: ChronologyNode;
  onClose: () => void;
  onSelect: (id: string) => void;
  onOpen: () => void;
  onOpenIssue: () => void;
};

/** Displays an identified page of an issue inside a collection on demand. */
function ComicPreview({
  node,
  location,
  onRefresh,
}: {
  node: ChronologyNode;
  location: ChronologyIssueLocation | null;
  onRefresh: () => void;
}) {
  const [requested, setRequested] = useState(false);
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);

  const target = resolveIssuePreview(node, location);

  // The cover of a comic of its own is already shown above.
  if (!node.bookId || !node.collectedEdition || !target) return null;

  const caption =
    target.kind === "original_cover"
      ? "Identified original issue cover"
      : "Identified first page of this issue";

  return (
    <section className="story-inspector-preview">
      <h4>Comic preview</h4>

      {!requested ? (
        <>
          <small className="story-inspector-muted">
            {caption}
            {" | "}
            Archive page {target.page}
          </small>

          <button
            type="button"
            onClick={() => setRequested(true)}
          >
            {target.kind === "original_cover"
              ? "Show original cover"
              : "Show comic page"}
          </button>
        </>
      ) : failed ? (
        <>
          <p className="story-inspector-muted">
            This comic preview could not be loaded.
          </p>

          <button
            type="button"
            onClick={() => {
              setRequested(false);
              setFailed(false);
              setLoaded(false);
              onRefresh();
            }}
          >
            Retry preview
          </button>
        </>
      ) : (
        <figure>
          {!loaded && (
            <small role="status">Loading comic page...</small>
          )}

          <img
            src={pageUrl(node.bookId, target.page)}
            alt={`${caption}: ${node.seriesName} ${node.issueNumber}`}
            loading="lazy"
            decoding="async"
            draggable={false}
            onLoad={() => setLoaded(true)}
            onError={() => setFailed(true)}
          />

          <figcaption>
            {caption}
            {" | "}
            Archive page {target.page}
          </figcaption>
        </figure>
      )}
    </section>
  );
}

/** The comic of the library that holds the story, and what is in it. */
function OwnedBook({ node, book }: { node: ChronologyNode; book: Book }) {
  const collected = Boolean(node.collectedEdition);
  const cover = useCover(book.id, book.modified, book.size, collected);
  const [issues, setIssues] = useState<string[]>([]);

  useEffect(() => {
    if (!collected) return;

    const controller = new AbortController();

    getBookOriginals(book.id, controller.signal)
      .then(result => setIssues(result.issues.map(name => name.replace(/ \(\d{4}\)(?= #)/, ""))))
      .catch(() => {
        // The comic itself is shown without its list.
      });

    return () => controller.abort();
  }, [book.id, collected]);

  const reading = !book.completed && book.currentPage > 0 && book.pageCount > 0;

  return (
    <>
      <div className="story-inspector-book">
        {collected && (
          <span className="story-inspector-thumb" ref={cover.containerRef}>
            {cover.state === "image" && (
              <img src={cover.url} alt="" decoding="async" onError={cover.onImageError} />
            )}
          </span>
        )}

        <div>
          <strong translate="no">{book.title}</strong>
          <p>
            {reading ? (
              <span>{`Page ${book.currentPage} of ${book.pageCount}`}</span>
            ) : (
              <>
                {book.pageCount > 0 && <><span>{`${book.pageCount} pages`}</span>{" · "}</>}
                <span>{book.completed ? "Completed" : "Unread"}</span>
              </>
            )}
          </p>
          {reading && <progress value={book.currentPage} max={book.pageCount} aria-label="Reading progress" />}
        </div>
      </div>

      {issues.length > 0 && (
        <details className="story-inspector-contents" open={issues.length <= 8}>
          <summary>{issues.length === 1 ? "Contains 1 issue" : `Contains ${issues.length} issues`}</summary>
          <ul translate="no">
            {issues.map((name, index) => (
              <li key={index} aria-current={name === `${node.seriesName} #${node.issueNumber}` || undefined}>
                {name}
              </li>
            ))}
          </ul>
        </details>
      )}
    </>
  );
}

/**
 * Presents readable story information before technical provenance.
 *
 * Metadata is requested only for the selected standalone issue.
 * Collection summaries are never substituted for original issues.
 */
export default function ChronologyStoryInspector({
  node,
  page,
  pages,
  opening,
  arcs,
  arcColor,
  activeArc,
  onToggleArc,
  previous,
  next,
  onClose,
  onSelect,
  onOpen,
  onOpenIssue,
}: Props) {
  const { issue } = useIssueSynopsis(node.id);

  const {
    location,
    refresh: refreshLocation,
  } = useIssueLocation(node);

  const canReadIssue = Boolean(
    node.collectedEdition &&
    location?.status === "located" &&
    typeof location.pageStart === "number" &&
    Number.isSafeInteger(location.pageStart) &&
    location.pageStart >= 1 &&
    location.pageStart <= 20000,
  );

  const [summary, setSummary] = useState("");
  const [book, setBook] = useState<Book | null>(null);

  useEffect(() => {
    if (!node.bookId) return;

    const controller = new AbortController();

    getBook(node.bookId, controller.signal)
      .then(setBook)
      .catch(() => {
        // Missing file details must not interrupt reading.
      });

    return () => controller.abort();
  }, [node.bookId]);

  useEffect(() => {
    if (!node.bookId || node.collectedEdition) return;

    const controller = new AbortController();

    getBookMetadata(node.bookId, controller.signal)
      .then(data => {
        if (controller.signal.aborted) return;

        const text =
          data.overrides.summary ??
          data.extracted?.summary ??
          "";

        setSummary(text.trim());
      })
      .catch(() => {
        // Missing descriptions must not interrupt reading.
      });

    return () => controller.abort();
  }, [node.bookId, node.collectedEdition]);

  const related = new Map<
    string,
    ChronologyResult["connections"][number]
  >();

  for (const item of pages) {
    for (const connection of item.connections ?? []) {
      if (
        connection.fromPlacementId === node.id ||
        connection.toPlacementId === node.id
      ) {
        related.set(connection.id, connection);
      }
    }

    for (const branch of item.branches ?? []) {
      const connection = branch.connection;

      if (
        connection.fromPlacementId === node.id ||
        connection.toPlacementId === node.id
      ) {
        related.set(connection.id, connection);
      }
    }
  }

  const allNodes = pages.flatMap(item => item.nodes);

  const issueYear =
    issue?.publicationYear ?? node.publicationYear;

  const placementDate = formatPlacementDate(
    node,
    page.continuity.calendar,
  );

  const offlineSummary =
    issue?.stories[0]?.synopsis ?? "";

  const overview = summary || offlineSummary;
  const excerpt = synopsisExcerpt(overview);

  const hasFullSynopsis =
    Boolean(overview && excerpt !== overview.trim()) ||
    Boolean(!summary && issue && issue.stories.length > 1);

  return (
    <aside
      className="chronology-selection story-inspector"
      aria-label="Selected story details"
    >
      <div className="story-inspector-header">
        <ChronologyCover node={node} />

        <div>
          <h3 translate="no">{node.title}</h3>

          {/* Many titles are just the series and the number. */}
          {node.issueNumber && node.title !== `${node.seriesName} #${node.issueNumber}` && (
            <p className="story-inspector-issue" translate="no">
              {node.seriesName} #{node.issueNumber}
            </p>
          )}

          {(issue?.releaseDate || issueYear) && (
            <p>
              Released {issue?.releaseDate || issueYear}
            </p>
          )}

          {placementDate && <p>{placementDate}</p>}

          <span className={`story-inspector-status${node.bookId ? " is-owned" : ""}`}>
            {nodeStatus(node)}
          </span>

          {arcs.length > 0 && (
            <div className="story-inspector-arcs" role="group" aria-label="Story arcs">
              {arcs.map(arc => (
                <button
                  key={arc.name}
                  type="button"
                  aria-pressed={activeArc === arc.name}
                  title="Highlight this story arc in the timeline"
                  style={{ borderLeftColor: arcColor(arc) }}
                  onClick={() => onToggleArc(arc)}
                >
                  <span translate="no">{arc.name}</span>
                </button>
              ))}
            </div>
          )}
        </div>

        <button
          type="button"
          className="story-inspector-close"
          aria-label="Close story details"
          onClick={onClose}
        >
          &#215;
        </button>
      </div>

      {node.bookId && (
        <section className="story-inspector-owned">
          <h4>In your collection</h4>

          {book && <OwnedBook node={node} book={book} />}

          <div className="story-inspector-actions">
            <button
              type="button"
              className="story-inspector-read"
              disabled={opening}
              onClick={canReadIssue ? onOpenIssue : onOpen}
            >
              {opening
                ? "Opening..."
                : canReadIssue
                  ? "Read issue"
                  : (book ?? node).completed
                    ? "Read again"
                    : (book ?? node).currentPage > 0
                      ? "Resume reading"
                      : "Read"}
            </button>

            {book?.seriesId && (
              <button type="button" onClick={() => showSeries(book.seriesId!)}>
                Open series
              </button>
            )}

            {canReadIssue && (
              <button type="button" disabled={opening} onClick={onOpen}>
                Open omnibus
              </button>
            )}
          </div>
        </section>
      )}

      {overview && (
        <section className="story-inspector-overview">
          <h4>Story overview</h4>

          <small className="story-inspector-spoiler">
            Contains story spoilers
          </small>

          {!summary && issue?.stories[0]?.title && (
            <h5 className="story-inspector-story-title">
              {issue.stories[0].title}
            </h5>
          )}

          <p className="story-inspector-description">
            {excerpt}
          </p>

          {hasFullSynopsis && (
            <details
              key={node.id}
              className="story-inspector-full-synopsis"
            >
              <summary>Read full synopsis</summary>

              {summary ? (
                <p className="story-inspector-description">
                  {summary}
                </p>
              ) : (
                issue?.stories.map(story => (
                  <article key={story.number}>
                    {story.title && <h5>{story.title}</h5>}

                    <p className="story-inspector-description">
                      {story.synopsis}
                    </p>
                  </article>
                ))
              )}
            </details>
          )}

          <small className="story-inspector-muted">
            {summary
              ? "From your local comic metadata"
              : "Issue synopsis from Marvel Database"}
          </small>
        </section>
      )}

      <ComicPreview
        key={JSON.stringify([
          node.id,
          node.bookId,
          node.coverModified,
          node.coverSize,
          location?.pageStart,
          location?.coverPage,
        ])}
        node={node}
        location={location}
        onRefresh={refreshLocation}
      />

      {related.size > 0 && (
        <section className="story-inspector-relationships">
          <h4>Connected stories</h4>

          {[...related.values()].map(connection => {
            const otherId =
              connection.fromPlacementId === node.id
                ? connection.toPlacementId
                : connection.fromPlacementId;

            const other = allNodes.find(
              item => item.id === otherId,
            );

            return (
              <div
                key={connection.id}
                className="story-inspector-related"
              >
                {other ? (
                  <button
                    type="button"
                    onClick={() => onSelect(otherId)}
                  >
                    {other.title}
                  </button>
                ) : (
                  <strong>Connected reality or story</strong>
                )}

                <small>
                  {connection.relationship.replaceAll("_", " ")}
                </small>
              </div>
            );
          })}
        </section>
      )}

      {(previous || next) && (
        <nav className="story-inspector-steps" aria-label="Neighbouring stories">
          {previous && (
            <button type="button" onClick={() => onSelect(previous.id)}>
              <small>← Earlier</small>
              <span translate="no">{previous.title}</span>
            </button>
          )}
          {next && (
            <button type="button" className="story-inspector-next" onClick={() => onSelect(next.id)}>
              <small>Later →</small>
              <span translate="no">{next.title}</span>
            </button>
          )}
        </nav>
      )}

      <details className="story-inspector-sources">
        <summary>{node.bookId ? "File and sources" : "Sources"}</summary>

        {book && <FileDetails book={book} />}

        <p>
          Source: {node.sourceName}
          {node.sourceVersion
            ? ` (${node.sourceVersion})`
            : ""}
        </p>

        {node.sourceReference && (
          <p>{node.sourceReference}</p>
        )}

        <p>
          Date precision: {node.precision}
          {" | "}
          Confidence: {node.confidence}
        </p>

        <p>Local matching: {node.matchStatus}</p>

        {issue && (
          <>
            <p>Synopsis source: {issue.source}</p>
            <p>Article: {issue.articleTitle}</p>
            <p>Source revision: {issue.revisionId}</p>
            <p>{issue.sourceUrl}</p>
            <p>
              Original issue identity supported by the
              offline comic catalog. Synopsis text is
              sourced independently of fictional chronology.
            </p>
          </>
        )}

        {node.notes && <p>{node.notes}</p>}

        {node.collectedEdition && (
          <>
            {location?.status === "located" ? (
              <p>
                Issue start: archive page {location.pageStart}
                {" | "}
                Evidence: {location.evidence?.replaceAll("_", " ")}
              </p>
            ) : (
              <p>Individual issue location is not established.</p>
            )}

            {location?.coverPage != null && (
              <p>
                Identified cover: archive page {location.coverPage}
              </p>
            )}

            <p>
              Reading progress currently belongs to
              the complete collected edition.
            </p>
          </>
        )}

        {[...related.values()].map(connection => (
          <div key={connection.id}>
            <p>
              {connection.relationship.replaceAll("_", " ")}
              {" | "}
              {connection.confidence}
            </p>

            <p>{connection.sourceReference}</p>

            {connection.notes && <p>{connection.notes}</p>}
          </div>
        ))}
      </details>
    </aside>
  );
}