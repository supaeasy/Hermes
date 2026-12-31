import { useEffect, useState } from "react";
import { authFetch } from "./authSession";

// Loading published covers costs requests at the Grand Comics Database,
// so it is switched on for the current visit only.
let enabled = false;
let pending = 0;
const listeners = new Set<() => void>();

function changed() {
  listeners.forEach(listener => listener());
}

/** Switches cover loading on or off; off cancels all loading covers. */
export function setCatalogCovers(on: boolean) {
  enabled = on;
  if (!on) pending = 0;
  changed();
}

/** Counts covers that are being loaded. */
export function catalogCoverStarted(): () => void {
  pending++;
  changed();

  let done = false;
  return () => {
    if (done) return;
    done = true;
    pending = Math.max(0, pending - 1);
    changed();
  };
}

/** Whether covers are loaded and how many are on their way. */
export function useCatalogCovers(): { enabled: boolean; pending: number } {
  const [, setRevision] = useState(0);

  useEffect(() => {
    const listener = () => setRevision(value => value + 1);
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  }, []);

  return { enabled, pending };
}

/** Address of the published cover of a catalog issue. Cached covers
 * come from the server only and cost no request elsewhere. */
export function catalogCoverURL(issueId: number, cachedOnly = false): string {
  return `/api/catalog/issues/${issueId}/cover${cachedOnly ? "?cached=1" : ""}`;
}

/** A catalog issue the library does not contain. */
export type CatalogIssue = {
  catalogIssueId: number;
  number: string;
  title: string;
  date: string;
  isbn: string;
};

/** Issues of the catalog series a local series belongs to. */
export type MissingIssues = {
  series: { id: number; name: string; publisher: string; startYear: number | null; language: string };
  total: number;
  missing: CatalogIssue[];
};

/** Returns null when the series is not identified in the catalog. */
export async function getMissingIssues(
  seriesId: string,
  signal?: AbortSignal,
): Promise<MissingIssues | null> {
  const response = await authFetch(
    `/api/series/${encodeURIComponent(seriesId)}/missing`,
    { signal },
  );

  if (response.status === 404 || response.status === 409) {
    return null;
  }

  if (!response.ok) {
    throw new Error("Unable to list missing issues");
  }

  return response.json();
}
