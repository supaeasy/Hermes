import { describe, expect, it } from "vitest";
import type { ChronologyNode } from "./universeApi";

import {
  formatFictionalYear,
  formatPlacementDate,
  issueRange,
  otherSeriesStation,
  seriesRuns,
} from "./chronologyLayout";

/** Constructs a synthetic chronology fixture for layout tests. */
function node(
  id: string,
  year: number | null,
): ChronologyNode {
  return {
    id,
    title: id,
    seriesName: "Example",
    issueNumber: "1",
    publisher: "",
    eraId: null,
    fictionalStartYear: year,
    fictionalEndYear: null,
    dateLabel: "",
    relativeOrder: null,
    precision: year === null ? "unknown" : "exact",
    confidence: "supported",
    sourceId: "fixture",
    sourceName: "Synthetic fixture",
    sourceKind: "curated",
    sourceVersion: "1",
    sourceReference: "",
    matchStatus: "missing",
    bookId: null,
    coverModified: 0,
    coverSize: 0,
    completed: false,
    currentPage: 0,
    notes: "",
  };
}

describe("fictional chronology layout", () => {
  it("formats fictional calendars", () => {
    expect(formatFictionalYear(-19, "bby_aby")).toBe("19 BBY");
    expect(formatFictionalYear(4, "bby_aby")).toBe("4 ABY");
    expect(formatFictionalYear(0, "bby_aby")).toBe("0 BBY / ABY");
  });

  it("preserves source date labels", () => {
    const entry = node("example", null);
    entry.dateLabel = "During the Clone Wars";

    expect(formatPlacementDate(entry, "bby_aby"))
      .toBe("During the Clone Wars");
  });

  it("preserves documented date ranges", () => {
    const entry = node("range", -22);
    entry.fictionalEndYear = -19;
    entry.precision = "range";

    expect(formatPlacementDate(entry, "bby_aby"))
      .toBe("22 BBY - 19 BBY");
  });

  it("does not invent a date for undated stories", () => {
    expect(formatPlacementDate(node("unknown", null), "relative"))
      .toBe("");
  });

  it("labels approximate dates", () => {
    const entry = node("approximate", -10);
    entry.precision = "approximate";

    expect(formatPlacementDate(entry, "bby_aby"))
      .toBe("Approx. 10 BBY");
  });

  it("lists the issues behind a station of other series", () => {
    const entry = (id: string, seriesName: string, issueNumber: string, bookId: string | null = null) =>
      ({ ...node(id, null), seriesName, issueNumber, bookId });
    const nodes = [
      entry("a", "Other", "1"),
      entry("b", "Owned", "1", "book"),
      entry("c", "Nightwing", "101"),
      entry("d", "Nightwing", "102"),
      entry("e", "Booster Gold", "8"),
      entry("f", "Nightwing", "105"),
      entry("g", "Owned", "2"),
    ];

    const station = otherSeriesStation(nodes, "d");
    expect(station.map(item => item.id)).toEqual(["c", "d", "e", "f"]);
    expect(seriesRuns(station).map(issueRange)).toEqual(["#101–102", "#8", "#105"]);
    expect(issueRange([nodes[2], nodes[5]])).toBe("#101, 105");

    // A missing issue of an owned series belongs to its own line.
    expect(otherSeriesStation(nodes, "g")).toEqual([]);
    expect(otherSeriesStation(nodes, "unknown")).toEqual([]);
  });
});
