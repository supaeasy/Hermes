import { useEffect, useState } from "react";
import { authFetch } from "./authSession";
import { readUniversePreference, writeUniversePreference } from "./universePreferences";

const KEY = "catalogCovers";
const EVENT = "hermes-catalog-covers";

/** Whether covers of issues without a local cover are loaded. */
export function useCatalogCovers(): [boolean, (on: boolean) => void] {
  const [on, setOn] = useState(() => readUniversePreference(KEY) === "1");

  useEffect(() => {
    const changed = () => setOn(readUniversePreference(KEY) === "1");
    window.addEventListener(EVENT, changed);
    return () => window.removeEventListener(EVENT, changed);
  }, []);

  return [on, (value: boolean) => {
    writeUniversePreference(KEY, value ? "1" : "0");
    window.dispatchEvent(new Event(EVENT));
  }];
}

/** Address of the published cover of a catalog issue. */
export function catalogCoverURL(issueId: number): string {
  return `/api/catalog/issues/${issueId}/cover`;
}

/** A catalog issue the library does not contain. */
export type CatalogIssue = {
  catalogIssueId: number;
  number: string;
  date: string;
};

/** Issues of the catalog series a local series belongs to. */
export type MissingIssues = {
  series: { id: number; name: string; publisher: string; startYear: number | null };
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
