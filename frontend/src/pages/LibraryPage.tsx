import { isAdministrator } from "../lib/authSession";
import { TIMELINE_FOCUS_EVENT, TIMELINE_SERIES_EVENT } from "../lib/timelineFocus";
import {
  Activity as UniverseActivity,
  useState as useUniverseState,
  type ReactNode as UniverseReactNode,
} from "react";

import { lazy, Suspense, useEffect, useRef, useState } from "react";
import BookCard from "../components/BookCard";
import VersionsDialog from "../components/VersionsDialog";
import HermesLogo from "../components/HermesLogo";
import ContinueReading from "../components/ContinueReading";
import ReadNext from "../components/ReadNext";
import RecentlyAdded from "../components/RecentlyAdded";
import LibrarySidebar from "../components/LibrarySidebar";
import SidebarAccount from "../components/SidebarAccount";
import DuplicatesPage from "./DuplicatesPage";
import MissingPage from "./MissingPage";
import SettingsPage from "./SettingsPage";
import SeriesPage from "./SeriesPage";
import SeriesDetailPage from "./SeriesDetailPage";
import {
  loadTheme,
  saveTheme,
  type ThemeId,
} from "../lib/themes";
import { version } from "../../package.json";
import { useLibraryScans } from "../lib/useLibraryScans";
import { Book, getBooks, getImports, getLibraries, type Library } from "../lib/api";

/**
 * Callbacks for opening books and changing progress, plus a refresh key.
 */
type Props = {
  onOpen: (book: Book) => void;
  refreshKey: number;
  onProgressChange: () => void;
};

/**
 * Number of books requested per library page.
 */
const PAGE_SIZE = 48;

/** Loads Reading Universe only when its navigation view is opened. */
const ReadingUniversePage = lazy(() => import("./ReadingUniversePage"));

/**
 * Maximum number of cached library queries.
 */
const MAX_CACHED_QUERIES = 24;

/**
 * Cached book metadata and pagination information.
 */
type CachedLibraryPage = {
  formats: string[];
  languages: string[];
  books: Book[];
  total: number;
};

/**
 * Creates a unique cache key for a library query.
 */
function libraryCacheKey(
  libraryId: string,
  search: string,
  format: string,
  language: string,
  status: string,
  openOriginals: boolean,
  favourites: boolean,
  withoutSeries: boolean,
  page: number
): string {
  return JSON.stringify([
    libraryId, search, format, language, status, openOriginals, favourites, withoutSeries, page
  ]);
}

/**
 * Coordinates home, full library and reading-history views, persisted navigation, debounced search, filters and pagination.
 * @param props - Parent callbacks and refresh trigger.
 */
