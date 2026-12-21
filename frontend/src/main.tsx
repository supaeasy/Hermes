import { Activity, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import LibraryPage from "./pages/LibraryPage";
import ReaderPage from "./pages/ReaderPage";
import AuthGate from "./components/AuthGate";
import { isReadable, type Book } from "./lib/api";
import { loadLanguage, translate } from "./i18n/language";
import "./style.css";
import "./library.css";
import "./themes.css";

/**
 * Coordinates library and reader views while preserving mounted library state and refreshing progress after reading.
 */
function App() {
  const [selectedBook, setSelectedBook] = useState<Book | null>(null);
  const [scrollPosition, setScrollPosition] = useState(0);
  const [refreshKey, setRefreshKey] = useState(0);

  /**
   * Opens a supported book and records library scroll position.
   * @param book - Selected book.
   */
  function openBook(book: Book) {
    if (!isReadable(book.format)) {
      alert(translate("Support for this format is coming soon."));
      return;
    }

    setScrollPosition(window.scrollY);
    setSelectedBook(book);
  }

  /**
   * Returns to the library and increments its refresh key.
   */
  function closeBook() {
    setRefreshKey(key => key + 1);
    setSelectedBook(null);
  }

  useEffect(() => {
    if (!selectedBook) {
      window.scrollTo(0, scrollPosition);
    }
  }, [selectedBook, scrollPosition]);

  return (
    <>
      <Activity mode={selectedBook ? "hidden" : "visible"}>
        <LibraryPage
          onOpen={openBook}
          refreshKey={refreshKey}
          onProgressChange={() => setRefreshKey(key => key + 1)}
        />
      </Activity>

      {selectedBook && (
        <ReaderPage
          key={`${selectedBook.id}:${selectedBook.readerEntry?.journey?.stepId ?? ""}:${selectedBook.readerEntry?.page ?? ""}`}
          onOpen={book => setSelectedBook(book)}
          bookId={selectedBook.id}
          entry={selectedBook.readerEntry}
          onBack={closeBook}
        />
      )}
    </>
  );
}

loadLanguage();

createRoot(document.getElementById("root")!).render(<AuthGate><App /></AuthGate>);
