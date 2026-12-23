import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it } from "vitest";
import { setLanguage, translate } from "../i18n/language";
import type { Book, OriginalCandidate } from "../lib/api";
import { clearSession, startSession } from "../lib/authSession";
import BookCard from "./BookCard";
import { OriginalRow, basisLabel, imprintPages, issueDate } from "./OriginalsDialog";

afterEach(() => {
  clearSession();
  setLanguage("en");
});

const book: Book = {
  id: "b", title: "The Dark Knight #24", relativePath: "x.cbr", format: "cbr",
  size: 1, modified: 1, pageCount: 0, currentPage: 0, completed: false,
};

const card = (originals?: Book["originals"]) =>
  renderToStaticMarkup(<BookCard book={{ ...book, originals }} onOpen={() => {}} onProgressChange={() => {}} />);

it("tells administrators which comics have no originals", () => {
  startSession({ id: "r", username: "r", role: "reader" }, "csrf", {});
  expect(card("missing")).not.toContain("Originals missing");

  startSession({ id: "a", username: "a", role: "admin" }, "csrf", {});
  expect(card("missing")).toContain("Originals missing");
  expect(card("pending")).toContain("Search pending");
  expect(card()).not.toContain("originals-open");
});

it("explains every suggestion in both languages", () => {
  const issue: OriginalCandidate = {
    issueId: 1, name: "Nightwing (2011) #22", date: "2013-09-00", basis: "follows", neighbour: "23", suggested: true,
  };

  expect(basisLabel(issue)).toBe("Follows your issue 23");
  expect(issueDate(issue.date)).toBe("September 2013");
  expect(issueDate("2013-00-00")).toBe("2013");
  expect(issueDate("")).toBe("");

  setLanguage("de");
  for (const basis of ["follows", "precedes", "estimate", "title", "double"] as const) {
    const label = basisLabel({ ...issue, basis });
    expect(translate(label)).not.toBe(label);
  }
  expect(issueDate("2013-10-00")).toBe("Oktober 2013");
});

it("shows the pages after the cover and at the end", () => {
  expect(imprintPages(52)).toEqual([2, 3, 4, 5, 6, 7, 8, 9, 49, 50, 51, 52]);
  expect(imprintPages(6)).toEqual([2, 3, 4, 5, 6]);
});

it("does not offer a linked issue again", () => {
  const row = (linked: boolean) => renderToStaticMarkup(
    <OriginalRow
      issue={{ issueId: 1, name: "Nightwing (2011) #22", date: "", basis: "", neighbour: "", suggested: false }}
      linked={linked} chosen={false} busy={false} onToggle={() => {}}
    />);

  expect(row(true)).toMatch(/disabled="">✓ Linked/);
  expect(row(false)).toContain("+ Choose");
  expect(row(false)).not.toContain("disabled");
});
