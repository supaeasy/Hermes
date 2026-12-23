import type { ChronologyNode } from "./universeApi";

/** Formats fictional calendar years independently of publication dates. */
export function formatFictionalYear(
  year: number,
  calendar: string,
): string {
  if (calendar === "bby_aby") {
    if (year < 0) return `${Math.abs(year)} BBY`;
    if (year > 0) return `${year} ABY`;

    return "0 BBY / ABY";
  }

  if (calendar === "gregorian") {
    if (year < 0) return `${Math.abs(year)} BCE`;
    if (year === 0) return "Year 0";
    return `${year} CE`;
  }

  return `Year ${year}`;
}

/** Formats a sourced placement date; empty when none is known. */
export function formatPlacementDate(
  node: ChronologyNode,
  calendar: string,
): string {
  if (node.dateLabel.trim()) {
    return node.dateLabel;
  }

  const start = node.fictionalStartYear;
  const end = node.fictionalEndYear;

  if (start === null) {
    if (node.precision === "era") {
      return "Documented era";
    }

    return "";
  }

  const first = formatFictionalYear(start, calendar);

  if (end !== null && end !== start) {
    return `${first} - ${formatFictionalYear(end, calendar)}`;
  }

  if (node.precision === "approximate") {
    return `Approx. ${first}`;
  }

  return first;
}

/** Series with at least one issue in the library, in story order. */
export function ownedSeries(nodes: ChronologyNode[]): Set<string> {
  return new Set(
    nodes.filter(node => node.bookId && node.seriesName).map(node => node.seriesName),
  );
}

/**
 * Entries of other series that share one station of the line map with
 * the given entry. Empty when its series has a line of its own.
 */
export function otherSeriesStation(nodes: ChronologyNode[], id: string): ChronologyNode[] {
  const owned = ownedSeries(nodes);
  const other = (index: number) => index in nodes && !owned.has(nodes[index].seriesName);
  let first = nodes.findIndex(node => node.id === id);

  if (!other(first)) return [];

  let last = first;
  while (other(first - 1)) first--;
  while (other(last + 1)) last++;

  return nodes.slice(first, last + 1);
}

/** Splits entries into runs of the same series, keeping their order. */
export function seriesRuns(nodes: ChronologyNode[]): ChronologyNode[][] {
  const runs: ChronologyNode[][] = [];

  for (const node of nodes) {
    const last = runs[runs.length - 1];
    if (last && last[0].seriesName === node.seriesName) last.push(node);
    else runs.push([node]);
  }

  return runs;
}

/** Issue numbers of a run, such as "#101–106" or "#1, 3, 7". */
export function issueRange(run: ChronologyNode[]): string {
  const numbers = run.map(node => node.issueNumber).filter(Boolean);
  if (numbers.length === 0) return "";

  const consecutive = numbers.length > 1 &&
    numbers.every((number, index) => Number(number) === Number(numbers[0]) + index);

  return `#${consecutive ? `${numbers[0]}–${numbers[numbers.length - 1]}` : numbers.join(", ")}`;
}

/** Colors of story arcs, in their order. */
export const ARC_COLORS = ["#f5c344", "#6bd69c", "#ff9a52", "#39baff", "#e7699c", "#b98cff"];
