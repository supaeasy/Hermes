import type { ReaderPreferences } from "./readerPreferences";

/**
 * Computes a fixed spread, clamping the current page and optionally isolating the cover.
 * @param page - One-based current page.
 * @param total - Book length.
 * @param preferences - Layout options.
 * @returns Logical page order, or empty for an empty book.
 */
export function getSpread(
  page: number,
  total: number,
  preferences: ReaderPreferences
): number[] {
  if (total < 1) return [];

  const current = Math.max(1, Math.min(total, page));

  if (preferences.layout !== "double") {
    return [current];
  }

  if (preferences.coverFirst && current === 1) {
    return [1];
  }

  const offset = preferences.coverFirst ? 2 : 1;
  const start = offset + Math.floor((current - offset) / 2) * 2;
  const pages = [start];

  if (start + 1 <= total) {
    pages.push(start + 1);
  }

  return pages;
}

/**
 * Advances past the current fixed spread without exceeding the book length.
 * @param page - Current page.
 * @param total - Book length.
 * @param preferences - Layout options.
 * @returns Next one-based page.
 */
export function nextSpread(
  page: number,
  total: number,
  preferences: ReaderPreferences
): number {
  const pages = getSpread(page, total, preferences);

  if (!pages.length) return 1;

  return Math.min(total, pages[pages.length - 1] + 1);
}

/**
 * Finds the start of the preceding fixed spread, bounded at page one.
 * @param page - Current page.
 * @param total - Book length.
 * @param preferences - Layout options.
 * @returns Previous one-based page.
 */
export function previousSpread(
  page: number,
  total: number,
  preferences: ReaderPreferences
): number {
  const pages = getSpread(page, total, preferences);

  if (!pages.length || pages[0] <= 1) return 1;

  const previous = getSpread(
    pages[0] - 1,
    total,
    preferences
  );

  return previous[0] || 1;
}

/**
 * Decides what a tap on the page does: the outer thirds turn the page,
 * the middle shows or hides the controls.
 * @param position - Horizontal position from 0 (left) to 1 (right).
 * @param preferences - Reading direction.
 */
export function tapAction(
  position: number,
  preferences: ReaderPreferences
): "forward" | "backward" | "controls" {
  if (position >= 1 / 3 && position <= 2 / 3) return "controls";

  return (position > 0.5) === (preferences.direction !== "rtl")
    ? "forward"
    : "backward";
}

/**
 * Decides whether a finished finger movement was a swipe that turns the page.
 * @param dx - Horizontal way in pixels, positive to the right.
 * @param dy - Vertical way in pixels.
 * @param milliseconds - Duration of the movement.
 * @param preferences - Reading direction.
 * @returns Reading movement, or null for a tap, a scroll or a slow drag.
 */
export function swipeAction(
  dx: number,
  dy: number,
  milliseconds: number,
  preferences: ReaderPreferences
): "forward" | "backward" | null {
  if (
    milliseconds > 700 ||
    Math.abs(dx) < 60 ||
    Math.abs(dx) < Math.abs(dy) * 1.5
  ) return null;

  return (dx < 0) === (preferences.direction !== "rtl")
    ? "forward"
    : "backward";
}

/**
 * Copies the logical spread and reverses it for RTL display.
 * @param pages - Logical page numbers.
 * @param preferences - Reading direction.
 * @returns New array in visual order.
 */
export function visualOrder(
  pages: number[],
  preferences: ReaderPreferences
): number[] {
  return preferences.direction === "rtl"
    ? [...pages].reverse()
    : [...pages];
}
