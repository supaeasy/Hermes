import { useEffect, useState } from "react";
import FileDetails from "../components/FileDetails";
import ImportDecisions from "../components/ImportDecisions";
import { useArtworkUrl } from "../hooks/useArtworkRevision";
import { translate } from "../i18n/language";
import {
  deleteBook,
  formatSize,
  getBook,
  getDuplicates,
  getImports,
  type Book,
  type Duplicates,
  type ImportedComic,
} from "../lib/api";
import "../missing.css";

const TAB_KEY = "hermes.duplicates.tab";
const CHOSEN_KEY = "hermes.duplicates.chosen";

/** A file to delete; keep is the one with the same content that stays. */
export type Removal = { book: Book; keep?: Book };

/** All copies of the identical groups that were not left out. */
export function copies(groups: Book[][], leftOut: ReadonlySet<string>): Removal[] {
  return groups.flatMap(([keep, ...others]) =>
    leftOut.has(keep.id) ? [] : others.map(book => ({ book, keep })));
}

/** Whether a file can be chosen: one of each issue always stays. */
export function canChoose(group: Book[], id: string, chosen: ReadonlySet<string>): boolean {
  return chosen.has(id) || group.some(book => book.id !== id && !chosen.has(book.id));
}

function toggled(set: ReadonlySet<string>, id: string): Set<string> {
  const next = new Set(set);
  if (!next.delete(id)) next.add(id);
  return next;
}

