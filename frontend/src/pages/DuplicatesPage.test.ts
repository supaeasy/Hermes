import { expect, it } from "vitest";
import type { Book } from "../lib/api";
import { canChoose, copies } from "./DuplicatesPage";

const book = (id: string) => ({ id }) as Book;
const group = [book("a"), book("b"), book("c")];

it("deletes only the copies and leaves out whole groups", () => {
  expect(copies([group, [book("d"), book("e")]], new Set(["d"]))).toEqual([
    { book: group[1], keep: group[0] },
    { book: group[2], keep: group[0] },
  ]);
});

it("always leaves one file of an issue", () => {
  expect(canChoose(group, "c", new Set(["a"]))).toBe(true);
  expect(canChoose(group, "c", new Set(["a", "b"]))).toBe(false);
  expect(canChoose(group, "b", new Set(["a", "b"]))).toBe(true);
});
