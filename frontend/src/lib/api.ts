import { authFetch } from "./authSession";
import {
  coverRequestLimiter,
  COVER_REQUEST_TIMEOUT,
} from "./coverRequestLimiter";

/**
 * Book metadata received from the server; pageCount zero is unknown and currentPage zero means no saved progress.
 */
/** Session-only original issue entry target. */
export type ReaderEntry = {
  journey?: import("./journeyApi").JourneyContext;
  page: number;
  sourceModified: number;
  sourceSize: number;
};

export type Book = {
  /** Optional navigation intent, never persisted as metadata. */
  readerEntry?: ReaderEntry;
  id: string;
  title: string;
  relativePath: string;
  format: string;
  size: number;
  modified: number;
  pageCount: number;
  currentPage: number;
  completed: boolean;
  /** Number of files of this issue, if there are several. */
  versions?: number;
  /** Set for a translation or collection without its original issues. */
  originals?: "missing" | "pending";
  /** Names of the story arcs the comic is part of. */
  storyArcs?: string[];
  /** Marked by the signed-in account. */
  favourite?: boolean;
  /** Only known when a single book is requested. */
  seriesId?: string;
};

/**
 * Paginated book list with total matching count, limit and offset.
 */
export type LibraryResult = {
  formats: string[];
  languages?: string[];
  /** Books of the library without their original issues. */
  openOriginals?: number;
  withoutSeries?: number;
  books: Book[];
  total: number;
  limit: number;
  offset: number;
};

/**
 * Fetches and parses a JSON response.
 * @param url - API endpoint.
 * @param signal - Optional cancellation signal.
 * @returns Parsed response typed as T.
 * @throws On HTTP failure or fetch/JSON errors.
 */
async function request<T>(
  url: string,
  signal?: AbortSignal
): Promise<T> {
  const response = await authFetch(url, { signal });

  if (!response.ok) {
    throw new Error(`Request failed: ${response.status}`);
  }

  return response.json() as Promise<T>;
}

/**
 * Retrieves a filtered library page.
 * @param search - Title substring.
 * @param format - Optional format.
 * @param limit - Page size.
 * @param offset - Result offset.
 * @param signal - Cancellation signal.
 * @param status - Reading status filter.
 * @param libraryId - Optional library identifier.
 * @param language - Optional language, "de" or "en".
 * @param originals - "open" for books without their original issues.
 * @param favourites - Only books the account marked as favourites.
 * @param withoutSeries - Only books that belong to no series.
 * @returns Library result promise.
 */
export function getBooks(
  search = "",
  format = "",
  limit = 48,
  offset = 0,
  signal?: AbortSignal,
  status = "",
  libraryId = "",
  language = "",
  originals = "",
  favourites = false,
  withoutSeries = false
) {
  const params = new URLSearchParams({
    search,
    format,
    status,
    limit: String(limit),
    offset: String(offset),
  });

  if (libraryId) {
    params.set("libraryId", libraryId);
  }

  if (language) {
    params.set("language", language);
  }

  if (originals) {
    params.set("originals", originals);
  }

  if (favourites) {
    params.set("favourites", "1");
  }

  if (withoutSeries) {
    params.set("series", "none");
  }

  return request<LibraryResult>(
    `/api/books?${params}`,
    signal
  );
}

/**
 * Retrieves book metadata by ID.
 * @param id - Book identifier.
 * @param signal - Optional cancellation signal.
 * @returns Book promise.
 */
export function getBook(id: string, signal?: AbortSignal) {
  return request<Book>(
    `/api/books/${encodeURIComponent(id)}`,
    signal
  );
}

/**
 * Reports whether Hermes can open a file format.
 * @param format - Book format.
 */
export function isReadable(format: string) {
  return ["cbz", "cbr", "pdf"].includes(format.toLowerCase());
}

/**
 * Builds a cover URL with a version token derived from modification time and size.
 * @param id - Book identifier.
 * @param modified - File modification timestamp.
 * @param size - File size in bytes.
 * @returns Relative cover URL.
 */
export function coverUrl(id: string, modified: number, size: number) {
  return `/api/books/${encodeURIComponent(id)}/cover?v=${modified}-${size}-1`;
}

