import { useEffect, useState } from "react";
import { getRecommendations, isReadable, type Book, type Recommendation } from "../lib/api";
import { ReactiveCoverImage } from "./ReactiveCoverImage";

const LABELS = {
  arc: "Continue the story arc",
  timeline: "Continue the timeline",
  series: "Continue the series",
};

/** Offers the unread comics that follow the ones finished last. */
export default function ReadNext({ onOpen, refreshKey }: {
  onOpen: (book: Book) => void;
  refreshKey: number;
}) {
  const [choices, setChoices] = useState<Recommendation[]>([]);

  useEffect(() => {
    const controller = new AbortController();

    getRecommendations(controller.signal)
      .then(found => setChoices(found.filter(choice => isReadable(choice.book.format))))
      .catch(error => {
        if (!controller.signal.aborted) console.error("Recommendations:", error);
      });

    return () => controller.abort();
  }, [refreshKey]);

  if (choices.length === 0) return null;

  return (
    <section className="continue-reading">
      <div className="continue-heading">
        <h2>Read next</h2>
      </div>

      <div className="continue-grid">
        {choices.map(({ kind, name, book }) => (
          <div key={book.id} className="continue-item">
            <button type="button" className="continue-card" onClick={() => onOpen(book)}>
              <ReactiveCoverImage
                bookId={book.id}
                modified={book.modified}
                size={book.size}
                alt=""
                loading="lazy"
                decoding="async"
              />

              <div className="continue-info">
                <h3 translate="no">{book.title}</h3>
                <small>{LABELS[kind]}</small>
                <small translate="no">{name}</small>
              </div>
            </button>
          </div>
        ))}
      </div>
    </section>
  );
}
