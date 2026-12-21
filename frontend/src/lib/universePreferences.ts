import { preferenceStorage } from "./authSession";
const PREFIX = "hermes.universe.";

/** Reads a preference safely when browser storage is available. */
export function readUniversePreference(
  key: string,
  fallback = "",
): string {
  try {
    return preferenceStorage.getItem(PREFIX + key) ?? fallback;
  } catch {
    return fallback;
  }
}

/** Saves a preference without interrupting navigation. */
export function writeUniversePreference(
  key: string,
  value: string,
): void {
  try {
    preferenceStorage.setItem(PREFIX + key, value);
  } catch {
    // Navigation remains functional without persistent storage.
  }
}

/** Restores the last selected timeline browsing mode. */
export function readChronologyMode():
  "chronology" | "sequence" | "collection" {
  const value = readUniversePreference("mode");

  if (value === "sequence" || value === "collection") {
    return value;
  }

  return "chronology";
}