/**
 * Builds the image endpoint for a page.
 * @param id - Book identifier.
 * @param page - One-based page number.
 * @returns Relative image URL.
 */
export function pageUrl(id: string, page: number) {
  return `/api/books/${encodeURIComponent(id)}/page/${page}`;
}

/**
 * Formats bytes using binary divisors with the existing MB/GB display labels.
 * @param bytes - File size.
 * @returns Formatted size string.
 */
export function formatSize(bytes: number): string {
  if (bytes >= 1073741824) {
    return `${(bytes / 1073741824).toFixed(2)} GB`;
  }

  return `${(bytes / 1048576).toFixed(1)} MB`;
}


/**
 * Saved one-based page, completion state, book ID and update timestamp.
 */
export type ReadingProgress = {
  bookId: string;
  currentPage: number;
  completed: boolean;
  updatedAt: number;
};

/**
 * Retrieves saved or default progress.
 * @param id - Book identifier.
 * @param signal - Optional cancellation signal.
 * @returns Progress promise.
 */
export function getProgress(id: string, signal?: AbortSignal) {
  return request<ReadingProgress>(
    `/api/books/${encodeURIComponent(id)}/progress`,
    signal
  );
}

/**
 * Sends progress via PUT with fetch keepalive enabled.
 * @param id - Book identifier.
 * @param currentPage - One-based page.
 * @param completed - Completion flag.
 * @returns Updated progress.
 * @throws On failed request.
 */
export async function saveProgress(
  id: string,
  currentPage: number,
  completed = false
): Promise<ReadingProgress> {
  const response = await authFetch(
    `/api/books/${encodeURIComponent(id)}/progress`,
    {
      method: "PUT",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ currentPage, completed }),
      keepalive: true,
    }
  );

  if (!response.ok) {
    throw new Error(`Progress save failed: ${response.status}`);
  }

  return response.json();
}

/**
 * Extends book metadata with reading position and last-read timestamp.
 */
export type ContinueReadingBook = Book & {
  currentPage: number;
  completed: boolean;
  lastRead: number;
};

/**
 * Retrieves incomplete reading history.
 * @param limit - Maximum requested books.
 * @param signal - Optional cancellation signal.
 * @returns Reading history promise.
 */
export function getContinueReading(
  limit = 12,
  signal?: AbortSignal
) {
  return request<ContinueReadingBook[]>(
    `/api/continue-reading?limit=${limit}`,
    signal
  );
}


/**
 * Marks a book completed through POST.
 * @param id - Book identifier.
 * @returns Updated progress.
 * @throws On failed request.
 */
export async function markAsRead(id: string): Promise<ReadingProgress> {
  const response = await authFetch(
    `/api/books/${encodeURIComponent(id)}/complete`,
    { method: "POST" }
  );

  if (!response.ok) {
    throw new Error(`Mark as read failed: ${response.status}`);
  }

  return response.json();
}

/**
 * Deletes saved progress through DELETE.
 * @param id - Book identifier.
 * @returns Default progress.
 * @throws On failed request.
 */
export async function markAsUnread(id: string): Promise<ReadingProgress> {
  const response = await authFetch(
    `/api/books/${encodeURIComponent(id)}/progress`,
    { method: "DELETE" }
  );

  if (!response.ok) {
    throw new Error(`Mark as unread failed: ${response.status}`);
  }

  return response.json();
}


/** An issue of a story arc and the comics that are or contain it. */
export type StoryArcIssue = {
  /** Empty for a comic that the list of the arc does not name. */
  series: string;
  startYear: number;
  number: string;
  catalogIssueId?: number;
  books: Book[];
};

export type StoryArc = {
  name: string;
  /** Without a list only the comics of the library are known. */
  listed: boolean;
  issues: StoryArcIssue[];
};

/** Retrieves all issues of a story arc, owned or not, in its order. */
export function getStoryArc(name: string, signal?: AbortSignal) {
  return request<StoryArc>(`/api/story-arcs?name=${encodeURIComponent(name)}`, signal);
}

