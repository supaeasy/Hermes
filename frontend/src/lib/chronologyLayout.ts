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

/** Formats a sourced placement date without inventing missing information. */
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

    if (node.precision === "relative") {
      return "Relative chronology";
    }

    return "Fictional date unknown";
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
