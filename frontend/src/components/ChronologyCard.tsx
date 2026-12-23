import type { ChronologyNode } from "../lib/universeApi";
import { useCover } from "../hooks/useCover";
import CatalogCover from "./CatalogCover";

/** Whether a story is in the library and how far it is read. */
export function nodeStatus(
  node: Pick<ChronologyNode, "bookId" | "collectedEdition" | "completed" | "currentPage">,
) {
  return !node.bookId
    ? "Not owned"
    : node.completed
      ? "Completed"
      : node.currentPage > 0
        ? "In progress"
        : node.collectedEdition
          ? "In collection"
          : "Owned";
}

/** Cover of a story with a note whether it is in the library. */
export function ChronologyCover({ node }: {
  node: Pick<ChronologyNode, "bookId" | "title" | "seriesName" | "issueNumber" | "collectedEdition"
    | "coverModified" | "coverSize" | "completed" | "currentPage" | "catalogIssueId">;
}) {
  const standalone = Boolean(node.bookId) && !node.collectedEdition;
  const cover = useCover(node.bookId || "", node.coverModified, node.coverSize, standalone);
  const owned = Boolean(node.bookId);

  const placeholder = (
    <span className="chronology-grid-placeholder">
      <span translate="no">{node.seriesName || node.title}</span>
      {node.issueNumber && <strong translate="no">#{node.issueNumber}</strong>}
    </span>
  );

  return (
    <span className="chronology-grid-cover" ref={cover.containerRef}>
      {standalone && cover.state === "image" ? (
        <img src={cover.url} alt="" loading="lazy" decoding="async" onError={cover.onImageError} />
      ) : (
        <CatalogCover issueId={node.catalogIssueId} missing={!owned}>
          {placeholder}
        </CatalogCover>
      )}
      <span className={`chronology-grid-status chronology-grid-${owned ? "owned" : "absent"}`}>
        {nodeStatus(node)}
      </span>
    </span>
  );
}

/** One story as a button with its cover. */
export default function ChronologyCard({
  node,
  selected,
  faded = false,
  onSelect,
  caption = node.issueNumber ? `${node.seriesName} #${node.issueNumber}` : node.title,
}: {
  node: ChronologyNode;
  selected: boolean;
  /** Not part of the chosen story arc. */
  faded?: boolean;
  onSelect: () => void;
  caption?: string;
}) {
  return (
    <button
      type="button"
      className={`chronology-grid-card${node.bookId ? "" : " chronology-grid-missing"}${faded ? " chronology-grid-faded" : ""}`}
      data-node={node.id}
      aria-pressed={selected}
      onClick={onSelect}
      title={node.title}
    >
      <ChronologyCover node={node} />
      <span className="chronology-grid-title" translate="no">{caption}</span>
    </button>
  );
}
