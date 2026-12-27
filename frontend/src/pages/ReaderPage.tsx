import { authFetch, sessionEpoch } from "../lib/authSession";
import HermesLogo from "../components/HermesLogo";
import { useEffect, useRef, useState } from "react";
import { getBook, pageUrl, getProgress, saveProgress } from "../lib/api";
import ReaderSettings from "../components/ReaderSettings";
import JourneyReaderBar from "../components/JourneyReaderBar";
import { saveJourneyResume } from "../lib/journeyApi";
import { createProgressQueue } from "../lib/progressQueue";
import NextComics from "../components/NextComics";
import VerticalReader from "../components/VerticalReader";
import {
  loadReaderPreferences,
  saveReaderPreferences,
} from "../lib/readerPreferences";
import {
  getSpread,
  nextSpread,
  previousSpread,
  swipeAction,
  tapAction,
  visualOrder,
} from "../lib/readerLayout";
import {
  inspectPage,
  resolveSpread,
  type PageDimensions,
} from "../lib/readerDimensions";
import type { ReaderEntry } from "../lib/api";
import { resolveReaderEntry } from "../lib/readerEntry";

import "../style.css";

/**
 * Reader-local book title and total page count.
 */
type Book = {
  name: string;
  pages: number;
};

const SAVE_FAILED = "Unable to save progress. Please retry.";

/**
 * Coordinates image retrieval, fixed and adaptive spreads, vertical mode, navigation, progress persistence and fullscreen controls.
 * @param props - Book identifier and return callback.
 */
