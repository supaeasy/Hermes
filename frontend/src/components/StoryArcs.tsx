import { useEffect, useRef, useState } from "react";
import { useBackdropClose } from "../hooks/useBackdropClose";
import { getStoryArc, type Book, type StoryArc, type StoryArcIssue } from "../lib/api";
import { CatalogCoverToggle } from "./CatalogCover";
import { ChronologyCover } from "./ChronologyCard";
import "../chronology-grid.css";

/** Names the story arcs of a comic; a click lists all issues of the arc. */
export default function StoryArcs({ arcs, onOpen }: {
  arcs?: string[];
  onOpen: (book: Book) => void;
}) {
  const [shown, setShown] = useState("");

  if (!arcs?.length) return null;

  return (
    <>
      {arcs.map(arc => (
        <button
          key={arc}
          type="button"
          className="arc-open"
          title="Show all issues of this story arc"
          onClick={() => setShown(arc)}
        >
          <span translate="no">{arc}</span>
        </button>
      ))}

      {shown && (
        <StoryArcDialog
          name={shown}
          onClose={() => setShown("")}
          onOpen={book => {
            setShown("");
            onOpen(book);
          }}
        />
      )}
    </>
  );
}

/** One issue of an arc; the comics that hold it open with a click. */
export function StoryArcTile({ issue, onOpen }: {
  issue: StoryArcIssue;
  onOpen: (book: Book) => void;
}) {
  const book: Book | undefined = issue.books[0];
  // Comics that the list of the arc does not name show their own title.
  const caption = issue.series ? `${issue.series} #${issue.number}` : book?.title ?? "";
  const content = (
    <>
      <ChronologyCover
        node={{
          bookId: book?.id ?? null,
          title: caption,
          seriesName: issue.series,
          issueNumber: issue.number,
          collectedEdition: false,
          coverModified: book?.modified ?? 0,
          coverSize: book?.size ?? 0,
          completed: book?.completed ?? false,
          currentPage: book?.currentPage ?? 0,
          catalogIssueId: issue.catalogIssueId,
        }}
      />
      <span className="chronology-grid-title" translate="no">{caption}</span>
    </>
  );

  return (
    <li>
      {book ? (
        <button type="button" className="chronology-grid-card" title={book.title} onClick={() => onOpen(book)}>
          {content}
        </button>
      ) : (
        <div className="chronology-grid-card chronology-grid-missing">{content}</div>
      )}

      {issue.books.some(item => item.title !== caption) && issue.books.map(item => (
        <button key={item.id} type="button" className="arc-book" onClick={() => onOpen(item)}>
          <span translate="no">{item.title}</span>
        </button>
      ))}
    </li>
  );
}

function StoryArcDialog({ name, onOpen, onClose }: {
  name: string;
  onOpen: (book: Book) => void;
  onClose: () => void;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [arc, setArc] = useState<StoryArc | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    const dialog = dialogRef.current;
    dialog?.showModal();

    return () => dialog?.close();
  }, []);

  useEffect(() => {
    const controller = new AbortController();

    getStoryArc(name, controller.signal).then(setArc).catch(failure => {
      if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure));
    });

    return () => controller.abort();
  }, [name]);

  const owned = arc?.issues.filter(issue => issue.books.length > 0) ?? [];
  const read = owned.filter(issue => issue.books.some(book => book.completed));

  return (
    <dialog
      ref={dialogRef}
      className="metadata-dialog arc-dialog"
      aria-labelledby="arc-heading"
      {...useBackdropClose(onClose)}
      onCancel={event => {
        event.preventDefault();
        onClose();
      }}
    >
      <div className="metadata-header">
        <div>
          <h2 id="arc-heading" translate="no">{name}</h2>
          {arc && (
            <p>
              {arc.listed
                ? `${owned.length} of ${arc.issues.length} issues owned, ${read.length} read`
                : "There is no issue list for this story arc. Only your comics are shown."}
            </p>
          )}
        </div>

        <div className="arc-actions">
          {arc && owned.length < arc.issues.length && <CatalogCoverToggle />}
          <button type="button" onClick={onClose} aria-label="Close">
            &#215;
          </button>
        </div>
      </div>

      {error && <p className="metadata-error" role="alert">{error}</p>}
      {!arc && !error && <p className="arc-loading" role="status">Loading the story arc...</p>}

      {arc && (
        <ul className="chronology-grid arc-issues">
          {arc.issues.map((issue, index) => (
            <StoryArcTile key={index} issue={issue} onOpen={onOpen} />
          ))}
        </ul>
      )}
    </dialog>
  );
}