export default function LibraryPage({ onOpen: openBook, refreshKey, onProgressChange }: Props) {
  const [stack, setStack] = useState<Book | null>(null);

  // A stack asks for the version, unless the entry names one.
  const onOpen = (book: Book) =>
    (book.versions ?? 1) > 1 && !book.readerEntry ? setStack(book) : openBook(book);

  const [books, setBooks] = useState<Book[]>([]);
  const [availableFormats, setAvailableFormats] = useState<string[]>([]);
  const [availableLanguages, setAvailableLanguages] = useState<string[]>([]);
  const bookCache = useRef(
    new Map<string, CachedLibraryPage>()
  );
  const previousSearch = useRef("");
  const [theme, setTheme] = useState<ThemeId>(loadTheme);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [navHidden, setNavHidden] = useState(() => localStorage.getItem("hermes.navigation.hidden") === "true");
  const [accountNavigation, setAccountNavigation] = useState(0);
  const mobileMenuRef = useRef<HTMLButtonElement>(null);
  const sidebarRef = useRef<HTMLElement>(null);
  const [libraries, setLibraries] = useState<Library[]>([]);
  const [librariesLoading, setLibrariesLoading] = useState(true);
  const [librariesError, setLibrariesError] = useState("");
  const [librariesRefreshKey, setLibrariesRefreshKey] = useState(0);
  const [selectedLibraryId, setSelectedLibraryId] = useState(() => {
    if (sessionStorage.getItem("hermes.library.view") !== "library") {
      return "";
    }

    return sessionStorage.getItem("hermes.library.selectedId") || "";
  });
  const [selectedSeriesId, setSelectedSeriesId] = useState(() => {
    if (sessionStorage.getItem("hermes.library.view") !== "series") {
      return "";
    }

    return sessionStorage.getItem("hermes.series.selectedId") || "";
  });
  const seriesScrollPosition = useRef(0);
  // A series opened from the timeline leads back to the same place there.
  const [fromTimeline, setFromTimeline] = useState(false);
  const timelineScroll = useRef<number | null>(null);
  const [total, setTotal] = useState(0);
  const [search, setSearch] = useState(() => sessionStorage.getItem("hermes.library.search") || "");
  const [format, setFormat] = useState(() => sessionStorage.getItem("hermes.library.format") || "");
  const [language, setLanguage] = useState(() => sessionStorage.getItem("hermes.library.language") || "");
  const [status, setStatus] = useState(() => sessionStorage.getItem("hermes.library.status") || "");
  const [openOriginals, setOpenOriginals] = useState(() => sessionStorage.getItem("hermes.library.originals") === "open");
  const [favourites, setFavourites] = useState(() => sessionStorage.getItem("hermes.library.favourites") === "only");
  const [withoutSeries, setWithoutSeries] = useState(() => sessionStorage.getItem("hermes.library.withoutSeries") === "only");
  const [withoutSeriesCount, setWithoutSeriesCount] = useState(0);
  const [openOriginalsCount, setOpenOriginalsCount] = useState(0);
  const [importCount, setImportCount] = useState(0);
  const [view, setView] = useState<"home" | "library" | "reading" | "settings" | "series" | "missing" | "duplicates" | "universe">(() => {
    const saved = sessionStorage.getItem("hermes.library.view");

    return saved === "library" || saved === "reading" || saved === "settings" || saved === "series" || saved === "missing" || saved === "duplicates" || saved === "universe" ? saved
      : "home";
  });
  const [page, setPage] = useState(() => Math.max(0, parseInt(sessionStorage.getItem("hermes.library.page") || "0", 10) || 0));
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Preserve active scans and results across application views.
  const scans = useLibraryScans(() => {
    setLibrariesRefreshKey(key => key + 1);
    onProgressChange();
  });

  useEffect(() => {
    localStorage.setItem("hermes.navigation.hidden", String(navHidden));
  }, [navHidden]);

  /**
   * Closes mobile navigation and restores focus to its trigger.
   */
  function closeMobileNav() {
    setMobileNavOpen(false);
    mobileMenuRef.current?.focus();
  }

  // Manage keyboard navigation while the mobile drawer is open.
  useEffect(() => {
    if (!mobileNavOpen) return;

    const sidebar = sidebarRef.current;
    const media = window.matchMedia("(max-width: 750px)");

    sidebar?.querySelector<HTMLElement>("button")?.focus();

    /**
     * Handles Escape and keeps keyboard focus inside the drawer.
     */
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.preventDefault();
        closeMobileNav();
        return;
      }

      if (event.key !== "Tab" || !sidebar) return;

      const elements = Array.from(
        sidebar.querySelectorAll<HTMLElement>(
          'button:not(:disabled), a[href], [tabindex="0"]'
        )
      ).filter(element => element.getClientRects().length > 0);

      const first = elements[0];
      const last = elements[elements.length - 1];

      if (!first || !last) return;

      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }

    /**
     * Resets mobile navigation when returning to desktop sizing.
     */
    function handleResize() {
      if (!media.matches) {
        setMobileNavOpen(false);
      }
    }

    document.addEventListener("keydown", handleKeyDown);
    media.addEventListener("change", handleResize);

    return () => {
      document.removeEventListener("keydown", handleKeyDown);
      media.removeEventListener("change", handleResize);
    };
  }, [mobileNavOpen]);

  // Refresh registered libraries independently of book requests.
  useEffect(() => {
    const controller = new AbortController();

    setLibrariesLoading(libraries.length === 0);
    setLibrariesError("");

    getLibraries(controller.signal)
      .then(result => {
        if (!controller.signal.aborted) {
          setLibraries(result);
        }
      })
      .catch(error => {
        if (!controller.signal.aborted) {
          setLibrariesError(String(error));
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLibrariesLoading(false);
        }
      });

    return () => controller.abort();
  }, [librariesRefreshKey, refreshKey]);

  // New comics that are already in the library wait for a decision.
  const atHome = view === "home";

  useEffect(() => {
    if (!isAdministrator()) return;

    const controller = new AbortController();

    getImports(controller.signal)
      .then(comics => setImportCount(comics.length))
      .catch(() => {
        // The page for duplicates shows errors.
      });

    return () => controller.abort();
  }, [atHome, refreshKey, librariesRefreshKey]);

  // Retain cached pages during refresh. Fresh responses
  // replace cached results without unmounting visible cards.

  // Fetch books only while browsing a collection.
  // Cancel obsolete requests when navigation or filters change.
  useEffect(() => {
    if (view !== "library") {
      return;
    }

    const controller = new AbortController();

    const key = libraryCacheKey(
      selectedLibraryId, search, format, language, status, openOriginals, favourites, withoutSeries, page
    );

    const cached = bookCache.current.get(key);
    const searchChanged = previousSearch.current !== search;
    previousSearch.current = search;

    setError("");

    if (cached) {
      setBooks(cached.books);
      setAvailableFormats(cached.formats);
      setAvailableLanguages(cached.languages);
      setTotal(cached.total);
      setLoading(false);
    }

    const timer = window.setTimeout(async () => {
      try {
        const result = await getBooks(
          search,
          format,
          PAGE_SIZE,
          page * PAGE_SIZE,
          controller.signal,
          status,
          selectedLibraryId,
          language,
          openOriginals ? "open" : "",
          favourites,
          withoutSeries
        );

        if (controller.signal.aborted) return;

        // Return to the last available page if the collection
        // has become smaller since the previous request.
        const lastPage = Math.max(
          0,
          Math.ceil(result.total / PAGE_SIZE) - 1
        );

        if (page > lastPage) {
          setPage(lastPage);
          return;
        }

        bookCache.current.delete(key);
        bookCache.current.set(key, {
          books: result.books,
          total: result.total,
          formats: result.formats ?? [],
          languages: result.languages ?? [],
        });

        // Evict older queries to keep cache memory bounded.
        if (bookCache.current.size > MAX_CACHED_QUERIES) {
          const oldest = bookCache.current.keys().next().value;

          if (oldest !== undefined) {
            bookCache.current.delete(oldest);
          }
        }

        setOpenOriginalsCount(result.openOriginals ?? 0);
        setWithoutSeriesCount(result.withoutSeries ?? 0);
        setAvailableFormats(result.formats ?? []);
        setAvailableLanguages(result.languages ?? []);

        if (language && result.languages && !result.languages.includes(language)) {
          setLanguage("");
          setPage(0);
          return;
        }

        if (format && result.formats && !result.formats.includes(format)) {
          setFormat("");
          setPage(0);
          return;
        }

        setBooks(result.books);
        setTotal(result.total);
        setLoading(false);
      } catch (e) {
        if (!controller.signal.aborted) {
          setError(String(e));
          setLoading(false);
        }
      }
    }, searchChanged && search !== "" ? 200 : 0);

    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [view, search, format, language, page, refreshKey, status, openOriginals, favourites, withoutSeries, selectedLibraryId, librariesRefreshKey]);

  useEffect(() => {
    sessionStorage.setItem("hermes.library.view", view);
    sessionStorage.setItem(
      "hermes.series.selectedId",
      view === "series" ? selectedSeriesId : ""
    );
    sessionStorage.setItem("hermes.library.selectedId", selectedLibraryId);
    sessionStorage.setItem("hermes.library.search", search);
    sessionStorage.setItem("hermes.library.format", format);
    sessionStorage.setItem("hermes.library.language", language);
    sessionStorage.setItem("hermes.library.status", status);
    sessionStorage.setItem("hermes.library.originals", openOriginals ? "open" : "");
    sessionStorage.setItem("hermes.library.favourites", favourites ? "only" : "");
    sessionStorage.setItem("hermes.library.withoutSeries", withoutSeries ? "only" : "");
    sessionStorage.setItem("hermes.library.page", String(page));
  }, [view, search, format, language, status, openOriginals, favourites, withoutSeries, page, selectedLibraryId, selectedSeriesId]);

  /**
   * Returns to the home dashboard and resets library navigation filters.
   */
  function goHome() {
    setMobileNavOpen(false);
    setSelectedLibraryId("");
    setView("home");
    setSearch("");
    setFormat("");
    setLanguage("");
    setStatus("");
    setOpenOriginals(false);
    setFavourites(false);
    setWithoutSeries(false);
    setPage(0);
    window.scrollTo(0, 0);
  }

  /**
   * Opens a registered collection or the global book list.
   * Resets pagination and filters to avoid stale collection results.
   *
   * @param libraryId - Collection ID or empty string for all books.
   */
  function selectLibrary(libraryId: string) {
    setMobileNavOpen(false);
    setSelectedLibraryId(libraryId);
    setView("library");
    setSearch("");
    setFormat("");
    setLanguage("");
    setStatus("");
    setOpenOriginals(false);
    setFavourites(false);
    setWithoutSeries(false);
    setPage(0);

    const cached = bookCache.current.get(
      libraryCacheKey(libraryId, "", "", "", "", false, false, false, 0)
    );

    setBooks(cached?.books ?? []);
    setAvailableFormats(cached?.formats ?? []);
    setAvailableLanguages(cached?.languages ?? []);
    setTotal(cached?.total ?? 0);
    setError("");
    setLoading(!cached);
    window.scrollTo(0, 0);
  }

  /**
   * Opens global reading history without a collection selection.
   */
  function goReading() {
    setMobileNavOpen(false);
    setSelectedLibraryId("");
    setView("reading");
    window.scrollTo(0, 0);
  }

  /** Opens the comics that series and story arcs lack. */
  function goMissing() {
    setMobileNavOpen(false);
    setSelectedLibraryId("");
    setView("missing");
    window.scrollTo(0, 0);
  }

  /** Opens the comics that exist more than once. */
  function goDuplicates() {
    setMobileNavOpen(false);
    setSelectedLibraryId("");
    sessionStorage.setItem("hermes.duplicates.tab", "new");
    setView("duplicates");
    window.scrollTo(0, 0);
  }

  /**
   * Opens application settings without an active collection.
   */
  function goSettings() {
    setMobileNavOpen(false);
    setSelectedLibraryId("");
    setView("settings");
    window.scrollTo(0, 0);
  }

  /**
   * Refreshes registered collections after configuration changes.
   */
  function refreshLibraries() {
    setLibrariesRefreshKey(key => key + 1);
  }

  // Validate restored selections only after successful library discovery.
  useEffect(() => {
    if (
      librariesLoading ||
      librariesError ||
      !selectedLibraryId
    ) {
      return;
    }

    const exists = libraries.some(
      library => library.id === selectedLibraryId
    );

    if (!exists) {
      setSelectedLibraryId("");
      setPage(0);
      setBooks([]);
      setTotal(0);
      setLoading(true);
    }
  }, [libraries, librariesLoading, librariesError, selectedLibraryId]);

  /**
   * Applies an application theme immediately and persists
   * the selection for future browser sessions.
   *
   * @param nextTheme - Selected application theme.
   */
  function changeTheme(nextTheme: ThemeId) {
    setTheme(nextTheme);
    saveTheme(nextTheme);
  }

  /**
   * Opens series browsing from the main navigation.
   */
  function goSeries() {
    setMobileNavOpen(false);
    setSelectedLibraryId("");
    setSelectedSeriesId("");
    setFromTimeline(false);
    seriesScrollPosition.current = 0;
    setView("series");
    window.scrollTo(0, 0);
  }

  /**
   * Opens a series while preserving browsing scroll position.
   */
  function openSeries(id: string) {
    seriesScrollPosition.current = window.scrollY;
    setFromTimeline(false);
    setSelectedSeriesId(id);
    window.scrollTo(0, 0);
  }

  /**
   * Returns to the existing series collection or to the timeline.
   */
  function closeSeries() {
    setSelectedSeriesId("");
    if (fromTimeline) setView("universe");
  }

  // A comic of the timeline opens its series.
  useEffect(() => {
    function openFromTimeline(event: Event) {
      timelineScroll.current = window.scrollY;
      setSelectedLibraryId("");
      setSelectedSeriesId((event as CustomEvent<string>).detail);
      setFromTimeline(true);
      setView("series");
      window.scrollTo(0, 0);
    }

    window.addEventListener(TIMELINE_SERIES_EVENT, openFromTimeline);
    return () => window.removeEventListener(TIMELINE_SERIES_EVENT, openFromTimeline);
  }, []);

  useEffect(() => {
    if (view !== "universe" || timelineScroll.current === null) return;

    window.scrollTo(0, timelineScroll.current);
    timelineScroll.current = null;
  }, [view]);

  // Restore browsing position after the detail page closes.
  useEffect(() => {
    if (view === "series" && !selectedSeriesId) {
      window.scrollTo(0, seriesScrollPosition.current);
    }
  }, [view, selectedSeriesId]);

  /** Opens the Reading Universe without an active library filter. */
  function goUniverse() {
    setMobileNavOpen(false);
    setSelectedLibraryId("");
    setView("universe");
    window.scrollTo(0, 0);
  }

  // "Show in timeline" on a comic opens the reading universe.
  useEffect(() => {
    window.addEventListener(TIMELINE_FOCUS_EVENT, goUniverse);
    return () => window.removeEventListener(TIMELINE_FOCUS_EVENT, goUniverse);
  });

  const selectedLibrary = libraries.find(
    library => library.id === selectedLibraryId
  );

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <div className={navHidden ? "library-shell navigation-hidden" : "library-shell"} data-theme={theme}>
      {stack && (
        <VersionsDialog
          book={stack}
          onOpen={book => {
            setStack(null);
            openBook(book);
          }}
          onClose={() => setStack(null)}
          onChanged={onProgressChange}
        />
      )}

      <div
        className="mobile-library-toolbar"
        inert={mobileNavOpen}
      >
        <button
          ref={mobileMenuRef}
          type="button"
          className="mobile-menu-button"
          aria-label="Open navigation"
          aria-expanded={mobileNavOpen}
          aria-controls="hermes-sidebar"
          onClick={() => setMobileNavOpen(true)}
        >
          <span aria-hidden="true">&#9776;</span>
        </button>

        <button
          type="button"
          className="mobile-library-brand"
          onClick={goHome}
          aria-label="Hermes home"
        >
          <HermesLogo compact />
        </button>
      </div>

      <button
        type="button"
        className="navigation-toggle"
        aria-label={navHidden ? "Show navigation" : "Hide navigation"}
        title={navHidden ? "Show navigation" : "Hide navigation"}
        aria-expanded={!navHidden}
        aria-controls="hermes-sidebar"
        onClick={() => setNavHidden(hidden => !hidden)}
      >
        <span aria-hidden="true">{navHidden ? "\u2630" : "\u00ab"}</span>
      </button>

      {mobileNavOpen && (
        <div
          className="mobile-nav-overlay"
          aria-hidden="true"
          onClick={closeMobileNav}
        />
      )}

      <aside
        ref={sidebarRef}
        id="hermes-sidebar"
        className={
          mobileNavOpen
            ? "sidebar mobile-sidebar-open"
            : "sidebar"
        }
        aria-label="Library navigation"
        role={mobileNavOpen ? "dialog" : undefined}
        aria-modal={mobileNavOpen ? true : undefined}
      >
        <button
          type="button"
          className="mobile-nav-close"
          aria-label="Close navigation"
          onClick={closeMobileNav}
        >
          &#215;
        </button>
        <button
          type="button"
          className="library-brand"
          onClick={goHome}
          title="Go to home"
          aria-label="Hermes home"
        >
          <HermesLogo />
        </button>

        <div className="sidebar-label">LIBRARY</div>

        <button
          className={view === "home" ? "sidebar-active" : "sidebar-link"}
          onClick={goHome}
        >
          Home
        </button>

        <button
          className={
            view === "library" && !selectedLibraryId
              ? "sidebar-active"
              : "sidebar-link"
          }
          onClick={() => {
            setMobileNavOpen(false);
            if (view !== "library" || selectedLibraryId) {
              selectLibrary("");
            }
          }}
        >
          All books
        </button>

        <button
          type="button"
          className={view === "series" ? "sidebar-active" : "sidebar-link"}
          aria-current={view === "series" ? "page" : undefined}
          onClick={goSeries}
        >
          Series
        </button>

        <button
          type="button"
          className={view === "missing" ? "sidebar-active" : "sidebar-link"}
          aria-current={view === "missing" ? "page" : undefined}
          onClick={goMissing}
        >
          Missing issues
        </button>

        {isAdministrator() && (
          <button
            type="button"
            className={view === "duplicates" ? "sidebar-active" : "sidebar-link"}
            aria-current={view === "duplicates" ? "page" : undefined}
            onClick={goDuplicates}
          >
            Duplicates{importCount > 0 && <span className="sidebar-count">{importCount}</span>}
          </button>
        )}

        <button
          className={view === "reading" ? "sidebar-active" : "sidebar-link"}
          onClick={goReading}
        >
          Continue reading
        </button>

        <button
          type="button"
          className={view === "universe" ? "sidebar-active" : "sidebar-link"}
          aria-current={view === "universe" ? "page" : undefined}
          onClick={goUniverse}
        >
          Reading Universe
        </button>

        <LibrarySidebar
          libraries={libraries}
          selectedLibraryId={
            view === "library" ? selectedLibraryId : ""
          }
          loading={librariesLoading}
          error={librariesError}
          onSelect={id => {
            setMobileNavOpen(false);
            if (view !== "library" || selectedLibraryId !== id) {
              selectLibrary(id);
            }
          }}
          onRetry={() => setLibrariesRefreshKey(key => key + 1)}
        />

        <button
          type="button"
          className={
            view === "settings"
              ? "sidebar-active sidebar-settings"
              : "sidebar-link sidebar-settings"
          }
          aria-current={
            view === "settings" ? "page" : undefined
          }
          onClick={goSettings}
        >
          <span aria-hidden="true">&#9881;</span> Settings
        </button>

        {scans.activeLibraryId !== null && (
          <div className="sidebar-scan-status" role="status">
            <span
              className="library-scan-spinning"
              aria-hidden="true"
            >
              &#8635;
            </span>
            <span>
              Scanning {
                libraries.find(
                  library => library.id === scans.activeLibraryId
                )?.name ?? "library"
              }...
            </span>
          </div>
        )}

        <div className="sidebar-bottom">
          <SidebarAccount onOpen={() => { setAccountNavigation(value => value + 1); goSettings(); }} />
          {`Hermes v${version}`}
        </div>
      </aside>

      <main className="library-main" inert={mobileNavOpen}>
        <PersistentUniverse active={view === "universe"}>
<Suspense fallback={
            <div className="library-message">Loading Reading Universe...</div>
          }>
            <ReadingUniversePage
              onOpen={onOpen}
              refreshKey={refreshKey + librariesRefreshKey}
            />
          </Suspense>
</PersistentUniverse>
        {view === "settings" && (
          <SettingsPage
            key={accountNavigation}
            libraries={libraries}
            theme={theme}
            onThemeChange={changeTheme}
            loading={librariesLoading}
            error={librariesError}
            onRetry={refreshLibraries}
            onLibrariesChanged={refreshLibraries}
            scanStates={scans.states}
            activeScanId={scans.activeLibraryId}
            onScan={scans.startScan}
          />
        )}
        {view === "home" && (
          <>
            <div className="library-heading">
              <div>
                <h1>Home</h1>
                <p>Welcome to Hermes</p>
              </div>
            </div>

            {importCount > 0 && (
              <div className="library-message import-notice" role="status">
                <span>New comics that you already have: {importCount}</span>
                <button type="button" className="browse-library" onClick={goDuplicates}>Decide what happens</button>
              </div>
            )}

            <ContinueReading
              onOpen={onOpen}
              onProgressChange={onProgressChange}
              refreshKey={refreshKey}
              showEmpty
            />

            <ReadNext onOpen={onOpen} refreshKey={refreshKey} />

            <RecentlyAdded
              onOpen={onOpen}
              onProgressChange={onProgressChange}
              refreshKey={refreshKey}
            />

            <button
              className="browse-library"
              onClick={() => selectLibrary("")}
            >
              Browse your library
            </button>
          </>
        )}

        {view === "series" && (
          <>
            <div hidden={Boolean(selectedSeriesId)}>
              <SeriesPage
                libraries={libraries}
                refreshKey={refreshKey + librariesRefreshKey}
                onOpen={series => openSeries(series.id)}
              />
            </div>

            {selectedSeriesId && (
              <SeriesDetailPage
                key={selectedSeriesId}
                seriesId={selectedSeriesId}
                refreshKey={refreshKey + librariesRefreshKey}
                onBack={closeSeries}
                backLabel={fromTimeline ? "Back to the timeline" : "Back to series"}
                onOpen={onOpen}
                onProgressChange={onProgressChange}
              />
            )}
          </>
        )}

        {view === "missing" && <MissingPage refreshKey={refreshKey + librariesRefreshKey} />}

        {view === "duplicates" && (
          <DuplicatesPage
            refreshKey={refreshKey + librariesRefreshKey}
            onOpen={onOpen}
            onChanged={onProgressChange}
          />
        )}

        {view === "reading" && (
          <ContinueReading
            onOpen={onOpen}
            onProgressChange={onProgressChange}
            refreshKey={refreshKey}
            limit={100}
            showEmpty
            expanded
          />
        )}

        {view === "library" && (
          <>

        <div className="library-heading">
          <div>
            <h1>{selectedLibrary?.name ?? "Your library"}</h1>
            <p>{total.toLocaleString()} books</p>
          </div>
        </div>

        <div className="library-toolbar">
          <input
            className="search-input"
            placeholder="Search your collection..."
            value={search}
            onChange={e => {
              setSearch(e.target.value);
              setPage(0);
            }}
          />

          <div className="format-filters">
            {(availableFormats.length > 0 ? ["", ...availableFormats] : []).map(item => (
              <button
                key={item}
                className={format === item ? "filter-active" : ""}
                onClick={() => {
                  if (format === item) return; setLoading(true); setFormat(item);
                  setPage(0);
                }}
              >
                {item ? item.toUpperCase() : "All formats"}
              </button>
            ))}
          </div>

          {availableLanguages.length > 0 && (
            <div className="format-filters">
              {["", ...availableLanguages].map(item => (
                <button
                  key={item}
                  className={language === item ? "filter-active" : ""}
                  onClick={() => {
                    if (language === item) return;
                    setLoading(true);
                    setLanguage(item);
                    setPage(0);
                  }}
                >
                  {item === "de" ? "German" : item === "en" ? "English" : "All languages"}
                </button>
              ))}
            </div>
          )}
        </div>

        <div className="reading-status-filters format-filters">
          {[
            ["", "All statuses"],
            ["unread", "Unread"],
            ["reading", "In progress"],
            ["completed", "Completed"],
          ].map(([value, label]) => (
            <button
              key={value}
              className={status === value ? "filter-active" : ""}
              onClick={() => {
                if (status === value) return; setLoading(true); setStatus(value);
                setPage(0);
              }}
            >
              {label}
            </button>
          ))}

          <button
            className={favourites ? "filter-active" : ""}
            aria-pressed={favourites}
            onClick={() => {
              setLoading(true);
              setFavourites(!favourites);
              setPage(0);
            }}
          >
            Favourites
          </button>

          {(withoutSeries || withoutSeriesCount > 0) && (
            <button
              className={withoutSeries ? "filter-active" : ""}
              aria-pressed={withoutSeries}
              onClick={() => {
                setLoading(true);
                setWithoutSeries(!withoutSeries);
                setPage(0);
              }}
            >
              Without a series ({withoutSeriesCount})
            </button>
          )}

          {isAdministrator() && (openOriginals || openOriginalsCount > 0) && (
            <button
              className={openOriginals ? "filter-active" : ""}
              aria-pressed={openOriginals}
              onClick={() => {
                setLoading(true);
                setOpenOriginals(!openOriginals);
                setPage(0);
              }}
            >
              Originals missing ({openOriginalsCount})
            </button>
          )}
        </div>

        {error ? (
          <div className="library-message">{error}</div>
        ) : loading ? (
          <div className="library-message">Loading library...</div>
        ) : books.length === 0 ? (
          <div className="library-message">No books found.</div>
        ) : (
          <div className="book-grid">
            {books.map(book => (
              <BookCard
                key={book.id}
                book={book}
                onProgressChange={onProgressChange}
                onOpen={onOpen}
              />
            ))}
          </div>
        )}

        <div className="pagination">
          <button
            disabled={page === 0 || loading}
            onClick={() => {
              setLoading(true); setPage(p => p - 1);
              window.scrollTo(0, 0);
            }}
          >
            Previous
          </button>

          <span>Page {page + 1} of {totalPages}</span>

          <button
            disabled={page + 1 >= totalPages || loading}
            onClick={() => {
              setLoading(true); setPage(p => p + 1);
              window.scrollTo(0, 0);
            }}
          >
            Next
          </button>
        </div>
                </>
        )}
      </main>
    </div>
  );
}







/**
 * Retains universe navigation after its first visit.
 * Hidden workspaces suspend effects without losing state.
 */
function PersistentUniverse({
  active,
  children,
}: {
  active: boolean;
  children: UniverseReactNode;
}) {
  const [visited, setVisited] = useUniverseState(active);

  if (active && !visited) {
    setVisited(true);
  }

  if (!active && !visited) return null;

  return (
    <UniverseActivity mode={active ? "visible" : "hidden"}>
      {children}
    </UniverseActivity>
  );
}
