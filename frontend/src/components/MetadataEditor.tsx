import { useArtworkUrl } from "../hooks/useArtworkRevision";
import { useEffect, useRef, useState } from "react";
import { ArtworkEditor } from "./ArtworkEditor";
import FileDetails from "./FileDetails";
import OriginalsEditor from "./OriginalsEditor";
import {

  getBookMetadata,
  saveBookMetadata,
  type Book,
  type MetadataFields,
  type MetadataOverrides,
  type MetadataResponse,
} from "../lib/api";

/** Properties for the book metadata editing dialog. */
type Props = {
  book: Book;
  onClose: () => void;
  onSaved: () => void;
};

/** Configuration for an editable metadata field. */
type Field = {
  key: keyof MetadataFields;
  label: string;
  type?: "number" | "textarea" | "select";
};

/** Primary descriptive metadata fields. */
const GENERAL_FIELDS: Field[] = [
  { key: "title", label: "Title" },
  { key: "series", label: "Series name" },
  { key: "number", label: "Number" },
  { key: "numberKind", label: "Numbering type", type: "select" },
  { key: "volume", label: "Volume", type: "number" },
  { key: "year", label: "Publication year", type: "number" },
  { key: "publisher", label: "Publisher" },
  { key: "imprint", label: "Imprint" },
];

/** Extended descriptive metadata fields. */
const DETAIL_FIELDS: Field[] = [
  { key: "writer", label: "Writer / Author" },
  { key: "penciller", label: "Penciller" },
  { key: "inker", label: "Inker" },
  { key: "colorist", label: "Colorist" },
  { key: "letterer", label: "Letterer" },
  { key: "coverArtist", label: "Cover artist" },
  { key: "editor", label: "Editor" },
  { key: "genre", label: "Genre" },
  { key: "characters", label: "Characters" },
  { key: "teams", label: "Teams" },
  { key: "storyArc", label: "Story arc" },
  { key: "language", label: "Language" },
  { key: "manga", label: "Manga" },
  { key: "ageRating", label: "Age rating" },
  { key: "summary", label: "Description", type: "textarea" },
];

/**
 * Edits persistent manual metadata independently of
 * automatically extracted metadata and original archives.
 */
