import { authFetch, preferenceStorage } from "./authSession";
import { currentLanguage } from "../i18n/language";
import type { MissingIssues } from "./catalogCovers";

/** Everything the library lacks, compared with the comic catalog. */
export type MissingOverview = {
  series: MissingIssues[];
  arcs: {
    name: string;
    total: number;
    missing: { series: string; startYear: number; number: string; date: string; catalogIssueId: number }[];
  }[];
  /** German comics that reprint missing original issues. */
  editions: {
    catalogIssueId: number;
    series: string;
    startYear: number | null;
    number: string;
    publisher: string;
    isbn: string;
    date: string;
    originals: number[];
  }[];
  complete: number;
  unmatched: number;
};

/** One comic to look for. The term is an ISBN where there is one. */
export type WantedComic = { key: string; title: string; term: string; isbn: string; holds: string; name: string; date: string };

/** A series or story arc with gaps. */
export type MissingRow = {
  key: string;
  /** Catalog series, or 0 for a story arc. */
  seriesId: number;
  title: string;
  publisher: string;
  language: string;
  total: number;
  gaps: string;
  issues: WantedComic[];
  editions: WantedComic[];
};

export async function getMissingOverview(signal?: AbortSignal): Promise<MissingOverview> {
  const response = await authFetch("/api/missing", { signal });

  if (!response.ok) {
    const failure = await response.json().catch(() => null);
    throw new Error(failure?.error ?? "Unable to list missing issues");
  }

  return response.json();
}

/** Writes 1999-08-00 as "August 1999"; the catalog often knows no day. */
export function issueDate(date: string): string {
  const [year, month, day] = date.split("-").map(Number);

  if (!year) return "";
  if (!month || month > 12) return String(year);

  return new Intl.DateTimeFormat(currentLanguage(), {
    year: "numeric", month: "long", day: day ? "numeric" : undefined, timeZone: "UTC",
  }).format(Date.UTC(year, month - 1, day || 1));
}

const hasNumber = (number: string) => number !== "" && !/^\[?nn\]?$/i.test(number);

/** Shortens 1, 2, 3, 5 to #1–3, 5. */
export function issueRanges(numbers: string[]): string {
  const ranges: string[][] = [];

  for (const number of numbers.filter(hasNumber)) {
    const last = ranges.at(-1);

    if (last && /^\d+$/.test(number) && /^\d+$/.test(last[last.length - 1]) &&
        Number(number) === Number(last[last.length - 1]) + 1) {
      last[1] = number;
    } else {
      ranges.push([number]);
    }
  }

  return ranges.length ? `#${ranges.map(range => range.join("–")).join(", ")}` : "";
}

function withYear(series: string, year: number | null) {
  return year ? `${series} (${year})` : series;
}

function withNumber(series: string, number: string) {
  return hasNumber(number) ? `${series} #${number}` : series;
}

