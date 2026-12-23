import { useEffect, useState } from "react";
import {
  getBookOriginals,
  resetBookOriginals,
  saveBookOriginals,
  type Book,
  type BookOriginals,
} from "../lib/api";
import OriginalsDialog from "./OriginalsDialog";

/** Edits which original issues a translation or collection contains. */
export default function OriginalsEditor({ book, onSaved }: {
  book: Book;
  onSaved: () => void;
}) {
  const [data, setData] = useState<BookOriginals | null>(null);
  const [text, setText] = useState("");
  const [adding, setAdding] = useState(false);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  function show(result: BookOriginals) {
    setData(result);
    setText(result.issues.join("\n"));
  }

  useEffect(() => {
    const controller = new AbortController();

    getBookOriginals(book.id, controller.signal)
      .then(show)
      .catch(err => {
        if (!controller.signal.aborted) setError(String(err));
      });

    return () => controller.abort();
  }, [book.id]);

  async function submit(request: Promise<BookOriginals>, done: string) {
    setSaving(true);
    setError("");
    setMessage("");

    try {
      show(await request);
      setMessage(done);
      onSaved();
    } catch (err) {
      setError(String(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
    <form
      aria-busy={saving}
      onSubmit={event => {
        event.preventDefault();
        void submit(saveBookOriginals(book.id, text), "Original issues saved.");
      }}
    >
      <div className="metadata-originals metadata-field">
        <div className="metadata-field-heading">
          <label htmlFor="metadata-originals">Original issues in this comic</label>
          {data && (
            <small>
              {data.none
                ? "Contains no US issues"
                : data.manual
                ? "Entered by hand"
                : data.issues.length > 0
                  ? "Found automatically"
                  : "None found"}
            </small>
          )}
        </div>

        <textarea
          id="metadata-originals"
          aria-describedby="metadata-originals-hint"
          rows={10}
          value={text}
          disabled={!data || saving}
          placeholder={"Spawn (1992) #1-2\nBatman / Lobo (2000)"}
          translate="no"
          onChange={event => setText(event.target.value)}
        />

        <p id="metadata-originals-hint">
          One American series per line, such as Spawn (1992) #1-2, 5. One-shots need no number. Every line is checked against the comic catalog.
        </p>
        <button
          type="button"
          className="browse-library"
          disabled={!data || saving}
          onClick={() => {
            setError("");
            setMessage("");
            setAdding(true);
          }}
        >
          + Add original issues
        </button>
        <p role="status">{message}</p>
      </div>

      {error && <p className="metadata-error" role="alert">{error}</p>}

      <footer className="metadata-footer">
        <button
          type="button"
          disabled={!data?.manual || saving}
          onClick={() => void submit(
            resetBookOriginals(book.id),
            "Hermes will read this comic again."
          )}
        >
          Detect automatically again
        </button>

        <div className="metadata-footer-actions">
          <button
            type="submit"
            className="filter-active"
            disabled={!data || saving || !text.trim()}
          >
            {saving ? "Saving..." : "Save original issues"}
          </button>
        </div>
      </footer>
    </form>

    {adding && (
      <OriginalsDialog
        book={book}
        linkedText={text}
        onClose={() => setAdding(false)}
        onSaved={originals => {
          show(originals);
          setMessage("Original issues saved.");
          onSaved();
        }}
      />
    )}
    </>
  );
}
