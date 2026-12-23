import { useEffect, useRef, useState } from "react";
import { useArtworkUrl } from "../hooks/useArtworkRevision";
import { useBackdropClose } from "../hooks/useBackdropClose";
import { translate } from "../i18n/language";
import { deleteBook, getBook, getBookVersions, type Book } from "../lib/api";
import { isAdministrator } from "../lib/authSession";
import FileDetails from "./FileDetails";

/** One file of the issue with its own actions. */
export function VersionRow({ book, busy, onRead, onDelete }: {
  book: Book;
  busy: boolean;
  onRead: () => void;
  onDelete: () => void;
}) {
  const cover = useArtworkUrl(book.id, book.modified, book.size);

  return (
    <li className="version-row">
      <img src={cover} alt="" />

      <div className="version-details">
        <FileDetails book={book} />

        {book.completed ? (
          <small>Completed</small>
        ) : book.currentPage > 0 && (
          <small>Page {book.currentPage}</small>
        )}

        <div className="version-actions">
          <button type="button" className="browse-library" disabled={busy} onClick={onRead}>
            Read this version
          </button>

          {isAdministrator() && (
            <button type="button" className="version-delete" disabled={busy} onClick={onDelete}>
              Delete file
            </button>
          )}
        </div>
      </div>
    </li>
  );
}

/** Offers all files of one issue for reading and deleting. */
export default function VersionsDialog({ book, onOpen, onClose, onChanged }: {
  book: Book;
  onOpen: (book: Book) => void;
  onClose: () => void;
  onChanged: () => void;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [versions, setVersions] = useState<Book[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const dialog = dialogRef.current;
    dialog?.showModal();

    return () => dialog?.close();
  }, []);

  useEffect(() => {
    const controller = new AbortController();

    getBookVersions(book.id, controller.signal)
      .then(found => {
        setVersions(found);

        // Pages are counted when a file is opened for the first time.
        for (const version of found) {
          if (version.pageCount > 0) continue;

          getBook(version.id, controller.signal)
            .then(({ pageCount }) => setVersions(current => current?.map(
              item => item.id === version.id ? { ...item, pageCount } : item,
            ) ?? null))
            .catch(() => {
              // The other details are still useful.
            });
        }
      })
      .catch(failure => {
        if (!controller.signal.aborted) setError(messageOf(failure));
      });

    return () => controller.abort();
  }, [book.id]);

  async function remove(version: Book) {
    if (busy || !window.confirm(
      `${translate("Delete this file for good? This cannot be undone.")}\n\n${version.relativePath}`,
    )) return;

    setBusy(true);
    setError("");

    try {
      await deleteBook(version.id);
      onChanged();

      const left = versions?.filter(item => item.id !== version.id) ?? [];
      if (left.length < 2) onClose();
      else setVersions(left);
    } catch (failure) {
      setError(messageOf(failure));
    } finally {
      setBusy(false);
    }
  }

  return (
    <dialog
      ref={dialogRef}
      className="metadata-dialog versions-dialog"
      aria-labelledby="versions-heading"
      {...useBackdropClose(() => {
        if (!busy) onClose();
      })}
      onCancel={event => {
        event.preventDefault();
        if (!busy) onClose();
      }}
    >
      <div className="metadata-header">
        <div>
          <h2 id="versions-heading">Choose a version</h2>
          <p translate="no">{book.title}</p>
        </div>

        <button type="button" disabled={busy} onClick={onClose} aria-label="Close">
          &#215;
        </button>
      </div>

      {error && <p className="metadata-error" role="alert">{error}</p>}

      {versions ? (
        <ul className="version-list">
          {versions.map(version => (
            <VersionRow
              key={version.id}
              book={version}
              busy={busy}
              onRead={() => onOpen(version)}
              onDelete={() => remove(version)}
            />
          ))}
        </ul>
      ) : !error && (
        <p className="version-loading" role="status">Loading versions...</p>
      )}
    </dialog>
  );
}

function messageOf(failure: unknown) {
  return failure instanceof Error ? failure.message : String(failure);
}
