import { expect, it } from "vitest";
import type { Book, ImportedComic } from "../lib/api";
import { decisionFor, summary } from "./ImportDecisions";

const comic: ImportedComic = {
  book: { id: "new" } as Book,
  existing: [
    { book: { id: "old" } as Book, same: false },
    { book: { id: "twin" } as Book, same: true },
  ],
};

it("names the existing comic a decision is about", () => {
  expect(decisionFor(comic, "delete")).toEqual({ action: "delete", existing: "twin" });
  expect(decisionFor(comic, "add")).toEqual({ action: "add", existing: "" });
  expect(decisionFor({ ...comic, existing: comic.existing.slice(0, 1) }, "replace")).toEqual({ action: "replace", existing: "old" });
});

it("counts the decisions", () => {
  expect(summary([decisionFor(comic, "delete"), decisionFor(comic, "delete"), decisionFor(comic, "add")]))
    .toEqual({ delete: 2, add: 1, replace: 0 });
});
