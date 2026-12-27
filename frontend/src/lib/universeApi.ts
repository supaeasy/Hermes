import { authFetch } from "./authSession";
import type { Book } from "./api";

/** Automatically classified fictional universe and local reading statistics. */
export type UniverseSummary = {
  id: string;
  name: string;
  description: string;
  kind: "franchise" | "custom" | "virtual";
  bookCount: number;
  completedCount: number;
  readingCount: number;
  timelineCount: number;
  coverBookId: string;
  coverModified: number;
  coverSize: number;
};

/** Local comic with its universe membership provenance. */
export type UniverseBook = Book & {
  membershipSource: string;
  evidence: string;
};

/** Paginated universe collection. */
export type UniverseBooksResult = {
  books: UniverseBook[];
  total: number;
  limit: number;
  offset: number;
};

/** Fictional continuity identity and chronology coverage. */
export type ContinuitySummary = {
  id: string;
  universeId: string;
  name: string;
  description: string;
  calendar: string;
  placementCount: number;
  matchedCount: number;
};

/** A sourced fictional chronology placement, not a publication date. */
export type ChronologyNode = {
  issueId?: string;
  id: string;
  title: string;
  seriesName: string;
  issueNumber: string;
  publisher: string;
  eraId: string | null;
  fictionalStartYear: number | null;
  fictionalEndYear: number | null;
  dateLabel: string;
  relativeOrder: number | null;
  precision: string;
  confidence: string;
  sourceId: string;
  sourceName: string;
  sourceKind: string;
  sourceVersion: string;
  sourceReference: string;
  matchStatus: string;
  bookId: string | null;
  coverModified: number;
  coverSize: number;
  /** True when the original issue is available in a collection. */
  collectedEdition?: boolean;
  completed: boolean;
  currentPage: number;
  notes: string;
  /** Grand Comics Database issue, when it is certain. */
  catalogIssueId?: number;
  publicationYear?: number | null;
};

/** Bounded fictional chronology response. */
export type ChronologyResult = {
  branches?: ChronologyBranch[];
  branchesTruncated?: boolean;
  connections: ChronologyConnection[];
  continuity: ContinuitySummary;
  nodes: ChronologyNode[];
  total: number;
  limit: number;
  offset: number;
  matchingPending: boolean;
};

/** Reads one universe endpoint with optional cancellation. */
async function universeRequest<T>(
  url: string,
  signal?: AbortSignal,
): Promise<T> {
  const response = await authFetch(url, {
    signal,
    cache: "no-store",
  });

  if (!response.ok) {
    throw new Error(`Universe request failed: ${response.status}`);
  }

  return response.json() as Promise<T>;
}

/** Retrieves automatically classified fictional universes. */
export function getUniverses(signal?: AbortSignal) {
  return universeRequest<UniverseSummary[]>(
    "/api/universes",
    signal,
  );
}

/** Retrieves a bounded page of comics belonging to one universe. */
export function getUniverseBooks(
  id: string,
  search = "",
  limit = 48,
  offset = 0,
  signal?: AbortSignal,
) {
  const query = new URLSearchParams({
    search,
    limit: String(limit),
    offset: String(offset),
  });

  return universeRequest<UniverseBooksResult>(
    `/api/universes/${encodeURIComponent(id)}/books?${query}`,
    signal,
  );
}

/** Retrieves the known continuities of a fictional universe. */
export function getContinuities(
  id: string,
  signal?: AbortSignal,
) {
  return universeRequest<ContinuitySummary[]>(
    `/api/universes/${encodeURIComponent(id)}/continuities`,
    signal,
  );
}

/** Retrieves sourced fictional dates for one continuity. */
/** Server-side chronology browsing filter. */
export type ChronologyMode =
  | "chronology"
  | "collection";

export function getChronology(
  id: string,
  limit = 48,
  offset = 0,
  signal?: AbortSignal,
  mode?: ChronologyMode,
  covers = true,
) {
  const query = new URLSearchParams({
    limit: String(limit),
    offset: String(offset),
  });

  if (mode) query.set("mode", mode);
  if (!covers) query.set("covers", "0");
  return universeRequest<ChronologyResult>(
    `/api/continuities/${encodeURIComponent(id)}/chronology?${query}`,
    signal,
  );
}

/** A story arc from Metron and the entries it links, in arc order. */
export type ChronologyArc = {
  name: string;
  placements: string[];
};

/** How many issues of a timeline Metron has checked for story arcs. */
export type TimelineArcProgress = { issues: number; checked: number };

export function getTimelineArcProgress(id: string, signal?: AbortSignal) {
  return universeRequest<TimelineArcProgress>(
    `/api/continuities/${encodeURIComponent(id)}/arcs/progress`,
    signal,
  );
}