/** Finds comics that exist more than once and deletes the chosen files. */
export default function DuplicatesPage({ refreshKey, onOpen, onChanged }: {
  refreshKey: number;
  onOpen: (book: Book) => void;
  onChanged: () => void;
}) {
  const [result, setResult] = useState<Duplicates | null>(null);
  const [imports, setImports] = useState<ImportedComic[] | null>(null);
  // Comics that wait for a decision come first.
  const [tab, setTab] = useState(() => sessionStorage.getItem(TAB_KEY) || "new");
  const [leftOut, setLeftOut] = useState<ReadonlySet<string>>(new Set());
  const [chosen, setChosen] = useState<ReadonlySet<string>>(
    // Kept while a version is open in the reader.
    () => new Set(JSON.parse(sessionStorage.getItem(CHOSEN_KEY) || "[]") as string[]),
  );
  const [pages, setPages] = useState<ReadonlyMap<string, number>>(new Map());
  const [deleting, setDeleting] = useState<{ done: number; total: number } | null>(null);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  const busy = deleting !== null;
  const asking = tab === "new" && Boolean(imports?.length);
  const different = tab === "different";

  // The files are read on the server, so ask until that is done.
  useEffect(() => {
    if (busy) return;

    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    let first = true;

    async function load() {
      try {
        // Once all files are compared, imports are known to be identical.
        const [next, waiting] = await Promise.all([getDuplicates(controller.signal), getImports(controller.signal)]);
        if (controller.signal.aborted) return;
        setResult(next);
        if (first || next.pending === 0) setImports(waiting);
        first = false;
        if (next.pending > 0) timer = setTimeout(load, 2000);
      } catch (failure) {
        if (!controller.signal.aborted) setError(messageOf(failure));
      }
    }

    void load();

    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [refreshKey, busy]);

  useEffect(() => {
    sessionStorage.setItem(TAB_KEY, tab);
    sessionStorage.setItem(CHOSEN_KEY, JSON.stringify([...chosen]));
  }, [tab, chosen]);

  // Pages are counted when a file is opened for the first time, one after
  // another to spare the server.
  useEffect(() => {
    if (!different || !result || busy) return;

    const controller = new AbortController();

    void (async () => {
      for (const book of result.different.flat()) {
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
  }, [different, result, busy]);

  const removals: Removal[] = !result ? []
    : different ? result.different.flat().filter(book => chosen.has(book.id)).map(book => ({ book }))
    : copies(result.identical, leftOut);
  const size = formatSize(removals.reduce((sum, { book }) => sum + book.size, 0));

  async function remove() {
    if (busy || removals.length === 0 || !window.confirm(
      `${translate("Delete these files for good? This cannot be undone.")}\n\n${removals.length} (${size})`,
    )) return;

    setError("");
    setMessage("");

    let failed = 0;

    for (const [done, { book, keep }] of removals.entries()) {
      setDeleting({ done, total: removals.length });

      try {
        await deleteBook(book.id, false, keep?.id);
      } catch (failure) {
        failed++;
        setError(`${book.relativePath}: ${translate(messageOf(failure))}`);
      }
    }

    const deleted = removals.length - failed;
    setMessage(`${deleted} ${deleted === 1 ? "file" : "files"} deleted`);
    setChosen(new Set());
    setDeleting(null);
    onChanged();
  }

  const groups = (different ? result?.different : result?.identical) ?? [];

  return (
    <>
      <div className="library-heading">
        <div>
          <h1>Clean up duplicates</h1>
          <p>Comics that are in your library more than once</p>
        </div>
      </div>

      <div className="library-toolbar">
        <div className="format-filters">
          {Boolean(imports?.length) && (
            <button type="button" className={asking ? "filter-active" : ""} aria-pressed={asking} disabled={busy} onClick={() => setTab("new")}>
              New comics ({imports?.length})
            </button>
          )}
          <button type="button" className={asking || different ? "" : "filter-active"} aria-pressed={!asking && !different} disabled={busy} onClick={() => setTab("identical")}>
            Identical files ({result?.identical.length ?? 0})
          </button>
          <button type="button" className={different ? "filter-active" : ""} aria-pressed={different} disabled={busy} onClick={() => setTab("different")}>
            Different files ({result?.different.length ?? 0})
          </button>
        </div>

        {!asking && (busy || removals.length > 0) && (
          <button type="button" className="duplicates-delete" disabled={busy} onClick={() => void remove()}>
            {deleting
              ? `Deleting ${deleting.done + 1} of ${deleting.total}`
              : `Delete ${removals.length} ${removals.length === 1 ? "file" : "files"} (${size})`}
          </button>
        )}
      </div>

      {error && <div className="library-message" role="alert">{error}</div>}
      {message && <div className="library-message" role="status">{message}</div>}

      {asking && imports ? (
        <ImportDecisions comics={imports} onDone={onChanged} />
      ) : !result ? !error && (
        <div className="library-message" role="status">Looking for duplicates...</div>
      ) : result.pending > 0 ? (
        <div className="library-message" role="status">
          <p>{`Files compared: ${result.total - result.pending} of ${result.total}`}</p>
          <p>Hermes reads files of equal size completely. This takes a few minutes, but only once. You can leave this page.</p>
        </div>
      ) : groups.length === 0 ? (
        <div className="library-message">No duplicates here.</div>
      ) : (
        <>
          <p className="duplicates-note">
            {different
              ? "These files hold the same issue, but their content differs. Choose which ones to delete. One of each always stays."
              : "The content of these files is exactly the same. One of each stays and takes over reading progress and corrections."}
          </p>

          <ul className="missing-list duplicates-list">
            {groups.map(group => different ? (
              <li key={group[0].id}>
                <h2 translate="no">{group[0].title}</h2>
                <div className="duplicates-files">
                  {group.map(book => (
                    <DifferentFile
                      key={book.id}
                      book={{ ...book, pageCount: book.pageCount || (pages.get(book.id) ?? 0) }}
                      chosen={chosen.has(book.id)}
                      disabled={busy || !canChoose(group, book.id, chosen)}
                      onChoose={() => setChosen(toggled(chosen, book.id))}
                      onOpen={() => onOpen(book)}
                    />
                  ))}
                </div>
              </li>
            ) : (
              <li key={group[0].id}>
                <label className="duplicates-group">
                  <input
                    type="checkbox"
                    checked={!leftOut.has(group[0].id)}
                    disabled={busy}
                    onChange={() => setLeftOut(toggled(leftOut, group[0].id))}
                  />
                  <span>
                    <strong translate="no">{group[0].title}</strong>
                    <small>
                      <span>Stays:</span> <span translate="no">{group[0].relativePath}</span>
                    </small>
                    {group.slice(1).map(book => (
                      <small key={book.id} className="duplicates-copy">
                        <span>Copy:</span> <span translate="no">{book.relativePath}</span> ({formatSize(book.size)})
                      </small>
                    ))}
                  </span>
                </label>
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  );
}

function DifferentFile({ book, chosen, disabled, onChoose, onOpen }: {
  book: Book;
  chosen: boolean;
  disabled: boolean;
  onChoose: () => void;
  onOpen: () => void;
}) {
  const cover = useArtworkUrl(book.id, book.modified, book.size);

  return (
    <div className="version-row" data-chosen={chosen || undefined}>
      <img src={cover} alt="" loading="lazy" />

      <div className="version-details">
        <FileDetails book={book} />
        {book.completed && <small>Completed</small>}

        <label className="duplicates-choice">
          <input type="checkbox" checked={chosen} disabled={disabled} onChange={onChoose} />
          <span>Delete this file</span>
        </label>

        <div className="version-actions">
          <button type="button" onClick={onOpen}>Read this version</button>
        </div>
      </div>
    </div>
  );
}

function messageOf(failure: unknown) {
  return failure instanceof Error ? failure.message : String(failure);
}