/** Search engines read some signs in titles as commands. */
function searchTerm(series: string, number: string, suffix: string) {
  return [series.replace(/[^\p{L}\p{N}'’&.]+/gu, " ").trim(), hasNumber(number) ? number : "", suffix]
    .filter(Boolean).join(" ");
}

const shortPublisher = (name: string) => name.replace(/^Egmont (?=Ehapa)| (Deutschland|Verlag|Publications)$/g, "");

/** Lists series and story arcs, those with the fewest gaps first. */
export function missingRows(overview: MissingOverview): { series: MissingRow[]; arcs: MissingRow[] } {
  const editionsOf = (missing: { catalogIssueId: number; label: string; number: string }[], byNumber: boolean) =>
    overview.editions
      .map(edition => ({
        edition,
        held: missing.filter(issue => issue.catalogIssueId > 0 && edition.originals.includes(issue.catalogIssueId)),
      }))
      .filter(({ held }) => held.length > 0)
      .sort((a, b) => b.held.length - a.held.length)
      .map(({ edition, held }): WantedComic => ({
        key: `edition-${edition.catalogIssueId}`,
        title: `${withNumber(withYear(edition.series, edition.startYear), edition.number)} · ${shortPublisher(edition.publisher)}`,
        term: edition.isbn || searchTerm(edition.series, edition.number, shortPublisher(edition.publisher)),
        isbn: edition.isbn,
        name: "",
        date: issueDate(edition.date),
        holds: byNumber ? issueRanges(held.map(issue => issue.number)) : held.map(issue => issue.label).join(", "),
      }));

  const byGaps = (a: MissingRow, b: MissingRow) =>
    a.issues.length - b.issues.length || a.title.localeCompare(b.title);

  return {
    series: overview.series.map(({ series, total, missing }): MissingRow => ({
      key: `series-${series.id}`,
      seriesId: series.id,
      title: withYear(series.name, series.startYear),
      publisher: series.publisher,
      language: series.language,
      total,
      gaps: issueRanges(missing.map(issue => issue.number)),
      issues: missing.map(issue => ({
        key: `issue-${issue.catalogIssueId}`,
        title: withNumber(series.name, issue.number),
        term: issue.isbn || searchTerm(series.name, issue.number,
          series.language === "de" ? shortPublisher(series.publisher) : String(series.startYear ?? "")),
        isbn: issue.isbn,
        name: issue.title,
        date: issueDate(issue.date),
        holds: "",
      })),
      editions: editionsOf(missing.map(issue => ({ ...issue, label: "" })), true),
    })).sort(byGaps),

    arcs: overview.arcs.map(({ name, total, missing }): MissingRow => {
      const numbers = new Map<string, string[]>();

      for (const issue of missing) {
        const title = withYear(issue.series, issue.startYear);
        numbers.set(title, [...numbers.get(title) ?? [], issue.number]);
      }

      return {
        key: `arc-${name}`,
        seriesId: 0,
        title: name,
        publisher: "",
        language: "",
        total,
        gaps: [...numbers].map(([title, list]) => `${title} ${issueRanges(list)}`.trim()).join(", "),
        issues: missing.map((issue, index) => ({
          key: `${index}`,
          title: withNumber(withYear(issue.series, issue.startYear), issue.number),
          term: searchTerm(issue.series, issue.number, String(issue.startYear)),
          isbn: "",
          name: "",
          date: issueDate(issue.date),
          holds: "",
        })),
        editions: editionsOf(missing.map(issue => ({
          ...issue, label: withNumber(issue.series, issue.number),
        })), false),
      };
    }).sort(byGaps),
  };
}

/** The rows as plain text, one line each. */
export function missingText(rows: MissingRow[]): string {
  return rows.map(row => `${row.title}: ${row.gaps || row.issues.length}`).join("\n");
}

const SEARCH_KEY = "hermes.missing.search";

/** Whether an address leads to a website and has a place for the term. */
export function validSearchPage(address: string): boolean {
  try {
    return /^https?:$/.test(new URL(address).protocol) && address.includes("{q}");
  } catch {
    return false;
  }
}

export function loadSearchPage(): string {
  const address = preferenceStorage.getItem(SEARCH_KEY) ?? "";
  return validSearchPage(address) ? address : "";
}

export function saveSearchPage(address: string) {
  preferenceStorage.setItem(SEARCH_KEY, address);
}

export function searchLink(address: string, term: string): string {
  return address.replaceAll("{q}", () => encodeURIComponent(term));
}

// shortcut: a preference holds 4096 characters, about 500 hidden series.
const HIDDEN_KEY = "hermes.missing.hidden";

export function loadHiddenSeries(): number[] {
  return (preferenceStorage.getItem(HIDDEN_KEY) ?? "").split(",").map(Number).filter(id => id > 0);
}

export function saveHiddenSeries(ids: number[]) {
  preferenceStorage.setItem(HIDDEN_KEY, ids.join(","));
}