/** The comic that follows in a story arc or a series. */
export type NextRead = { name: string; book: Book };

/** Retrieves the comics that follow a book in its story arcs and its series. */
export function getNextReads(id: string, signal?: AbortSignal) {
  return request<{ arcs: NextRead[]; series: NextRead | null }>(
    `/api/books/${encodeURIComponent(id)}/next`, signal);
}

/** An unread comic that follows one the reader finished. */
export type Recommendation = NextRead & { kind: "arc" | "timeline" | "series" };

/** Retrieves what to read next after the comics finished last. */
export function getRecommendations(signal?: AbortSignal) {
  return request<Recommendation[]>("/api/recommendations", signal);
}

/** Retrieves all files of the issue a book holds, itself included. */
export function getBookVersions(id: string, signal?: AbortSignal) {
  return request<Book[]>(`/api/books/${encodeURIComponent(id)}/versions`, signal);
}

/**
 * Deletes the file of a book for good; the only file of an issue needs last.
 * With same it goes only if that book has the same content.
 */
export function deleteBook(id: string, last = false, same = "") {
  const query = last ? "?last=true" : same ? `?same=${encodeURIComponent(same)}` : "";

  return libraryRequest<{ ok: boolean }>(
    `/api/books/${encodeURIComponent(id)}${query}`,
    { method: "DELETE" },
  );
}

/** A new comic whose issue is already in the library. */
export type ImportedComic = {
  book: Book;
  /** same is true if the content was compared and is the same. */
  existing: { book: Book; same: boolean }[];
};

/** What to do with a new comic; existing is the comic deleting or replacing refers to. */
export type ImportDecision = { action: "delete" | "add" | "replace"; existing: string };

export function getImports(signal?: AbortSignal) {
  return libraryRequest<ImportedComic[]>("/api/imports", { signal, cache: "no-store" });
}

