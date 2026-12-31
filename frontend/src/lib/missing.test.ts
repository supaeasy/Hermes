import { afterEach, expect, it } from "vitest";
import { setLanguage } from "../i18n/language";
import {
  issueDate, issueRanges, missingRows, missingText, searchLink, validSearchPage, type MissingOverview,
} from "./missing";

afterEach(() => setLanguage("en"));

it("writes dates as precisely as the catalog knows them", () => {
  expect(["1999-08-00", "2022-06-21", "1987-00-00", ""].map(issueDate))
    .toEqual(["August 1999", "June 21, 2022", "1987", ""]);

  setLanguage("de");
  expect(issueDate("2022-06-21")).toBe("21. Juni 2022");
});

it("shortens issue numbers", () => {
  expect(issueRanges(["14", "15", "16", "16.1", "17", "19"])).toBe("#14–16, 16.1, 17, 19");
  expect(issueRanges(["99", "100", "0", "1"])).toBe("#99–100, 0–1");
  expect(issueRanges(["[nn]"])).toBe("");
});

const overview: MissingOverview = {
  series: [
    {
      series: { id: 1, name: "Batman / Superman: World's Finest", publisher: "DC", startYear: 2022, language: "en" },
      total: 5,
      missing: [1, 2, 3].map(id => ({ catalogIssueId: id, number: `${id}`, title: "", date: "", isbn: "" })),
    },
    {
      series: { id: 2, name: "Spawn", publisher: "Panini Deutschland", startYear: 2007, language: "de" },
      total: 9,
      missing: [{ catalogIssueId: 9, number: "87", title: "", date: "", isbn: "" }],
    },
  ],
  arcs: [{
    name: "Trinity War", total: 4,
    missing: [
      { series: "Pandora", startYear: 2013, number: "1", date: "", catalogIssueId: 3 },
      { series: "Pandora", startYear: 2013, number: "2", date: "", catalogIssueId: 0 },
      { series: "Aquaman", startYear: 2011, number: "17", date: "", catalogIssueId: 0 },
    ],
  }],
  editions: [
    { catalogIssueId: 20, series: "Finest", startYear: 2023, number: "[nn]", publisher: "Panini Deutschland", isbn: "", date: "", originals: [3] },
    { catalogIssueId: 21, series: "Finest", startYear: 2023, number: "1", publisher: "Dino Verlag", isbn: "978", date: "2023-05-23", originals: [1, 2, 77] },
  ],
  complete: 0,
  unmatched: 0,
};

it("lists the smallest gaps first, with search terms and German editions", () => {
  const { series, arcs } = missingRows(overview);

  expect(series.map(row => row.title)).toEqual(["Spawn (2007)", "Batman / Superman: World's Finest (2022)"]);
  expect(series[0].issues[0].term).toBe("Spawn 87 Panini");
  expect(series[1].issues[0].term).toBe("Batman Superman World's Finest 1 2022");
  expect(series[1].editions.map(({ title, term, holds }) => [title, term, holds])).toEqual([
    ["Finest (2023) #1 · Dino", "978", "#1–2"],
    ["Finest (2023) · Panini", "Finest Panini", "#3"],
  ]);

  expect(arcs[0].gaps).toBe("Pandora (2013) #1–2, Aquaman (2011) #17");
  expect(arcs[0].editions.map(edition => edition.holds)).toEqual(["Pandora #1"]);
  expect(missingText(series)).toBe("Spawn (2007): #87\nBatman / Superman: World's Finest (2022): #1–3");
});

it("names the title of an issue and shortens the publisher", () => {
  const { series } = missingRows({
    ...overview, arcs: [], editions: [], series: [{
      series: { id: 3, name: "Lustiges Taschenbuch", publisher: "Egmont Ehapa", startYear: 1967, language: "de" },
      total: 2, missing: [{ catalogIssueId: 1, number: "61", title: "Ohne Donald geht es nicht", date: "", isbn: "" }],
    }],
  });

  expect(series[0].issues[0]).toMatchObject({ name: "Ohne Donald geht es nicht", term: "Lustiges Taschenbuch 61 Ehapa" });
});

it("opens only websites with a place for the term", () => {
  expect(validSearchPage("https://example.com/?q={q}")).toBe(true);
  expect(validSearchPage("https://example.com/")).toBe(false);
  expect(validSearchPage("javascript:alert('{q}')")).toBe(false);
  expect(searchLink("https://example.com/?q={q}", "A & $& 1")).toBe("https://example.com/?q=A%20%26%20%24%26%201");
});