export default function ReaderPage({
  bookId,
  onBack,
  entry,
  onOpen,
}: {
  bookId: string;
  onBack: () => void;
  entry?: ReaderEntry;
  onOpen?: (book: import("../lib/api").Book) => void;
}) {
  const [book, setBook] = useState<Book | null>(null);
  const [page, setPage] = useState(1);
  const [sliderPage, setSliderPage] = useState<number | null>(null);

  /**
   * Clears adaptive navigation history and commits the slider preview.
   * @param target - Requested page.
   */
  function commitSlider(target: number) {
    spreadHistory.current.clear();
    setSliderPage(null);
    navigate(target);
  }
  const [image, setImage] = useState<{
    key: string;
    pages: { page: number; url: string }[];
  }>({ key: "", pages: [] });

  const [loadedPages, setLoadedPages] = useState<number[]>([]);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);

  /**
   * Reports pages that could not be shown and forgets their images, so that another attempt loads them again.
   */
  function failPages(numbers: number[], message: string) {
    for (const number of numbers) {
      const url = cache.current.get(number);
      if (url) URL.revokeObjectURL(url);
      cache.current.delete(number);
    }

    setImage({ key: "", pages: [] });
    setError(message);
  }
  const [preferences, setPreferences] = useState(loadReaderPreferences);
  const [settingsOpen, setSettingsOpen] = useState(false);
  // The next comic opens in fullscreen again.
  const [fullscreen, setFullscreen] = useState(() => !!document.fullscreenElement);
  const [immersive, setImmersive] = useState(false);

  useEffect(() => {
    /**
     * Synchronizes fullscreen and immersive state with the browser fullscreen element.
     */
    function syncFullscreen() {
      const active = !!document.fullscreenElement;
      setFullscreen(active);
      setImmersive(false);
    }

    document.addEventListener("fullscreenchange", syncFullscreen);

    return () => {
      document.removeEventListener("fullscreenchange", syncFullscreen);
    };
  }, []);

  useEffect(() => {
    if (!fullscreen || settingsOpen) return;

    if (immersive) {
      /**
       * Shows the controls for a moving mouse; fingers tap the middle instead.
       */
      function revealControls(event: PointerEvent) {
        if (event.pointerType === "mouse") setImmersive(false);
      }

      window.addEventListener("pointermove", revealControls);

      return () => window.removeEventListener("pointermove", revealControls);
    }

    let timer: number;

    /**
     * Hides the controls three seconds after they were last used.
     */
    function hideLater() {
      window.clearTimeout(timer);

      timer = window.setTimeout(() => {
        setImmersive(true);
      }, 3000);
    }

    hideLater();

    window.addEventListener("pointermove", hideLater);
    window.addEventListener("pointerdown", hideLater);

    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("pointermove", hideLater);
      window.removeEventListener("pointerdown", hideLater);
    };
  }, [fullscreen, settingsOpen, immersive]);

  // The choice of the next comic, shown after the last page.
  const [ended, setEnded] = useState(false);
  // A reading order has its own buttons for the next issue.
  const canEnd = Boolean(onOpen) && !entry?.journey;

  const vertical = preferences.layout === "vertical";
  const [verticalStart, setVerticalStart] = useState<number | null>(null);
  const [verticalNavigation, setVerticalNavigation] = useState<{
    page: number;
    sequence: number;
  } | null>(null);

  const zoom = preferences.zoom;
  const fit = preferences.fit;

  useEffect(() => {
    saveReaderPreferences(preferences);
  }, [preferences]);
  const [milliseconds, setMilliseconds] = useState(0);
  const [cached, setCached] = useState(false);


  const cache = useRef(new Map<number, string>());
  const dimensions = useRef(new Map<number, PageDimensions>());
  const [, setDimensionVersion] = useState(0);
  const spreadHistory = useRef(new Map<number, number>());

  const adaptive =
    preferences.layout === "double" &&
    preferences.landscapeDetection;

  const spread = book
    ? adaptive
      ? resolveSpread(
          page,
          book.pages,
          dimensions.current,
          preferences.coverFirst
        )
      : getSpread(page, book.pages, preferences)
    : [];

  const dimensionsReady = !adaptive || (
    dimensions.current.has(page) &&
    (
      page >= (book?.pages || 0) ||
      (preferences.coverFirst && page === 1) ||
      dimensions.current.has(page + 1)
    )
  );

  const spreadKey = spread.join("-");
  const lastPage = spread[spread.length - 1] || page;
  const firstPage = spread[0] || page;

  const [slowTransition, setSlowTransition] = useState(false);

  useEffect(() => {
    setSlowTransition(false);

    if (vertical || !image.pages.length ||
        (dimensionsReady && image.key === spreadKey)) return;

    const timer = window.setTimeout(() => {
      setSlowTransition(true);
    }, 250);

    return () => window.clearTimeout(timer);
  }, [vertical, image.key, spreadKey, dimensionsReady, page]);

  useEffect(() => {
    const controller = new AbortController();

    Promise.all([
      getBook(bookId, controller.signal),
      getProgress(bookId, controller.signal),
    ])
      .then(([data, progress]) => {
        if (controller.signal.aborted) return;

        const initialPage = resolveReaderEntry(
          data, progress, entry,
        );

        setPage(initialPage);

        if (entry) {
          setVerticalStart(initialPage);
        }

        setBook({
          name: data.title,
          pages: data.pageCount,
        });
      })
      .catch(e => {
        if (!controller.signal.aborted) {
          setError(e.message);
        }
      });

    const pages = cache.current;

    return () => {
      controller.abort();
      pages.forEach(url => URL.revokeObjectURL(url));
      pages.clear();
    };
  }, []);

  const [saveStatus, setSaveStatus] = useState("");
  const [displayedPage, setDisplayedPage] = useState(0);
  const displayedStart = useRef(0);
  const readingSession = useRef(sessionEpoch());

  // The reader is mounted anew for every book and place in a reading order.
  const [queueProgress] = useState(() => createProgressQueue(async (target, completed) => {
    if (readingSession.current !== sessionEpoch()) return;
    await saveProgress(bookId, target, entry?.journey ? false : completed);
    const journey = entry?.journey;
    if (journey && target >= journey.start && (journey.end === null || target <= journey.end)) {
      await saveJourneyResume(journey.id,journey.stepId,bookId,target,entry!.sourceModified,entry!.sourceSize);
    }
  }));

  useEffect(() => {
    if (vertical || !book || !dimensionsReady || displayedPage !== lastPage || image.key !== spreadKey || !spread.every(p => loadedPages.includes(p))) return;

    setSaveStatus("Saving...");

    const timer = window.setTimeout(() => {
      queueProgress(firstPage, lastPage === book.pages)
        .then(() => setSaveStatus("Progress saved"))
        .catch(() => setSaveStatus("Progress not saved"));
    }, 500);

    return () => window.clearTimeout(timer);
  }, [book, spreadKey, displayedPage, loadedPages, image.key, dimensionsReady, vertical]);

  useEffect(() => {
    if (!vertical || !book || displayedPage < 1) return;

    const timer = window.setTimeout(() => {
      setSaveStatus("Saving...");

      queueProgress(displayedPage, displayedPage === book.pages)
        .then(() => setSaveStatus("Progress saved"))
        .catch(() => setSaveStatus("Progress not saved"));
    }, 500);

    return () => window.clearTimeout(timer);
  }, [vertical, book, displayedPage]);

  /**
   * Saves the displayed page before the comic is left; past the last page it is finished.
   * @returns Whether the comic can be left.
   */
  async function flushProgress() {
    if (!book || (displayedPage < 1 && !ended)) return true;

    try {
      await queueProgress(
        ended ? firstPage : displayedStart.current || displayedPage,
        ended || displayedPage === book.pages
      );
      return true;
    } catch {
      setSaveStatus(SAVE_FAILED);
      return false;
    }
  }

  /**
   * Flushes displayed reading progress when applicable and exits fullscreen before returning to the library.
   */
  async function returnToLibrary() {
    if (!await flushProgress()) return;

    setImmersive(false);
    setSettingsOpen(false);

    if (document.fullscreenElement) {
      await document.exitFullscreen().catch(console.error);
    }

    onBack();
  }

  useEffect(() => {
    if (
      !vertical && dimensionsReady && image.key === spreadKey &&
      spread.length > 0 &&
      spread.every(p => loadedPages.includes(p))
    ) {
      displayedStart.current = firstPage;
      setDisplayedPage(lastPage);
    }
  }, [image.key, spreadKey, loadedPages, lastPage, dimensionsReady, vertical]);

  /**
   * Advances through the current fixed or adaptive spread, remembering adaptive transitions.
   */
  function navigateForward() {
    if (!book || ended) return;

    if (dimensionsReady && lastPage >= book.pages) {
      setEnded(canEnd);
      return;
    }

    if (vertical) {
      navigate(page + 1);
      return;
    }
    if (adaptive) {
      if (!dimensionsReady) return;

      const next = lastPage + 1;

      if (next <= book.pages) {
        spreadHistory.current.set(next, firstPage);
        navigate(next);
      }

      return;
    }

    navigate(nextSpread(page, book.pages, preferences));
  }

  /**
   * Moves to the previous spread, using recorded adaptive transitions when available.
   */
  function navigateBackward() {
    if (!book) return;

    if (ended) {
      setEnded(false);
      return;
    }

    if (vertical) {
      navigate(page - 1);
      return;
    }
    if (adaptive) {
      const previous = spreadHistory.current.get(firstPage);
      if (previous !== undefined) {
        navigate(previous);
        return;
      }

      const last = firstPage - 1;

      if (last <= 1) {
        navigate(1);
        return;
      }

      const candidate = last - 1;

      const pair = resolveSpread(
        candidate,
        book.pages,
        dimensions.current,
        preferences.coverFirst
      );

      const target = pair.includes(last)
        ? candidate
        : last;

      spreadHistory.current.set(firstPage, target);
      navigate(target);
      return;
    }

    navigate(previousSpread(page, book.pages, preferences));
  }

  /**
   * Changes the active page within book boundaries and updates the vertical start when needed.
   * @param next - Requested page.
   */
  function navigate(next: number) {
    if (!book) return;
    const target = Math.max(1, Math.min(book.pages, next));
    setPage(target);

    if (vertical) {
      setVerticalNavigation(previous => ({
        page: target,
        sequence: (previous?.sequence ?? 0) + 1,
      }));
    }
  }

  useEffect(() => {
    if (!book || vertical) return;

    const controller = new AbortController();
    const signal = controller.signal;
    const start = performance.now();

    setError("");

    const wanted = [
      ...new Set([
        ...spread,
        lastPage + 1,
        lastPage + 2,
        lastPage + 3,
        lastPage + 4,
        firstPage - 1,
        firstPage - 2,
      ])
    ].filter(p => p >= 1 && p <= book.pages);

    const displayedURLs = new Set(image.pages.map(item => item.url));

    for (const [key, url] of cache.current) {
      if (!wanted.includes(key) && !displayedURLs.has(url)) {
        URL.revokeObjectURL(url);
        cache.current.delete(key);
      }
    }

    /**
     * Fetches a page image or reuses its cached object URL and records dimensions when applicable.
     * @param target - One-based page.
     */
    async function load(target: number) {
      const existing = cache.current.get(target);

      if (existing) {
        if (adaptive && !dimensions.current.has(target)) {
          const size = await inspectPage(existing);

          if (!signal.aborted) {
            dimensions.current.set(target, size);
            setDimensionVersion(v => v + 1);
          }
        }

        return existing;
      }

      const response = await authFetch(pageUrl(bookId, target), { signal });

      if (!response.ok) {
        throw new Error(`Unable to load page ${target}`);
      }

      const blob = await response.blob();

      if (signal.aborted) {
        throw new Error("Cancelled");
      }

      const url = URL.createObjectURL(blob);
      cache.current.set(target, url);

      if (adaptive && !dimensions.current.has(target)) {
        const size = await inspectPage(url);

        if (!signal.aborted) {
          dimensions.current.set(target, size);
          setDimensionVersion(v => v + 1);
        }
      }

      return url;
    }

    /**
     * Prepares nearby page images using concurrent workers and the current effect cancellation signal.
     */
    async function prepare() {
      try {
        const hit = spread.every(p => cache.current.has(p));

        const images = await Promise.all(
          spread.map(async p => ({
            page: p,
            url: await load(p),
          }))
        );

        if (signal.aborted) return;

        if (dimensionsReady) {
          const decoded = images.map(item => {
            const next = new Image();
            next.src = item.url;
            return next;
          });

          await Promise.all(decoded.map((next, index) => next.decode().catch(() => {
            throw new Error(`Unable to display page ${images[index].page}`);
          })));

          if (signal.aborted || readingSession.current !== sessionEpoch()) {
            return;
          }

          if (image.key !== spreadKey) {
            setLoadedPages([]);
          }

          setImage({ key: spreadKey, pages: images });
          setCached(hit);
          setMilliseconds(performance.now() - start);
        }

        const queue = wanted.filter(p => !spread.includes(p));

        /**
         * Consumes pending prefetch targets until exhausted or cancelled.
         */
        async function worker() {
          while (!signal.aborted && queue.length) {
            const next = queue.shift()!;

            try {
              await load(next);
            } catch {
              // A failed prefetch must not interrupt reading.
            }
          }
        }

        await Promise.all([worker(), worker()]);
      } catch (e) {
        if (!signal.aborted) {
          failPages(spread, e instanceof Error ? e.message : String(e));
        }
      }
    }

    void prepare();

    return () => controller.abort();
  }, [book, page, spreadKey, adaptive, dimensionsReady, vertical, attempt]);

  useEffect(() => {
    if (!book || vertical || image.key !== spreadKey || !dimensionsReady) return;

    const retained = new Set([
      ...spread,
      lastPage + 1,
      lastPage + 2,
      lastPage + 3,
      lastPage + 4,
      firstPage - 1,
      firstPage - 2,
    ]);

    for (const [number, url] of cache.current) {
      if (!retained.has(number)) {
        URL.revokeObjectURL(url);
        cache.current.delete(number);
      }
    }
  }, [image, book, spreadKey, dimensionsReady, vertical]);

  useEffect(() => {
    /**
     * Handles reader keyboard navigation and fullscreen controls while respecting focused form fields.
     * @param e - Keyboard event.
     */
    function onKey(e: KeyboardEvent) {
      if (
        e.target instanceof HTMLInputElement ||
        e.target instanceof HTMLSelectElement
      ) return;

      if (e.key === "Escape") {
        setEnded(false);
        setSettingsOpen(false);
        setImmersive(false);
        return;
      }



      if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
        e.preventDefault();
      }

      const direction = preferences.direction === "rtl" ? -1 : 1;

      if (e.key === "ArrowRight") direction === 1 ? navigateForward() : navigateBackward();
      if (e.key === "ArrowLeft") direction === 1 ? navigateBackward() : navigateForward();
      if (e.key.toLowerCase() === "f") toggleFullscreen();
      if (e.key.toLowerCase() === "h") {
        setImmersive(value => !value);
      }
    }

    window.addEventListener("keydown", onKey);

    return () => window.removeEventListener("keydown", onKey);
  }, [book, page, preferences, settingsOpen, spreadKey, dimensionsReady, ended]);

  /**
   * Turns the page or toggles the controls while reading without distraction.
   */
  function onTap(event: React.MouseEvent<HTMLElement>) {
    if (!(fullscreen || immersive) || settingsOpen) return;
    // Buttons inside the page, such as "Retry page", keep their function.
    if (event.target instanceof Element && event.target.closest("button")) return;

    const area = event.currentTarget.getBoundingClientRect();
    const action = tapAction((event.clientX - area.left) / area.width, preferences);

    if (action === "controls") setImmersive(value => !value);
    else if (action === "forward") navigateForward();
    else navigateBackward();
  }

  const swipe = useRef<{ x: number; y: number; time: number } | null>(null);

  /**
   * Remembers where one finger starts, unless its movement scrolls or shifts an enlarged page.
   */
  function onTouchStart(event: React.TouchEvent<HTMLElement>) {
    const area = event.currentTarget;
    const { clientX: x, clientY: y } = event.touches[0];

    swipe.current =
      event.touches.length > 1 || vertical || settingsOpen ||
      area.scrollWidth > area.clientWidth + 2 ||
      (window.visualViewport?.scale ?? 1) > 1.01
        ? null
        : { x, y, time: performance.now() };
  }

  /**
   * Turns the page after a swipe. A tap is left to the click that follows it.
   */
  function onTouchEnd(event: React.TouchEvent<HTMLElement>) {
    const start = swipe.current;
    swipe.current = null;
    if (!start) return;

    const { clientX, clientY } = event.changedTouches[0];
    const action = swipeAction(
      clientX - start.x, clientY - start.y, performance.now() - start.time, preferences
    );
    if (!action) return;

    event.preventDefault();
    if (action === "forward") navigateForward();
    else navigateBackward();
  }

  /**
   * Requests fullscreen for the application container or exits existing fullscreen.
   */
  function toggleFullscreen() {
    if (document.fullscreenElement) {
      void document.exitFullscreen();
    } else {
      void document.documentElement.requestFullscreen();
    }
  }

  return (
    <div className={`app ${immersive && !settingsOpen ? "reader-immersive" : ""}`}>
      {entry?.journey && onOpen && <JourneyReaderBar context={entry.journey} displayedPage={displayedPage} onOpen={onOpen} beforeSwitch={async () => {if (displayedPage > 0) await queueProgress(displayedStart.current || displayedPage, false);}} />}
      <header>
        <div className="reader-navigation">
          <button
            type="button"
            className="reader-back"
            onClick={returnToLibrary}
            aria-label="Back to library"
            title="Back to library"
          >
            <svg
              width="20"
              height="20"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.8"
              strokeLinecap="round"
              strokeLinejoin="round"
              aria-hidden="true"
            >
              <path d="M19 12H5M12 19L5 12L12 5" />
            </svg>
          </button>

          <button
            type="button"
            className="reader-brand"
            onClick={returnToLibrary}
            aria-label="Return to library"
          >
            <HermesLogo compact />
          </button>
        </div>

        <div className="book-title">
          {book?.name.replace(/\.(cbz|cbr|pdf)$/i, "") || "Connecting..."}
        </div>

        <button
          onClick={() => setSettingsOpen(open => !open)}
          aria-expanded={settingsOpen}
          title="Reader settings"
        >
          &#9881; Settings
        </button>

        <button
          onClick={() => setImmersive(value => !value)}
          title="Hide controls (H)"
        >
          Hide UI
        </button>

        <button onClick={toggleFullscreen}>
          {fullscreen ? "Exit fullscreen" : "Fullscreen"}
        </button>
      </header>

      {settingsOpen && (
        <ReaderSettings
          preferences={preferences}
          onChange={next => {
            if (
              next.layout !== preferences.layout ||
              next.coverFirst !== preferences.coverFirst ||
              next.landscapeDetection !== preferences.landscapeDetection
            ) {
              spreadHistory.current.clear();
              setPage(firstPage);
              setVerticalStart(firstPage);
              setVerticalNavigation(null);
            }

            setPreferences(next);
          }}
          onClose={() => setSettingsOpen(false)}
        />
      )}

      <main
        className={`reader ${vertical ? "reader-vertical" : ""}`}
        onClick={onTap}
        onTouchStart={onTouchStart}
        onTouchEnd={onTouchEnd}
        onTouchCancel={() => { swipe.current = null; }}
      >
        {error ? (
          <div className="loading" role="alert">
            <p>{error}</p>
            {book && (
              <button
                type="button"
                onClick={() => {
                  setError("");
                  setAttempt(count => count + 1);
                }}
              >
                Retry page
              </button>
            )}
          </div>
        ) : vertical && book ? (
          <VerticalReader
            key={bookId}
            bookId={bookId}
            totalPages={book.pages}
            initialPage={verticalStart ?? page}
            navigation={verticalNavigation}
            zoom={zoom}
            onPageChange={visible => {
              setPage(visible);
              displayedStart.current = visible;
              setDisplayedPage(visible);
            }}
          >
            {canEnd && (
              <div className="vertical-end">
                <button type="button" onClick={() => setEnded(true)}>Choose the next comic</button>
              </div>
            )}
          </VerticalReader>
        ) : !image.pages.length ? (
          <div className="loading">Loading page {page}...</div>
        ) : (
          <div
            className={`reader-spread spread-${fit}`}
            style={{
              width: fit === "width" ? `${zoom}%` : undefined,
              height: fit === "height" ? `${zoom}cqh` : undefined,
            }}
          >
            {visualOrder(image.pages.map(item => item.page), preferences).map(number => {
              const item = image.pages.find(p => p.page === number);

              if (!item) return null;

              return (
                <img
                  key={`${image.key}-${number}`}
                  src={item.url}
                  alt={`Page ${number}`}
                  className="spread-image"
                  onLoad={() => {
                    setLoadedPages(old =>
                      old.includes(number) ? old : [...old, number]
                    );
                  }}
                  onError={() => failPages([number], `Unable to display page ${number}`)}
                />
              );
            })}
          </div>
        )}
      </main>

      {ended && book && onOpen && (
        <NextComics
          bookId={bookId}
          title={book.name}
          error={saveStatus === SAVE_FAILED ? saveStatus : ""}
          onOpen={async next => {
            if (await flushProgress()) onOpen(next);
          }}
          onStay={() => setEnded(false)}
          onLeave={returnToLibrary}
          onTouchStart={onTouchStart}
          onTouchEnd={onTouchEnd}
        />
      )}

      <footer>
        <div className="controls">
          <button onClick={navigateBackward}
            disabled={firstPage <= 1}>Previous</button>

          <span>{sliderPage ?? spread.join("-")} / {book?.pages || 0}</span>

          <button onClick={navigateForward}
            disabled={!book || !dimensionsReady || (!canEnd && lastPage >= book.pages)}>Next</button>

          <button onClick={() => setPreferences(p => ({ ...p, zoom: Math.max(50, p.zoom - 25) }))}>
            -
          </button>

          <span>{zoom}%</span>

          <button onClick={() => setPreferences(p => ({ ...p, zoom: Math.min(300, p.zoom + 25) }))}>
            +
          </button>

          <button onClick={() => setPreferences(p => ({ ...p, fit: p.fit === "height" ? "width" : "height" }))}>
            {fit === "height" ? "Fit height" : "Fit width"}
          </button>
        </div>

        <input
          type="range"
          min={1}
          max={book?.pages || 1}
          value={sliderPage ?? page}
          onChange={e => setSliderPage(Number(e.target.value))}
          onPointerUp={e => commitSlider(Number(e.currentTarget.value))}
          onPointerCancel={() => setSliderPage(null)}
          onKeyUp={e => commitSlider(Number(e.currentTarget.value))}
          onBlur={e => {
            if (sliderPage !== null) {
              commitSlider(Number(e.currentTarget.value));
            }
          }}
        />

        <div className="status">
          <span className="dot" />
          {slowTransition
            ? `Loading page ${page}...`
            : cached ? "Cache hit" : "Direct streaming"}
          {" | "}
          {milliseconds.toFixed(2)} ms image data ready | {saveStatus}
        </div>
      </footer>
    </div>
  );
}
