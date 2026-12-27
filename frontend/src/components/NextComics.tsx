import { useEffect, useRef, useState, type TouchEventHandler } from "react";
import { getNextReads, isReadable, type Book, type NextRead } from "../lib/api";
import { ReactiveCoverImage } from "./ReactiveCoverImage";

/** The ways to go on after the last page: every story arc, then the series. */
export function NextChoices({ arcs, series, busy, onOpen }: {
  arcs: NextRead[];
  series: NextRead | null;
  busy: boolean;
  onOpen: (book: Book) => void;
}) {
  const choices = [
    ...arcs.map(next => ({ ...next, label: "Continue the story arc" })),
    ...(series ? [{ ...series, label: "Continue the series" }] : []),
  ].filter(next => isReadable(next.book.format));

  if (choices.length === 0) {
    return <p>Your library has no comic that follows this one.</p>;
  }

  return (
    <ul className="next-comics-choices">
      {choices.map(({ name, book, label }) => (
        <li key={`${label}/${name}`}>
          <button type="button" disabled={busy} onClick={() => onOpen(book)}>
            <ReactiveCoverImage bookId={book.id} modified={book.modified} size={book.size} alt="" />
            <span>
              <small>{label}</small>
              <small translate="no">{name}</small>
              <strong translate="no">{book.title}</strong>
              {book.completed && <small>Already read</small>}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}

/** Follows the last page of a comic and offers what to read next. */
export default function NextComics({ bookId, title, error, onOpen, onStay, onLeave, onTouchStart, onTouchEnd }: {
  bookId: string;
  title: string;
  /** Why the comic could not be left. */
  error: string;
  onOpen: (book: Book) => Promise<void>;
  onStay: () => void;
  onLeave: () => void;
  onTouchStart: TouchEventHandler<HTMLElement>;
  onTouchEnd: TouchEventHandler<HTMLElement>;
}) {
  const [next, setNext] = useState<{ arcs: NextRead[]; series: NextRead | null } | null>(null);
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    heading.current?.focus();

    const controller = new AbortController();

    getNextReads(bookId, controller.signal).then(setNext).catch(problem => {
      if (!controller.signal.aborted) setFailure(problem instanceof Error ? problem.message : String(problem));
    });

    return () => controller.abort();
  }, [bookId]);

  return (
    <section
      className="next-comics"
      aria-labelledby="next-comics-heading"
      onTouchStart={onTouchStart}
      onTouchEnd={onTouchEnd}
    >
      <div>
        <h2 id="next-comics-heading" ref={heading} tabIndex={-1}>Finished</h2>
        <p translate="no">{title}</p>

        {(error || failure) && <p role="alert">{error || failure}</p>}

        {next ? (
          <NextChoices
            {...next}
            busy={busy}
            onOpen={book => {
              setBusy(true);
              void onOpen(book).finally(() => setBusy(false));
            }}
          />
        ) : !failure && (
          <p role="status">Looking for the next comics...</p>
        )}

        <div className="next-comics-actions">
          <button type="button" onClick={onStay}>Back to the last page</button>
          <button type="button" onClick={onLeave}>Back to library</button>
        </div>
      </div>
    </section>
  );
}