export function decideImport(id: string, decision: ImportDecision) {
  return libraryRequest<{ ok: boolean }>(`/api/imports/${encodeURIComponent(id)}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(decision),
  });
}

/** Comics that exist more than once; empty while files are pending. */
export type Duplicates = {
  pending: number;
  total: number;
  /** Files with the same content, the one to keep first. */
  identical: Book[][];
  /** Files of the same issue with different content. */
  different: Book[][];
};

export function getDuplicates(signal?: AbortSignal) {
  return libraryRequest<Duplicates>("/api/duplicates", { signal, cache: "no-store" });
}

/** Marks a comic as a favourite of the account or removes the mark. */
export function setFavourite(id: string, favourite: boolean) {
  return libraryRequest<{ ok: boolean }>(
    `/api/books/${encodeURIComponent(id)}/favourite`,
    { method: favourite ? "PUT" : "DELETE" },
  );
}

/**
 * Retrieves recently added books.
 * @param limit - Maximum requested books.
 * @param signal - Optional cancellation signal.
 * @returns Book array promise.
 */
export function getRecentlyAdded(
  limit = 12,
  signal?: AbortSignal
) {
  return request<Book[]>(
    `/api/recently-added?limit=${limit}`,
    signal
  );
}


/**
 * Supported library collection categories.
 */
export type LibraryType = "comics" | "manga" | "books" | "mixed";

/**
 * Registered library metadata and available book count.
 */
export type Library = {
  id: string;
  name: string;
  rootPath: string;
  type: LibraryType;
  bookCount: number;
  createdAt: number;
  updatedAt: number;
};

/**
 * Editable library configuration.
 * Root paths refer to directories on the Hermes server.
 */
export type LibraryInput = {
  name: string;
  rootPath: string;
  type: LibraryType;
};

/**
 * Synchronization statistics returned by a completed library scan.
 */
export type LibraryScanResult = {
  libraryId: string;
  libraryName: string;
  total: number;
  added: number;
  updated: number;
  unchanged: number;
  missing: number;
  restored: number;
  discoveryMs: number;
  syncMs: number;
  durationMs: number;
};

/**
 * Sends a library management request and preserves server error messages.
 * @param url - API endpoint.
 * @param options - Fetch request options.
 * @returns Parsed response.
 * @throws On HTTP, network or JSON errors.
 */
async function libraryRequest<T>(
  url: string,
  options?: RequestInit
): Promise<T> {
  const response = await authFetch(url, options);

  if (!response.ok) {
    const body = await response.text();
    let message = body.trim();

    try {
      const parsed = JSON.parse(body);

      if (typeof parsed.error === "string") {
        message = parsed.error;
      } else if (typeof parsed.message === "string") {
        message = parsed.message;
      }
    } catch {
      // Plain-text server errors are supported.
    }

    throw new Error(
      message || `Library request failed: ${response.status}`
    );
  }

  return response.json() as Promise<T>;
}

/**
 * Retrieves all registered libraries and their available book counts.
 * @param signal - Optional cancellation signal.
 * @returns Registered libraries.
 */
export function getLibraries(
  signal?: AbortSignal
): Promise<Library[]> {
  return libraryRequest<Library[]>("/api/libraries", {
    signal,
    cache: "no-store",
  });
}

/**
 * Retrieves a registered library by its stable identifier.
 * @param id - Library identifier.
 * @param signal - Optional cancellation signal.
 * @returns Library metadata.
 */
export function getLibrary(
  id: string,
  signal?: AbortSignal
): Promise<Library> {
  return libraryRequest<Library>(
    `/api/libraries/${encodeURIComponent(id)}`,
    {
      signal,
      cache: "no-store",
    }
  );
}

/**
 * Registers a new library without automatically scanning its files.
 * @param input - Library configuration.
 * @returns Newly registered library.
 */
export function createLibrary(
  input: LibraryInput
): Promise<Library> {
  return libraryRequest<Library>("/api/libraries", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
    },
    body: JSON.stringify(input),
  });
}

/**
 * Updates library settings or configures an unconfigured root.
 * @param id - Library identifier.
 * @param input - Updated library configuration.
 * @returns Updated library metadata.
 */
export function configureLibrary(
  id: string,
  input: LibraryInput
): Promise<Library> {
  return libraryRequest<Library>(
    `/api/libraries/${encodeURIComponent(id)}`,
    {
      method: "PUT",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify(input),
    }
  );
}

/**
 * Starts a registered library scan and waits for synchronization results.
 * @param id - Library identifier.
 * @returns Scan statistics and timing information.
 */
export function scanLibrary(
  id: string
): Promise<LibraryScanResult> {
  return libraryRequest<LibraryScanResult>(
    `/api/libraries/${encodeURIComponent(id)}/scan`,
    {
      method: "POST",
    }
  );
}

/**
 * Availability of artwork managed by the persistent cover queue.
 */
export type CoverStatus =
  | "ready"
  | "pending"
  | "running"
  | "failed";

/**
 * Current cover availability returned by the Hermes server.
 */
export type CoverStatusResult = {
  status: CoverStatus;
};

/**
 * Requests cover availability and promotes missing artwork
 * to visible-cover priority.
 * @param id - Book identifier.
 * @param signal - Optional cancellation signal.
 * @returns Current cover generation status.
 * @throws On HTTP or invalid response errors.
 */
async function fetchCoverStatus(
  id: string,
  signal?: AbortSignal
): Promise<CoverStatusResult> {
  const response = await authFetch(
    `/api/books/${encodeURIComponent(id)}/cover/status`,
    {
      method: "POST",
      signal,
      cache: "no-store",
    }
  );

  if (!response.ok) {
    throw new Error(
      `Cover status request failed: ${response.status}`
    );
  }

  const result = await response.json();

  if (
    !result ||
    !["ready", "pending", "running", "failed"].includes(
      result.status
    )
  ) {
    throw new Error("Invalid cover status response");
  }

  return result as CoverStatusResult;
}

/**
 * Persistent cover queue statistics and live scheduling state.
 */
export type CoverGenerationStats = {
  total: number;
  pending: number;
  running: number;
  completed: number;
  failed: number;
  paused: boolean;
  readerBusy: boolean;
  activeReaders: number;
  /** The latest comics without a cover, at most 100. */
  failures: { bookId: string; file: string; error: string }[];
};

/**
 * Retrieves current background generation statistics.
 * @param signal - Optional cancellation signal.
 * @returns Current queue and reader activity state.
 */
export function getCoverGenerationStats(
  signal?: AbortSignal
): Promise<CoverGenerationStats> {
  return libraryRequest<CoverGenerationStats>(
    "/api/covers/status",
    { signal, cache: "no-store" }
  );
}

/**
 * Pauses background cover generation.
 * Active generation jobs are allowed to finish.
 */
export function pauseCoverGeneration() {
  return libraryRequest<CoverGenerationStats>(
    "/api/covers/pause",
    { method: "POST" }
  );
}

/**
 * Resumes background cover generation.
 */
export function resumeCoverGeneration() {
  return libraryRequest<CoverGenerationStats>(
    "/api/covers/resume",
    { method: "POST" }
  );
}

/**
 * Returns failed generation jobs to the pending queue.
 * @returns Number of jobs scheduled for another attempt.
 */
export function retryCoverGeneration() {
  return libraryRequest<{ retried: number }>(
    "/api/covers/retry",
    { method: "POST" }
  );
}


/** Live state and result counts of cover recognition. */
export type CoverRecognitionStatus = {
  total: number;
  matched: number;
  unmatched: number;
  pending: number;
  linkable: number;
  linked: number;
  linkPending: number;
  state: "off" | "paused" | "working" | "reading" | "waiting" | "idle";
  current: string;
  message: string;
  waitSeconds: number;
  login: boolean;
  /** Ids of the comics waiting for the intensive check. */
  intensive: string[];
};

/** One identified comic, or one that needs attention. */
export type CoverRecognitionResult = {
  bookId: string;
  file: string;
  series: string;
  number: string;
  publisher: string;
  startYear: number | null;
  distance: number;
  reason: string;
  /** Issue the intensive check suggests, 0 if none. Series etc. name it. */
  suggestedIssue: number;
  contents: string;
};

/** An optional database; versions start with their date. */
export type DatabaseInfo = {
  id: "catalog" | "lists";
  installed: string;
  available: string;
  update: boolean;
};

/** Installed databases and the progress of a download. */
export type DatabasesStatus = {
  databases: DatabaseInfo[];
  working: boolean;
  current: string;
  done: number;
  total: number;
  error: string;
  checkError: string;
};

export function getDatabases(signal?: AbortSignal) {
  return libraryRequest<DatabasesStatus>(
    "/api/databases",
    { signal, cache: "no-store" }
  );
}

/** Downloads all missing and outdated databases. */
export function updateDatabases() {
  return libraryRequest<DatabasesStatus>(
    "/api/databases/update",
    { method: "POST" }
  );
}

export function getCoverRecognition(signal?: AbortSignal) {
  return libraryRequest<CoverRecognitionStatus>(
    "/api/covers/recognition",
    { signal, cache: "no-store" }
  );
}

export function getCoverRecognitionResults(
  status: "matched" | "unmatched",
  signal?: AbortSignal
) {
  return libraryRequest<CoverRecognitionResult[]>(
    `/api/covers/recognition/results?status=${status}`,
    { signal, cache: "no-store" }
  );
}

/** A catalog issue that could be a comic; the likeliest come first. */
export type MatchCandidate = {
  issueId: number;
  series: string;
  startYear: number | null;
  number: string;
  title: string;
  publisher: string;
  date: string;
  language: string;
  /** Page whose cover the intensive check found to be this issue, or 0. */
  suggestedPage: number;
};

export type MatchSimilarity = "same" | "similar" | "different";

/** Lists issues similar to a search or, without one, to the file name. */
export function getMatchCandidates(id: string, search: string, signal?: AbortSignal) {
  return libraryRequest<MatchCandidate[]>(
    `/api/books/${encodeURIComponent(id)}/candidates?search=${encodeURIComponent(search)}`,
    { signal, cache: "no-store" }
  );
}

/** Compares a comic with a published cover that was loaded before. */
export function getMatchSimilarity(id: string, issueId: number) {
  return libraryRequest<{ similarity: MatchSimilarity }>(
    `/api/books/${encodeURIComponent(id)}/candidates/${issueId}/similarity`
  );
}

/** Identifies a comic as the given catalog issue. */
export function assignMatch(id: string, issueId: number) {
  return putMatch(id, { issueId });
}

function putMatch(id: string, body: object) {
  return libraryRequest<{ ok: boolean }>(
    `/api/books/${encodeURIComponent(id)}/match`,
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }
  );
}

/** The series an administrator enters for a comic outside the catalog. */
export type OwnSeries = {
  series: string;
  number: string;
  publisher: string;
  startYear: number | null;
};

/** Puts a comic the catalog does not list into an own series. */
export function assignOwnSeries(id: string, entry: OwnSeries) {
  return putMatch(id, entry);
}

/** Pauses or resumes recognition, or repeats failed comics. */
export function controlCoverRecognition(
  action: "pause" | "resume" | "retry"
) {
  return libraryRequest<CoverRecognitionStatus>(
    `/api/covers/recognition/${action}`,
    { method: "POST" }
  );
}

/** Turns down the suggestion of the intensive check. */
export function rejectSuggestion(bookId: string) {
  return libraryRequest<CoverRecognitionStatus>(
    `/api/covers/recognition/intensive?book=${encodeURIComponent(bookId)}`,
    { method: "DELETE" }
  );
}

/** Compares more pages and similar titles for one comic or all unidentified. */
export function checkIntensively(bookId = "") {
  return libraryRequest<CoverRecognitionStatus>(
    `/api/covers/recognition/intensive?book=${encodeURIComponent(bookId)}`,
    { method: "POST" }
  );
}

/**
 * Requests cover generation status through the shared
 * concurrency limiter.
 *
 * Network timeouts begin only after a request receives
 * a concurrency slot.
 *
 * @param id - Book identifier.
 * @param signal - Optional caller cancellation signal.
 * @returns Current cover generation status.
 */
export function requestCoverStatus(
  id: string,
  signal?: AbortSignal
): Promise<CoverStatusResult> {
  return coverRequestLimiter.run(async () => {
    const controller = new AbortController();

    /**
     * Propagates caller cancellation to the network request.
     */
    const abort = () => controller.abort();

    signal?.addEventListener("abort", abort, {
      once: true,
    });

    if (signal?.aborted) {
      controller.abort();
    }

    const timer = setTimeout(
      abort,
      COVER_REQUEST_TIMEOUT
    );

    try {
      return await fetchCoverStatus(
        id,
        controller.signal
      );
    } finally {
      clearTimeout(timer);
      signal?.removeEventListener("abort", abort);
    }
  }, signal);
}

/**
 * Browsable series metadata, aggregate reading progress
 * and versioned cover identity.
 */
export type SeriesSummary = {
  id: string;
  libraryId: string;
  name: string;
  publisher: string;
  startYear: number | null;
  runVolume: number | null;
  bookCount: number;
  completedCount: number;
  readingCount: number;
  coverBookId: string;
  coverModified: number;
  coverSize: number;
};

/**
 * Paginated series browsing response.
 */
export type SeriesListResult = {
  series: SeriesSummary[];
  languages?: string[];
  total: number;
  limit: number;
  offset: number;
};

/**
 * Reader-compatible book with extracted issue metadata.
 */
export type SeriesBook = Book & {
  metadataTitle: string;
  number: string;
  numberKind: string;
  year: number | null;
};

/**
 * Series details with ordered books and reading continuation.
 */
export type SeriesDetail = SeriesSummary & {
  books: SeriesBook[];
  nextBookId: string;
};

/**
 * Retrieves a paginated series collection.
 * Supports library and language filtering, search and cancellation.
 */
export function getSeries(
  libraryId = "",
  search = "",
  limit = 48,
  offset = 0,
  signal?: AbortSignal,
  language = "",
  started = false
): Promise<SeriesListResult> {
  const params = new URLSearchParams({
    search,
    limit: String(limit),
    offset: String(offset),
  });

  if (libraryId) {
    params.set("libraryId", libraryId);
  }

  if (language) {
    params.set("language", language);
  }

  if (started) {
    params.set("started", "1");
  }

  return request<SeriesListResult>(
    `/api/series?${params}`,
    signal
  );
}

/**
 * Retrieves a series with naturally ordered books.
 * @param id - Series identifier.
 * @param signal - Optional cancellation signal.
 */
export function getSeriesDetail(
  id: string,
  signal?: AbortSignal
): Promise<SeriesDetail> {
  return request<SeriesDetail>(
    `/api/series/${encodeURIComponent(id)}`,
    signal
  );
}


/** Editable descriptive metadata fields. */
export type MetadataFields = {
  title: string;
  series: string;
  number: string;
  numberKind: string;
  volume: number;
  year: number;
  publisher: string;
  imprint: string;
  writer: string;
  penciller: string;
  inker: string;
  colorist: string;
  letterer: string;
  coverArtist: string;
  editor: string;
  genre: string;
  summary: string;
  characters: string;
  teams: string;
  storyArc: string;
  language: string;
  manga: string;
  ageRating: string;
};

/** Manual corrections; null inherits automatic metadata. */
export type MetadataOverrides = {
  bookId: string;
} & {
  [K in keyof MetadataFields]: MetadataFields[K] | null;
};

/** Automatically extracted metadata and its provenance. */
export type ExtractedMetadata = Omit<
  MetadataOverrides,
  "numberKind"
> & {
  month: number | null;
  day: number | null;
  source: "filename" | "comicinfo";
  extractedAt: number;
};

/** Metadata editor response containing original and manual values. */
export type MetadataResponse = {
  bookId: string;
  title: string;
  extracted: ExtractedMetadata | null;
  overrides: MetadataOverrides;
};

/**
 * Retrieves metadata only when the editor is opened.
 * Supports cancellation when the editor closes.
 */
export function getBookMetadata(
  id: string,
  signal?: AbortSignal
): Promise<MetadataResponse> {
  return libraryRequest<MetadataResponse>(
    `/api/books/${encodeURIComponent(id)}/metadata`,
    { signal, cache: "no-store" }
  );
}

/**
 * Replaces manual metadata corrections while preserving
 * extracted metadata and source archives.
 */
export function saveBookMetadata(
  id: string,
  overrides: MetadataOverrides
): Promise<MetadataResponse> {
  return libraryRequest<MetadataResponse>(
    `/api/books/${encodeURIComponent(id)}/metadata`,
    {
      method: "PUT",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify(overrides),
    }
  );
}

/** Original issues inside a comic, such as "Spawn (1992) #1". */
export type BookOriginals = {
  issues: string[];
  manual: boolean;
  /** An administrator found that there are none. */
  none?: boolean;
};

/** Lists the original issues inside a comic. */
export function getBookOriginals(
  id: string,
  signal?: AbortSignal
): Promise<BookOriginals> {
  return libraryRequest<BookOriginals>(
    `/api/books/${encodeURIComponent(id)}/originals`,
    { signal }
  );
}

/** Replaces the original issues, one series per line. */
export function saveBookOriginals(
  id: string,
  text: string
): Promise<BookOriginals> {
  return putOriginals(id, { text });
}

/** An original issue a comic may contain; the likeliest come first. */
export type OriginalCandidate = {
  issueId: number;
  name: string;
  date: string;
  /** Why it is listed, empty for a search result. */
  basis: "" | "follows" | "precedes" | "estimate" | "title" | "double";
  neighbour: string;
  suggested: boolean;
};

/** Guesses the original issues of a comic or searches the catalog. */
export function getOriginalCandidates(id: string, search: string, signal?: AbortSignal) {
  return libraryRequest<OriginalCandidate[]>(
    `/api/books/${encodeURIComponent(id)}/originals/candidates?search=${encodeURIComponent(search)}`,
    { signal, cache: "no-store" }
  );
}

function putOriginals(id: string, body: object) {
  return libraryRequest<BookOriginals>(
    `/api/books/${encodeURIComponent(id)}/originals`,
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }
  );
}

/** Links a comic to catalog issues, after those in the text. */
export function saveChosenOriginals(id: string, text: string, issueIds: number[]) {
  return putOriginals(id, { text, issueIds });
}

/** Stores that a comic contains no US issues. */
export function saveNoOriginals(id: string) {
  return putOriginals(id, { none: true });
}

/** Removes issues entered by hand, so the comic is read again. */
export function resetBookOriginals(id: string): Promise<BookOriginals> {
  return libraryRequest<BookOriginals>(
    `/api/books/${encodeURIComponent(id)}/originals`,
    { method: "DELETE" }
  );
}

/** Removes manual corrections and restores automatic metadata. */
export function resetBookMetadata(
  id: string
): Promise<MetadataResponse> {
  return libraryRequest<MetadataResponse>(
    `/api/books/${encodeURIComponent(id)}/metadata`,
    { method: "DELETE" }
  );
}

/** Available manual artwork cropping presets. */
export type ArtworkMode =
  | "original"
  | "smart"
  | "left"
  | "right"
  | "center"
  | "custom";

/** Normalized crop coordinates relative to source artwork. */
export type CropRectangle = {
  x: number;
  y: number;
  width: number;
  height: number;
};

/** Persistent manual artwork configuration. */
export type BookArtwork = CropRectangle & {
  bookId: string;
  source: "archive" | "upload";
  cropMode: ArtworkMode;
  sourcePage: number;
  artworkKey: string;
  revision: number;
  updatedAt: number;
};

/** Settings for generating a manually customized cover. */
export type ArtworkInput = {
  source?: "archive" | "upload";
  mode: ArtworkMode;
  sourcePage: number;
  crop: CropRectangle;
};

/** Retrieves existing manual artwork preferences. */
export function getBookArtwork(
  id: string,
  signal?: AbortSignal
): Promise<BookArtwork | null> {
  return libraryRequest<BookArtwork | null>(
    `/api/books/${encodeURIComponent(id)}/artwork`,
    { signal, cache: "no-store" }
  );
}

/** Builds the original-resolution artwork preview URL. */
export function artworkPreviewUrl(
  id: string,
  page = 1,
  source: "archive" | "upload" = "archive",
  revision = ""
): string {
  return `/api/books/${encodeURIComponent(id)}/artwork/preview?page=${page}&source=${source}&v=${encodeURIComponent(revision)}`;
}

/** Generates and saves a manually customized cover. */
export function saveBookArtwork(
  id: string,
  input: ArtworkInput
): Promise<BookArtwork> {
  return libraryRequest<BookArtwork>(
    `/api/books/${encodeURIComponent(id)}/artwork`,
    {
      method: "PUT",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify(input),
    }
  );
}

/** Removes manual artwork and restores the default cover. */
export function resetBookArtwork(
  id: string
): Promise<null> {
  return libraryRequest<null>(
    `/api/books/${encodeURIComponent(id)}/artwork`,
    { method: "DELETE" }
  );
}


/** Maximum accepted original artwork upload size. */
export const MAX_ARTWORK_UPLOAD_BYTES = 64 * 1024 * 1024;

/**
 * Uploads a replacement cover for server-side validation,
 * persistent storage and high-quality thumbnail generation.
 */
export async function uploadBookArtwork(
  id: string,
  file: File
): Promise<BookArtwork> {
  if (file.size === 0) {
    throw new Error("The selected image is empty.");
  }

  if (file.size > MAX_ARTWORK_UPLOAD_BYTES) {
    throw new Error("Artwork cannot exceed 64 MiB.");
  }

  return libraryRequest<BookArtwork>(
    `/api/books/${encodeURIComponent(id)}/artwork/upload`,
    {
      method: "POST",
      headers: {
        "Content-Type": "application/octet-stream",
      },
      body: file,
    }
  );
}


// Requests best-effort archive preparation.
// A successful response does not guarantee the archive was indexed.
export async function prepareArchive(
  id: string,
  signal?: AbortSignal
): Promise<void> {
  const response = await authFetch(
    `/api/books/${encodeURIComponent(id)}/prepare`,
    {
      method: "POST",
      signal,
      cache: "no-store",
    }
  );

  if (!response.ok) {
    throw new Error(`Archive preparation failed: ${response.status}`);
  }
}
