import { authFetch } from "./authSession";
import type { Book } from "./api";

/** Supported reading timeline categories. */
export type TimelineKind =
  | "custom"
  | "story_arc"
  | "crossover"
  | "chronological";

/** Origin of a persistent reading timeline. */
export type TimelineSource =
  | "manual"
  | "metadata"
  | "imported";

/** Editable timeline metadata. */
export type TimelineInput = {
  name: string;
  description: string;
  publisher: string;
  kind: TimelineKind;
};

/** Persistent reading universe metadata. */
export type ReadingTimeline = TimelineInput & {
  id: string;
  source: TimelineSource;
  createdAt: number;
  updatedAt: number;
};

/** Timeline browsing information and live reading statistics. */
export type TimelineSummary = ReadingTimeline & {
  entryCount: number;
  completedCount: number;
  missingCount: number;
  connectionCount: number;
};

/** Editable owned-book or missing-issue reference. */
export type TimelineEntryInput = {
  bookId: string | null;
  title: string;
  seriesName: string;
  issueNumber: string;
  publisher: string;
  publicationYear: number | null;
  notes: string;
  optional: boolean;
};

/** Ordered reading entry with current book availability. */
export type TimelineEntry = TimelineEntryInput & {
  id: string;
  timelineId: string;
  position: number;
  missing: boolean;
  book: Book | null;
};

/** Supported explicit story relationships. */
export type TimelineRelationship =
  | "continues"
  | "prequel"
  | "sequel"
  | "tie_in"
  | "crossover"
  | "spin_off"
  | "alternate_universe";

/** Provenance of a relationship, not proof of fictional chronology. */
export type TimelineProvenance =
  | "manual"
  | "curated"
  | "metadata";

/** User-defined relationship creation fields. */
export type TimelineConnectionInput = {
  fromEntryId: string;
  toEntryId: string;
  relationship: TimelineRelationship;
  provenance: "manual";
  sourceReference: string;
  confirmed: boolean;
  notes: string;
};

/** Stored relationship between two timeline entries. */
export type TimelineConnection = Omit<
  TimelineConnectionInput,
  "provenance"
> & {
  id: string;
  timelineId: string;
  provenance: TimelineProvenance;
};

/** Complete reading universe with ordered entries and progress. */
export type TimelineDetail = ReadingTimeline & {
  entries: TimelineEntry[];
  connections: TimelineConnection[];
  entryCount: number;
  completedCount: number;
  missingCount: number;
  nextEntryId: string;
};

/** Locally discovered story arc requiring user review. */
export type StoryArcSuggestion = {
  name: string;
  publisher: string;
  bookIds: string[];
  bookCount: number;
  seriesCount: number;
  provenance: "metadata";
};

/** Metadata-derived issue position within a suggested reading order. */
export type LocalReadingOrderEntry = {
  bookId: string;
  title: string;
  position: string;
};

/** Suggested reading order with possible gaps and conflicts. */
export type LocalReadingOrder = {
  name: string;
  publisher: string;
  kind: "alternate_series" | "story_arc";
  provenance: "metadata";
  entries: LocalReadingOrderEntry[];
  expectedCount: number | null;
  missingPositions: number[] | null;
  conflicting: boolean;
};

/** Identifier returned after creating a timeline entry or relationship. */
type CreatedItem = {
  id: string;
};

/** Base endpoint for all reading universe requests. */
const TIMELINES_URL = "/api/timelines";

/**
 * Preserves HTTP status information for conflict handling
 * and displays safe error messages supplied by Hermes.
 */
export class TimelineApiError extends Error {
  constructor(
    public readonly status: number,
    message: string
  ) {
    super(message);
    this.name = "TimelineApiError";
  }
}

/** Sends a timeline request and validates its HTTP status. */
async function timelineResponse(
  url: string,
  options?: RequestInit
): Promise<Response> {
  const response = await authFetch(url, {
    cache: "no-store",
    ...options,
  });

  if (!response.ok) {
    let message = `Timeline request failed: ${response.status}`;

    try {
      const result = await response.json();

      if (typeof result?.error === "string") {
        message = result.error;
      }
    } catch {
      // Retain the safe fallback error message.
    }

    throw new TimelineApiError(response.status, message);
  }

  return response;
}

/** Retrieves a successful JSON response. */
async function timelineJSON<T>(
  url: string,
  options?: RequestInit
): Promise<T> {
  const response = await timelineResponse(url, options);
  return response.json() as Promise<T>;
}

/** Sends a mutation expecting an empty HTTP 204 response. */
async function timelineEmpty(
  url: string,
  options: RequestInit
): Promise<void> {
  await timelineResponse(url, options);
}

/** Builds an encoded endpoint for a specific reading timeline. */
function timelinePath(id: string): string {
  return `${TIMELINES_URL}/${encodeURIComponent(id)}`;
}

/** Creates JSON mutation options for timeline requests. */
function jsonMutation(
  method: "POST" | "PUT",
  input: unknown
): RequestInit {
  return {
    method,
    headers: {
      "Content-Type": "application/json",
    },
    body: JSON.stringify(input),
  };
}

/** Lists reading timelines with bounded pagination. */
export function getTimelines(
  limit = 100,
  offset = 0,
  signal?: AbortSignal
): Promise<TimelineSummary[]> {
  const params = new URLSearchParams({
    limit: String(limit),
    offset: String(offset),
  });

  return timelineJSON<TimelineSummary[]>(
    `${TIMELINES_URL}?${params}`,
    { signal }
  );
}

/** Retrieves one complete reading timeline. */
export function getTimeline(
  id: string,
  signal?: AbortSignal
): Promise<TimelineDetail> {
  return timelineJSON<TimelineDetail>(
    timelinePath(id),
    { signal }
  );
}

/** Creates a manually defined reading timeline. */
export function createTimeline(
  input: TimelineInput
): Promise<ReadingTimeline> {
  return timelineJSON<ReadingTimeline>(
    TIMELINES_URL,
    jsonMutation("POST", input)
  );
}

/** Updates descriptive timeline metadata. */
export function updateTimeline(
  id: string,
  input: TimelineInput
): Promise<ReadingTimeline> {
  return timelineJSON<ReadingTimeline>(
    timelinePath(id),
    jsonMutation("PUT", input)
  );
}

/** Deletes a timeline without modifying source comics. */
export function deleteTimeline(id: string): Promise<void> {
  return timelineEmpty(
    timelinePath(id),
    { method: "DELETE" }
  );
}

/** Appends an owned book or missing issue. */
export function addTimelineEntry(
  id: string,
  input: TimelineEntryInput
): Promise<CreatedItem> {
  return timelineJSON<CreatedItem>(
    `${timelinePath(id)}/entries`,
    jsonMutation("POST", input)
  );
}

/** Edits or relinks an existing entry while preserving its identity. */
export function updateTimelineEntry(
  id: string,
  entryId: string,
  input: TimelineEntryInput
): Promise<void> {
  return timelineEmpty(
    `${timelinePath(id)}/entries/${encodeURIComponent(entryId)}`,
    jsonMutation("PUT", input)
  );
}

/** Removes an entry and its associated timeline relationships. */
export function removeTimelineEntry(
  id: string,
  entryId: string
): Promise<void> {
  return timelineEmpty(
    `${timelinePath(id)}/entries/${encodeURIComponent(entryId)}`,
    { method: "DELETE" }
  );
}
