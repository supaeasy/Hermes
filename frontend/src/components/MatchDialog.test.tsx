import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import type { MatchCandidate } from "../lib/api";
import { CandidateRow } from "./MatchDialog";

const issue: MatchCandidate = {
  issueId: 7, series: "Batman / Superman", startYear: 2004, number: "20",
  title: "", publisher: "Panini Deutschland", date: "", language: "de", suggestedPage: 0,
};

const row = (changes: Partial<MatchCandidate> = {}) => renderToStaticMarkup(
  <CandidateRow bookId="b" issue={{ ...issue, ...changes }} busy={false} onAssign={() => {}} onReject={() => {}} />,
);

it("names the issue and leaves out what the catalog does not know", () => {
  expect(row()).toContain("Batman / Superman (2004) #20");
  expect(row()).toContain(">Panini Deutschland<");
  expect(row({ date: "2008-09-00" })).toContain("Panini Deutschland, 2008");
  expect(row({ startYear: null, number: "" })).toContain(">Batman / Superman<");
});

it("asks about a suggestion and shows the page that fits", () => {
  expect(row()).not.toContain("No, does not fit");

  const suggestion = row({ suggestedPage: 3 });
  expect(suggestion).toContain("Yes, this is it");
  expect(suggestion).toContain("No, does not fit");
  expect(suggestion).toContain("/api/books/b/page/3");
});
