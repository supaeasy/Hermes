import { useEffect, useRef, useState } from "react";
import SeriesCard from "../components/SeriesCard";
import {
  getSeries,
  type Library,
  type SeriesSummary,
  type SeriesListResult,
} from "../lib/api";

/**
 * Registered libraries, refresh trigger and series navigation.
 */
type Props = {
  libraries: Library[];
  refreshKey: number;
  onOpen: (series: SeriesSummary) => void;
};

/** Number of series displayed per page. */
const PAGE_SIZE = 48;

/** Maximum number of cached series queries. */
const MAX_CACHED_QUERIES = 24;

/** Remembers the language filter while a series is open. */
const LANGUAGE_KEY = "hermes.series.language";

/** Remembers whether only started series are shown. */
const STARTED_KEY = "hermes.series.started";

/** Session cache retained across navigation. */
const seriesCache = new Map<string, SeriesListResult>();



/** Creates a stable key for a paginated series query. */
function seriesCacheKey(
  libraryId: string,
  language: string,
  search: string,
  page: number,
  started: boolean
): string {
  return JSON.stringify([libraryId, language, search, page, started]);
}

/**
 * Displays searchable, paginated series using cached
 * responses and cancellable background refreshes.
 */
export default function SeriesPage({
  libraries,
  refreshKey,
  onOpen,
}: Props) {
  const [libraryId, setLibraryId] = useState("");
  const [language, setLanguage] = useState(
    () => sessionStorage.getItem(LANGUAGE_KEY) || ""
  );
  const [started, setStarted] = useState(
    () => sessionStorage.getItem(STARTED_KEY) === "1"
  );
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const initialCache = seriesCache.get(seriesCacheKey("", language, "", 0, started));

  const [series, setSeries] = useState<SeriesSummary[]>(
    () => initialCache?.series ?? []
  );
  const [availableLanguages, setAvailableLanguages] = useState<string[]>(
    () => initialCache?.languages ?? []
  );
  const [total, setTotal] = useState(
    () => initialCache?.total ?? 0
  );
  const [loading, setLoading] = useState(
    () => !initialCache
  );
  const [error, setError] = useState("");
  const [retryKey, setRetryKey] = useState(0);



  const previousSearch = useRef("");

  // Keep cached series visible while updated progress
  // is retrieved from the server.

  // Reset filters if a registered library disappears.
  useEffect(() => {
    if (
      libraryId &&
      !libraries.some(item => item.id === libraryId)
    ) {
      setLibraryId("");
      setPage(0);
    }
  }, [libraries, libraryId]);

  useEffect(() => {
    sessionStorage.setItem(LANGUAGE_KEY, language);
    sessionStorage.setItem(STARTED_KEY, started ? "1" : "");
  }, [language, started]);

  // Load cached results immediately and refresh from SQLite.
  useEffect(() => {
    const controller = new AbortController();
    const key = seriesCacheKey(libraryId, language, search, page, started);
    const cached = seriesCache.get(key);

    const searchChanged = previousSearch.current !== search;
    previousSearch.current = search;

    setError("");

    if (cached) {
      setSeries(cached.series);
      setAvailableLanguages(cached.languages ?? []);
      setTotal(cached.total);
      setLoading(false);
    }

    const timer = window.setTimeout(async () => {
      try {
        const result = await getSeries(
          libraryId,
          search,
          PAGE_SIZE,
          page * PAGE_SIZE,
          controller.signal,
          language,
          started
        );

        if (controller.signal.aborted) return;

        // The chosen language may be missing in another library.
        if (language && !result.languages?.includes(language)) {
          setLanguage("");
          setPage(0);
          return;
        }

        const lastPage = Math.max(
          0,
          Math.ceil(result.total / PAGE_SIZE) - 1
        );

        if (page > lastPage) {
          setPage(lastPage);
          return;
        }

        seriesCache.delete(key);
        seriesCache.set(key, result);

        if (seriesCache.size > MAX_CACHED_QUERIES) {
          const oldest = seriesCache.keys().next().value;

          if (oldest !== undefined) {
            seriesCache.delete(oldest);
          }
        }

        setSeries(result.series);
        setAvailableLanguages(result.languages ?? []);
        setTotal(result.total);
        setLoading(false);
      } catch (err) {
        if (!controller.signal.aborted) {
          setError(String(err));
          setLoading(false);
        }
      }
    }, searchChanged && search ? 200 : 0);

    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [libraryId, language, search, page, started, refreshKey, retryKey]);

  const totalPages = Math.max(
    1,
    Math.ceil(total / PAGE_SIZE)
  );

  /**
   * Changes the selected library and resets pagination.
   */
  function selectLibrary(id: string) {
    if (libraryId === id) return;

    setLoading(true);
    setLibraryId(id);
    setPage(0);
  }

  /**
   * Navigates between series pages.
   */
  function changePage(nextPage: number) {
    setLoading(true);
    setPage(nextPage);
    window.scrollTo(0, 0);
  }

  return (
    <>
      <div className="library-heading">
        <div>
          <h1>Series</h1>
          <p>{total.toLocaleString()} series</p>
        </div>
      </div>

      <div className="library-toolbar series-toolbar">
        <div className="series-search-row">
        <input
          className="search-input"
          aria-label="Search series"
          placeholder="Search series..."
          value={search}
          onChange={event => {
            setSearch(event.target.value);
            setPage(0);
          }}
        />

          <button
            type="button"
            className="browse-library series-refresh"
            onClick={() => setRetryKey(value => value + 1)}
          >
            Refresh
          </button>
        </div>

        <div className="format-filters">
          {[false, true].map(value => (
            <button
              key={String(value)}
              className={started === value ? "filter-active" : ""}
              aria-pressed={started === value}
              onClick={() => {
                if (started === value) return;
                setLoading(true);
                setStarted(value);
                setPage(0);
              }}
            >
              {value ? "Started" : "All series"}
            </button>
          ))}
        </div>

        <div className="format-filters">
          <button
            className={!libraryId ? "filter-active" : ""}
            onClick={() => selectLibrary("")}
          >
            All libraries
          </button>

          {libraries.map(library => (
            <button
              key={library.id}
              className={
                libraryId === library.id
                  ? "filter-active"
                  : ""
              }
              onClick={() => selectLibrary(library.id)}
            >
              {library.name}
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

      {error ? (
        <div className="library-message" role="alert">
          <p>{error}</p>
          <button
            className="browse-library"
            onClick={() => setRetryKey(value => value + 1)}
          >
            Retry
          </button>
        </div>
      ) : loading ? (
        <div className="library-message">
          Loading series...
        </div>
      ) : series.length === 0 ? (
        <div className="library-message">
          {search || language
            ? "No matching series found."
            : started
            ? "No started series. Read a comic to see its series here."
            : "No series found. Metadata extraction may still be running."}
        </div>
      ) : (
        <div className="book-grid">
          {series.map(item => (
            <SeriesCard
              key={item.id}
              series={item}
              onOpen={onOpen}
            />
          ))}
        </div>
      )}

      <div className="pagination">
        <button
          disabled={page === 0 || loading}
          onClick={() => changePage(page - 1)}
        >
          Previous
        </button>

        <span>Page {page + 1} of {totalPages}</span>

        <button
          disabled={page + 1 >= totalPages || loading}
          onClick={() => changePage(page + 1)}
        >
          Next
        </button>
      </div>
    </>
  );
}
