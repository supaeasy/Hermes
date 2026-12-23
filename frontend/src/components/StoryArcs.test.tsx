import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it } from "vitest";
import { setLanguage, translate } from "../i18n/language";
import type { Book } from "../lib/api";
import type { ChronologyNode } from "../lib/universeApi";
import BookCard from "./BookCard";
import ChronologyLines from "./ChronologyLines";
import { StoryArcTile } from "./StoryArcs";

afterEach(() => setLanguage("en"));

const book: Book = {
  id: "b", title: "Superman Sonderband #3", relativePath: "x.cbr", format: "cbr",
  size: 1, modified: 1, pageCount: 0, currentPage: 0, completed: false,
};

it("names the story arcs on the card of a comic", () => {
  const card = (storyArcs?: string[]) =>
    renderToStaticMarkup(<BookCard book={{ ...book, storyArcs }} onOpen={() => {}} onProgressChange={() => {}} />);

  expect(card(["The Final Night", "Genesis"]).match(/arc-open/g)).toHaveLength(2);
  expect(card(["The Final Night"])).toContain("The Final Night");
  expect(card()).not.toContain("arc-open");
});

it("greys out issues that are not owned and names the comic that holds one", () => {
  const tile = (books: Book[], series = "Superman") => renderToStaticMarkup(
    <StoryArcTile issue={{ series, startYear: 1987, number: series && "117", books }} onOpen={() => {}} />);

  expect(tile([])).toContain("chronology-grid-missing");
  expect(tile([])).not.toContain("<button");
  expect(tile([book])).not.toContain("chronology-grid-missing");
  expect(tile([book])).toContain("arc-book");
  expect(tile([{ ...book, title: "Superman #117" }])).not.toContain("arc-book");
  expect(tile([book], "")).not.toContain("arc-book");

  setLanguage("de");
  expect(translate("25 of 119 issues owned, 3 read")).toBe("25 von 119 Heften vorhanden, 3 gelesen");
});

it("ticks stations whose comics are all read", () => {
  const node = (id: string, seriesName: string, bookId: string | null, completed: boolean) =>
    ({ id, title: id, seriesName, bookId, completed, fictionalStartYear: null }) as ChronologyNode;

  const html = renderToStaticMarkup(
    <ChronologyLines
      nodes={[node("read", "A", "1", true), node("open", "A", "2", false), node("other", "B", null, false)]}
      arcs={[]} activeArc="" onToggleArc={() => {}} calendar="" selectedId="" onSelect={() => {}}
    />);

  expect(html.match(/chronology-lines-read/g)).toHaveLength(1);
  expect(html).toContain('aria-label="read (Completed)"');
});
