import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it } from "vitest";
import { setLanguage } from "../i18n/language";
import type { NextRead } from "../lib/api";
import { NextChoices } from "./NextComics";

afterEach(() => setLanguage("en"));

const next = (name: string, format = "cbz", completed = false): NextRead => ({
  name,
  book: {
    id: name, title: `${name} #2`, relativePath: "x", format,
    size: 1, modified: 1, pageCount: 1, currentPage: 0, completed,
  },
});

const show = (arcs: NextRead[], series: NextRead | null) =>
  renderToStaticMarkup(<NextChoices arcs={arcs} series={series} busy={false} onOpen={() => {}} />);

it("offers every story arc, then the series", () => {
  setLanguage("de");
  const html = show([next("Zero Hour"), next("Genesis", "cbz", true)], next("Flash"));

  expect(html.match(/<button/g)).toHaveLength(3);
  expect(html.match(/Weiter im Handlungsbogen/g)).toHaveLength(2);
  expect(html.match(/Schon gelesen/g)).toHaveLength(1);
  expect(html.indexOf("Weiter in der Serie")).toBeGreaterThan(html.indexOf("Genesis #2"));
});

it("says so when nothing readable follows", () => {
  expect(show([], null)).toContain("no comic that follows");
  expect(show([next("Zero Hour", "epub")], null)).not.toContain("<button");
});
