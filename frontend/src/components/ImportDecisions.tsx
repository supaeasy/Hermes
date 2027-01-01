import { useEffect, useState } from "react";
import { useArtworkUrl } from "../hooks/useArtworkRevision";
import { translate } from "../i18n/language";
import { decideImport, getBook, type Book, type ImportDecision, type ImportedComic } from "../lib/api";
import FileDetails from "./FileDetails";

type Action = ImportDecision["action"];

/** The comic an action is about: one with the same content, else the first. */
export function decisionFor(comic: ImportedComic, action: Action): ImportDecision {
  const existing = comic.existing.find(item => item.same) ?? comic.existing[0];
  return { action, existing: action === "add" ? "" : existing.book.id };
}

/** Counts the decisions for the question before they are carried out. */
export function summary(decisions: Iterable<ImportDecision>): Record<Action, number> {
  const result = { delete: 0, add: 0, replace: 0 };
  for (const { action } of decisions) result[action]++;
  return result;
}

/** Asks what to do with new comics that are already in the library. */
export default function ImportDecisions({ comics, onDone }: {
  comics: ImportedComic[];
  onDone: () => void;
}) {
  const [decisions, setDecisions] = useState<ReadonlyMap<string, ImportDecision>>(new Map());
  const [pages, setPages] = useState<ReadonlyMap<string, number>>(new Map());
  const [progress, setProgress] = useState("");
  const [error, setError] = useState("");

  const busy = progress !== "";
  const identical = comics.filter(comic => comic.existing.some(item => item.same));
  const made = comics.filter(comic => decisions.has(comic.book.id));

  // Pages are counted when a file is opened for the first time, one after
  // another to spare the server.
  useEffect(() => {
    if (busy) return;

    const controller = new AbortController();

    void (async () => {
      for (const book of comics.flatMap(comic => [comic.book, ...comic.existing.map(item => item.book)])) {
        if (controller.signal.aborted) return;
        if (book.pageCount > 0) continue;

        try {
          const { pageCount } = await getBook(book.id, controller.signal);
          if (!controller.signal.aborted) setPages(current => new Map(current).set(book.id, pageCount));
        } catch {
          // The other details are still useful.
        }
      }
    })();

    return () => controller.abort();
  }, [comics, busy]);

  function decide(group: ImportedComic[], action: Action) {
    setDecisions(current => new Map([
      ...current,
      ...group.map(comic => [comic.book.id, decisionFor(comic, action)] as const),
    ]));
  }

  async function carryOut() {
    const count = summary(made.map(comic => decisions.get(comic.book.id)!));

    if (busy || made.length === 0 || !window.confirm([
      translate("Carry out these decisions? Deleted files are gone for good."),
      "",
      count.delete > 0 && `${translate("Delete the new file")}: ${count.delete}`,
      count.add > 0 && `${translate("Add as another version")}: ${count.add}`,
      count.replace > 0 && `${translate("Replace the existing file")}: ${count.replace}`,
    ].filter(line => line !== false).join("\n"))) return;

    setError("");

    for (const [done, comic] of made.entries()) {
      setProgress(`Comic ${done + 1} of ${made.length}`);

      try {
        await decideImport(comic.book.id, decisions.get(comic.book.id)!);
      } catch (failure) {
        setError(`${comic.book.relativePath}: ${translate(failure instanceof Error ? failure.message : String(failure))}`);
      }
    }

    setDecisions(new Map());
    setProgress("");
    onDone();
  }

  const known = (book: Book) => ({ ...book, pageCount: book.pageCount || (pages.get(book.id) ?? 0) });

  return (
    <>
      <p className="duplicates-note">
        You already have these new comics. They wait in the inbox until you decide.
      </p>

      <div className="library-toolbar">
        {identical.length > 0 && (
          <button type="button" disabled={busy} onClick={() => decide(identical, "delete")}>
            Delete identical ones ({identical.length})
          </button>
        )}
        <div className="format-filters" role="group" aria-label="Decide for all">
          <button type="button" disabled={busy} onClick={() => decide(comics, "delete")}>Delete all new ones</button>
          <button type="button" disabled={busy} onClick={() => decide(comics, "add")}>Add all</button>
          <button type="button" disabled={busy} onClick={() => decide(comics, "replace")}>Replace all</button>
        </div>
        {(busy || made.length > 0) && (
          <button type="button" className="duplicates-delete" disabled={busy} onClick={() => void carryOut()}>
            {busy ? progress : `Carry out ${made.length} ${made.length === 1 ? "decision" : "decisions"}`}
          </button>
        )}
      </div>

      {error && <div className="library-message" role="alert">{error}</div>}

      <ul className="missing-list duplicates-list">
        {comics.map(comic => {
          const decision = decisions.get(comic.book.id);

          return (
            <li key={comic.book.id}>
              <h2 translate="no">{comic.book.title}</h2>

              <div className="duplicates-files">
                <Side label="New" book={known(comic.book)} />
                {comic.existing.map(item => (
                  <Side key={item.book.id} label={item.same ? "Already there, identical" : "Already there"} book={known(item.book)} />
                ))}
              </div>

              <fieldset className="import-choice" disabled={busy}>
                <legend>What should happen with the new comic?</legend>
                <label>
                  <input
                    type="radio"
                    name={comic.book.id}
                    checked={decision?.action === "delete"}
                    onChange={() => decide([comic], "delete")}
                  />
                  <span>Delete the new file</span>
                </label>
                <label>
                  <input
                    type="radio"
                    name={comic.book.id}
                    checked={decision?.action === "add"}
                    onChange={() => decide([comic], "add")}
                  />
                  <span>Add as another version</span>
                </label>
                {comic.existing.map(({ book }) => (
                  <label key={book.id}>
                    <input
                      type="radio"
                      name={comic.book.id}
                      checked={decision?.action === "replace" && decision.existing === book.id}
                      onChange={() => setDecisions(new Map(decisions).set(comic.book.id, { action: "replace", existing: book.id }))}
                    />
                    <span>
                      <span>Replace the existing file</span>
                      {comic.existing.length > 1 && (
                        <small translate="no"> {book.relativePath.slice(book.relativePath.lastIndexOf("/") + 1)}</small>
                      )}
                    </span>
                  </label>
                ))}
              </fieldset>
            </li>
          );
        })}
      </ul>
    </>
  );
}

function Side({ label, book }: { label: string; book: Book }) {
  const cover = useArtworkUrl(book.id, book.modified, book.size);

  return (
    <div className="version-row">
      <img src={cover} alt="" loading="lazy" />
      <div className="version-details">
        <strong className="import-side">{label}</strong>
        <FileDetails book={book} />
      </div>
    </div>
  );
}