export default function MetadataEditor({
  book,
  onClose,
  onSaved,
}: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const artworkUrl = useArtworkUrl(
    book.id, book.modified, book.size
  );

  const [data, setData] = useState<MetadataResponse | null>(null);
  const [draft, setDraft] = useState<MetadataOverrides | null>(null);
  const [tab, setTab] = useState<"general" | "details" | "originals" | "artwork">("general");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  // Open a native modal and restore focus when dismissed.
  useEffect(() => {
    const dialog = dialogRef.current;
    dialog?.showModal();

    return () => dialog?.close();
  }, []);

  // Load metadata only while the editor is open.
  useEffect(() => {
    const controller = new AbortController();

    getBookMetadata(book.id, controller.signal)
      .then(result => {
        if (controller.signal.aborted) return;

        setData(result);
        setDraft({ ...result.overrides });
      })
      .catch(err => {
        if (!controller.signal.aborted) {
          setError(String(err));
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      });

    return () => controller.abort();
  }, [book.id]);

  /**
   * Updates an individual override while retaining other fields.
   */
  function updateField(
    key: keyof MetadataFields,
    value: string | number | null
  ) {
    setDraft(current =>
      current ? { ...current, [key]: value } : current
    );
  }

  /**
   * Returns the manual value or inherited automatic value.
   */
  function fieldValue(key: keyof MetadataFields) {
    const manual = draft?.[key];

    if (manual !== null && manual !== undefined) {
      return manual;
    }

    if (key === "numberKind") return "";

    return data?.extracted?.[key] ?? "";
  }

  /**
   * Stages a reset of every manual field.
   * Changes are committed only when Save is pressed.
   */
  function resetAll() {
    setDraft(current => {
      if (!current) return current;

      const next = { ...current };

      for (const field of [...GENERAL_FIELDS, ...DETAIL_FIELDS]) {
        Object.assign(next, { [field.key]: null });
      }

      return next;
    });
  }

  /**
   * Persists manual corrections and refreshes the library.
   */
  async function save() {
    if (!draft || saving) return;

    setSaving(true);
    setError("");

    try {
      await saveBookMetadata(book.id, draft);
      onSaved();
      onClose();
    } catch (err) {
      setError(String(err));
    } finally {
      setSaving(false);
    }
  }

  /**
   * Renders a metadata input with its inheritance state
   * and an individual reset control.
   */
  function renderField(field: Field) {
    const manual = draft?.[field.key] != null;
    const value = fieldValue(field.key);
    const inputId = `metadata-${field.key}`;

    return (
      <div
        key={field.key}
        className={`metadata-field ${
          field.type === "textarea" ? "metadata-field-wide" : ""
        }`}
      >
        <div className="metadata-field-heading">
          <label htmlFor={inputId}>{field.label}</label>

          <button
            type="button"
            className="metadata-field-reset"
            disabled={!manual || saving}
            title="Restore automatic value"
            onClick={() => updateField(field.key, null)}
          >
            {manual ? "Reset" : "Auto"}
          </button>
        </div>

        {field.type === "textarea" ? (
          <textarea
            id={inputId}
            value={value}
            disabled={saving}
            rows={5}
            onChange={event =>
              updateField(field.key, event.target.value)
            }
          />
        ) : field.type === "select" ? (
          <select
            id={inputId}
            value={draft?.numberKind ?? "inherit"}
            disabled={saving}
            onChange={event =>
              updateField(
                field.key,
                event.target.value === "inherit"
                  ? null
                  : event.target.value
              )
            }
          >
            <option value="inherit">Automatic</option>
            <option value="">Unknown</option>
            <option value="issue">Issue</option>
            <option value="volume">Volume</option>
            <option value="chapter">Chapter</option>
            <option value="annual">Annual</option>
          </select>
        ) : (
          <input
            id={inputId}
            type={field.type ?? "text"}
            value={value}
            disabled={saving}
            onChange={event =>
              updateField(
                field.key,
                field.type === "number"
                  ? event.target.value === ""
                    ? null
                    : Number(event.target.value)
                  : event.target.value
              )
            }
          />
        )}
      </div>
    );
  }

  return (
    <dialog
      ref={dialogRef}
      className="metadata-dialog"
      aria-labelledby="metadata-heading"
      onClick={event => {
        if (
          event.target === event.currentTarget &&
          !saving &&
          !event.currentTarget.querySelector(
            ".artwork-editor[aria-busy='true']"
          )
        ) {
          onClose();
        }
      }}
      onCancel={event => {
        event.preventDefault();
        if (
          !saving &&
          !event.currentTarget.querySelector(
            ".artwork-editor[aria-busy='true']"
          )
        ) onClose();
      }}
    >
      <div className="metadata-header">
        <div>
          <h2 id="metadata-heading">Edit metadata</h2>
          <p translate="no">{book.title}</p>
        </div>

        <button
          type="button"
          disabled={saving}
          onClick={onClose}
          aria-label="Close metadata editor"
        >
          &#215;
        </button>
      </div>

      <nav className="metadata-tabs" aria-label="Metadata sections">
        <button
          type="button"
          className={tab === "general" ? "filter-active" : ""}
          aria-pressed={tab === "general"}
          onClick={() => setTab("general")}
        >
          General
        </button>

        <button
          type="button"
          className={tab === "details" ? "filter-active" : ""}
          aria-pressed={tab === "details"}
          onClick={() => setTab("details")}
        >
          Details
        </button>

        <button
          type="button"
          className={tab === "originals" ? "filter-active" : ""}
          aria-pressed={tab === "originals"}
          onClick={() => setTab("originals")}
        >
          Originals
        </button>

        <button
          type="button"
          className={tab === "artwork" ? "filter-active" : ""}
          aria-pressed={tab === "artwork"}
          onClick={() => setTab("artwork")}
        >
          Artwork
        </button>
      </nav>

      {tab === "artwork" ? (
        <ArtworkEditor
          book={book}
          onSaved={onSaved}
        />
      ) : tab === "originals" ? (
        <OriginalsEditor
          book={book}
          onSaved={onSaved}
        />
      ) : (
        <>
      <div className="metadata-body">
        <aside className="metadata-artwork">
          <img
            src={artworkUrl}
            alt={book.title}
          />

          <small>
            {data?.extracted?.source === "comicinfo"
              ? "ComicInfo.xml metadata"
              : data?.extracted
                ? "Filename metadata"
                : "Metadata unavailable"}
          </small>

          <small>Original archive preserved</small>

          <FileDetails book={book} />
        </aside>

        <section className="metadata-fields">
          {loading ? (
            <p>Loading metadata...</p>
          ) : draft ? (
            (tab === "general"
              ? GENERAL_FIELDS
              : DETAIL_FIELDS
            ).map(renderField)
          ) : null}
        </section>
      </div>

      {error && (
        <p className="metadata-error" role="alert">{error}</p>
      )}

      <footer className="metadata-footer">
        <button
          type="button"
          disabled={!draft || saving}
          onClick={resetAll}
        >
          Reset all fields
        </button>

        <div className="metadata-footer-actions">
          <button
            type="button"
            disabled={saving}
            onClick={onClose}
          >
            Cancel
          </button>

          <button
            type="button"
            className="filter-active"
            disabled={loading || saving || !draft}
            onClick={save}
          >
            {saving ? "Saving..." : "Save changes"}
          </button>
        </div>
      </footer>
        </>
      )}
    </dialog>
  );
}
