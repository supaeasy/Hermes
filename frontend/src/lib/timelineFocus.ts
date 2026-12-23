import { authFetch } from "./authSession";
import { writeUniversePreference } from "./universePreferences";

/** Where a comic stands in one continuity. */
export type BookTimeline = {
  universeId: string;
  continuityId: string;
  continuityName: string;
  placementId: string;
  title: string;
};

/** The event that opens the reading universe at a comic. */
export const TIMELINE_FOCUS_EVENT = "hermes-timeline-focus";

let pending: BookTimeline | null = null;

/** Lists the continuities a comic appears in. */
export async function getBookTimelines(bookId: string): Promise<BookTimeline[]> {
  const response = await authFetch(`/api/books/${encodeURIComponent(bookId)}/timelines`);
  if (!response.ok) throw new Error("Unable to find the comic in a timeline");
  return response.json();
}

/** Opens the timeline grid at the entry of a comic. */
export function showInTimeline(target: BookTimeline) {
  pending = target;
  writeUniversePreference("selected", target.universeId);
  writeUniversePreference(`continuity.${target.universeId}`, target.continuityId);
  writeUniversePreference("layout", "grid");
  window.dispatchEvent(new Event(TIMELINE_FOCUS_EVENT));
}

/** Returns the entry to show once, if it belongs to this continuity. */
export function takeTimelineFocus(continuityId: string): string {
  if (pending?.continuityId !== continuityId) return "";

  const id = pending.placementId;
  pending = null;
  return id;
}

/** The event that opens a series; its way back leads to the timeline. */
export const TIMELINE_SERIES_EVENT = "hermes-timeline-series";

/** Opens the series of a comic from the timeline. */
export function showSeries(seriesId: string) {
  window.dispatchEvent(new CustomEvent(TIMELINE_SERIES_EVENT, { detail: seriesId }));
}