/** Asks Metron for the story arcs of every issue of a timeline. */
export async function lookupTimelineArcs(id: string): Promise<{ queued: number; issues: number }> {
  const response = await authFetch(
    `/api/continuities/${encodeURIComponent(id)}/arcs/lookup`,
    { method: "POST" },
  );
  if (!response.ok) throw new Error("Unable to ask Metron for story arcs");
  return response.json();
}

/** Story arcs that link entries of a continuity. */
export function getChronologyArcs(id: string, signal?: AbortSignal) {
  return universeRequest<ChronologyArc[]>(
    `/api/continuities/${encodeURIComponent(id)}/arcs`,
    signal,
  );
}

/** Explicitly documented relationship between fictional placements. */
export type ChronologyConnection = {
  id: string;
  fromPlacementId: string;
  toPlacementId: string;
  relationship:
    | "continues"
    | "prequel"
    | "sequel"
    | "tie_in"
    | "crossover"
    | "spin_off"
    | "alternate_universe"
    | "reading_order";
  sourceId: string;
  sourceReference: string;
  confidence: string;
  notes: string;
};

/** Owned issue or explicitly identified missing reading position. */
export type AutomaticReadingEntry = {
  publicationYear: number | null;
  bookId: string;
  title: string;
  position: string;
  missing: boolean;
  completed: boolean;
};

/** Metadata-derived reading suggestion, not fictional chronology. */
export type AutomaticReadingOrder = {
  startYear: number | null;
  endYear: number | null;
  dateBasis: string;
  id: string;
  name: string;
  publisher: string;
  kind: string;
  provenance: string;
  status: string;
  entries: AutomaticReadingEntry[];
  universeIds: string[];
  expectedCount: number | null;
  completedCount: number;
  missingCount: number;
  nextBookId: string;
  nextPosition: string;
  nextMissing: boolean;
};

/** Automatic reading suggestions for a fictional universe. */
export type AutomaticReadingOrdersResult = {
  events: AutomaticReadingOrder[];
  series: AutomaticReadingOrder[];
};

/** Retrieves metadata-derived reading orders only when requested. */
export function getAutomaticReadingOrders(
  universeId: string,
  signal?: AbortSignal,
) {
  return universeRequest<AutomaticReadingOrdersResult>(
    `/api/universes/${encodeURIComponent(universeId)}/reading-orders`,
    signal,
  );
}

/** External reading sequence with current local collection statistics. */
export type CuratedOrderSummary = {
  id: number;
  name: string;
  description: string;
  publisherHint: string;
  sourceName: string;
  sourceReference: string;
  sourceVersion: string;
  sourcePath: string;
  entryCount: number;
  matchedCount: number;
  completedCount: number;
  missingCount: number;
  unresolvedCount: number;
  nextPosition: number;
  nextBookId: string;
  nextStatus: string;
};

/** Server-paginated curated recommendations. */
export type CuratedOrdersResult = {
  orders: CuratedOrderSummary[];
  total: number;
  limit: number;
  offset: number;
  matchingPending: boolean;
};

/** One original source position and its local matching evidence. */
export type CuratedOrderEntry = {
  position: number;
  series: string;
  number: string;
  publicationYear: number | null;
  status: string;
  bookId: string;
  completed: boolean;
  evidence: string;
};

/** Paginated details for one curated reading order. */
export type CuratedOrderDetail = {
  order: CuratedOrderSummary;
  entries: CuratedOrderEntry[];
  total: number;
  limit: number;
  offset: number;
  matchingPending: boolean;
};

/** Retrieves a bounded page of relevant curated reading sequences. */
export function getCuratedOrders(
  universeId: string,
  search = "",
  limit = 24,
  offset = 0,
  signal?: AbortSignal,
) {
  const query = new URLSearchParams({
    search,
    limit: String(limit),
    offset: String(offset),
  });

  return universeRequest<CuratedOrdersResult>(
    `/api/universes/${encodeURIComponent(universeId)}/curated-orders?${query}`,
    signal,
  );
}

/** Retrieves original source positions without reordering them. */
export function getCuratedOrder(
  id: number,
  limit = 48,
  offset = 0,
  signal?: AbortSignal,
) {
  const query = new URLSearchParams({
    limit: String(limit),
    offset: String(offset),
  });

  return universeRequest<CuratedOrderDetail>(
    `/api/catalog/orders/${encodeURIComponent(id)}?${query}`,
    signal,
  );
}

