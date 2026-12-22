import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it } from "vitest";
import type { Book } from "../lib/api";
import { clearSession, startSession } from "../lib/authSession";
import BookCard from "./BookCard";
import { VersionRow } from "./VersionsDialog";

afterEach(clearSession);

const book: Book = {
  id: "b", title: "Wonder Woman #5", relativePath: "Library/DC/Wonder Woman #005 (2).cbr", format: "cbr",
  size: 1473999, modified: 1, pageCount: 0, currentPage: 0, completed: false, versions: 2,
};

const row = () => renderToStaticMarkup(<VersionRow book={book} busy={false} onRead={() => {}} onDelete={() => {}} />);
const card = (versions?: number) =>
  renderToStaticMarkup(<BookCard book={{ ...book, versions }} onOpen={() => {}} onProgressChange={() => {}} />);

it("shows the exact file and offers deletion to administrators only", () => {
  startSession({ id: "r", username: "r", role: "reader" }, "csrf", {});
  expect(row()).toContain("Wonder Woman #005 (2).cbr");
  expect(row()).toContain("1,473,999");
  expect(row()).not.toContain("Delete file");

  startSession({ id: "a", username: "a", role: "admin" }, "csrf", {});
  expect(row()).toContain("Delete file");
});

it("marks a stack on the card", () => {
  expect(card(2)).toContain("book-stack");
  expect(card()).not.toContain("book-stack");
});