/** A documented connection to another fictional reality. */
export type ChronologyBranch = {
  connection: ChronologyConnection;
  anchorPlacementId: string;
  targetPlacementId: string;
  targetContinuityId: string;
  targetContinuityName: string;
  targetUniverseId: string;
  targetCalendar: string;
  targetTitle: string;
  targetFictionalYear: number | null;
  targetDateLabel: string;
  targetPrecision: string;
  incoming: boolean;
};

/** Retrieves the exact chronology page containing a branch target. */
export function getAnchoredChronology(
  continuityId: string,
  anchorId: string,
  signal?: AbortSignal,
) {
  const query = new URLSearchParams({
    limit: "24",
    anchor: anchorId,
  });

  return universeRequest<ChronologyResult>(
    `/api/continuities/${encodeURIComponent(continuityId)}/chronology?${query}`,
    signal,
  );
}

/** Documented reality identity and catalog coverage. */
export type RealityLore = {
  franchise: string;
  designation: string;
  alternateName: string;
  description: string;
  characters: string[];
  keyPublication: string;
  sourceUrl: string;
  sourceTitle: string;
  reviewedAt: string;
};

export type RealitySummary = {
  artworkKey?: string;
  lore?: RealityLore;
  id: number;
  franchise: string;
  name: string;
  designation: string;
  publicationYear: number | null;
  publicationYearUncertain: boolean;
  issueCount: number;
};

/** Current local ownership of an original comic issue. */
export type RealityOwnership = {
  status: string;
  bookId: string;
  evidence: string;
  coverModified: number;
  coverSize: number;
  collectedEdition: boolean;
  completed: boolean;
  currentPage: number;
};

/** Catalog comic membership, independent of fictional dates. */
export type RealityIssue = {
  id: number;
  seriesId: number;
  series: string;
  number: string;
  startYear: number | null;
  publisher: string;
  publicationDate: string;
  ownership: RealityOwnership;
};

/** Bounded issue membership response. */
export type RealityIssuesResult = {
  realityId: number;
  issues: RealityIssue[];
  total: number;
  limit: number;
  offset: number;
};

/** Largest page the server returns. */
const REALITY_PAGE = 200;

/** Loads all documented realities of one supported franchise. */
export async function getRealities(
  franchise: string,
  signal?: AbortSignal,
): Promise<RealitySummary[]> {
  const result: RealitySummary[] = [];

  for (;;) {
    const query = new URLSearchParams({
      franchise,
      limit: String(REALITY_PAGE),
      offset: String(result.length),
    });
    const page = await universeRequest<RealitySummary[]>(
      `/api/realities?${query}`,
      signal,
    );

    result.push(...page);
    if (page.length < REALITY_PAGE) return result;
  }
}

/** Loads associated comics with current local ownership. */
export function getRealityIssues(
  id: number,
  limit = 48,
  offset = 0,
  signal?: AbortSignal,
) {
  const query = new URLSearchParams({
    limit: String(limit),
    offset: String(offset),
  });

  return universeRequest<RealityIssuesResult>(
    `/api/realities/${encodeURIComponent(id)}/issues?${query}`,
    signal,
  );
}

/** Individual story description within an original issue. */
export type SynopsisStory = {
  number: number;
  title: string;
  synopsis: string;
};

/** Source-attributed original issue description. */
export type IssueSynopsis = {
  pageId: number;
  revisionId: number;
  articleTitle: string;
  series: string;
  issueNumber: string;
  publicationYear: number;
  releaseDate: string;
  sourceUrl: string;
  source: string;
  stories: SynopsisStory[];
};

/** Optional offline description lookup response. */
export type SynopsisResult = {
  status:
    | "catalog_supported"
    | "unavailable"
    | "missing"
    | "ambiguous"
    | "uncertain"
    | "unsupported"
    | "insufficient_identity";
  issue?: IssueSynopsis;
};

/** Retrieves a synopsis only for the selected placement. */
export function getChronologySynopsis(
  placementId: string,
  signal?: AbortSignal,
) {
  return universeRequest<SynopsisResult>(
    `/api/chronology/${encodeURIComponent(placementId)}/synopsis`,
    signal,
  );
}

/** Current original issue location and archive fingerprint. */
export type ChronologyIssueLocation = {
  status:
    | "unresolved"
    | "pending"
    | "ambiguous"
    | "conflicting_evidence"
    | "standalone"
    | "located";
  bookId?: string;
  pageStart: number | null;
  coverPage: number | null;
  evidence?: string;
  collectedEdition: boolean;
  sourceModified: number;
  sourceSize: number;
};

/** Retrieves page evidence for one selected chronology placement. */
export function getChronologyLocation(
  placementId: string,
  signal?: AbortSignal,
) {
  return universeRequest<ChronologyIssueLocation>(
    `/api/chronology/${encodeURIComponent(placementId)}/location`,
    signal,
  );
}
