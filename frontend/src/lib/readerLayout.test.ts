import { describe, it, expect } from "vitest";

import {
  getSpread,
  nextSpread,
  previousSpread,
  swipeAction,
  tapAction,
  visualOrder,
} from "./readerLayout";

import {
  defaultPreferences,
  type ReaderPreferences,
} from "./readerPreferences";

import {
  resolveSpread,
  isLandscape,
  type PageDimensions,
} from "./readerDimensions";

/**
 * Fixture for single-page layout tests.
 */
const single: ReaderPreferences = {
  ...defaultPreferences,
  layout: "single",
};

/**
 * Fixture for double-page layout tests with a standalone cover.
 */
const double: ReaderPreferences = {
  ...defaultPreferences,
  layout: "double",
  coverFirst: true,
};

describe("Single-page reading", () => {
  it("displays one page", () => {
    expect(getSpread(5, 100, single)).toEqual([5]);
  });

  it("advances one page", () => {
    expect(nextSpread(5, 100, single)).toBe(6);
  });

  it("returns one page", () => {
    expect(previousSpread(5, 100, single)).toBe(4);
  });

  it("respects book boundaries", () => {
    expect(nextSpread(100, 100, single)).toBe(100);
    expect(previousSpread(1, 100, single)).toBe(1);
  });
});

describe("Double-page reading", () => {
  it("displays the cover independently", () => {
    expect(getSpread(1, 100, double)).toEqual([1]);
  });

  it("pairs portrait pages", () => {
    expect(getSpread(2, 100, double)).toEqual([2, 3]);
  });

  it("preserves fixed spread alignment", () => {
    expect(getSpread(3, 100, double)).toEqual([2, 3]);
  });

  it("advances an entire spread", () => {
    expect(nextSpread(2, 100, double)).toBe(4);
  });

  it("returns an entire spread", () => {
    expect(previousSpread(4, 100, double)).toBe(2);
  });

  it("returns to the cover", () => {
    expect(previousSpread(2, 100, double)).toBe(1);
  });

  it("handles the final unpaired page", () => {
    expect(getSpread(100, 100, double)).toEqual([100]);
  });

  it("supports disabling cover-first", () => {
    expect(getSpread(1, 100, {
      ...double,
      coverFirst: false,
    })).toEqual([1, 2]);
  });

  it("handles a one-page book", () => {
    expect(getSpread(1, 1, double)).toEqual([1]);
  });

  it("handles an empty book", () => {
    expect(getSpread(1, 0, double)).toEqual([]);
  });
});

describe("Manga reading direction", () => {
  it("preserves left-to-right order", () => {
    expect(visualOrder([2, 3], double)).toEqual([2, 3]);
  });

  it("reverses right-to-left order", () => {
    expect(visualOrder([2, 3], {
      ...double,
      direction: "rtl",
    })).toEqual([3, 2]);
  });
});

describe("Automatic landscape detection", () => {
  const dimensions = new Map<number, PageDimensions>([
    [1, { width: 800, height: 1200 }],
    [2, { width: 800, height: 1200 }],
    [3, { width: 800, height: 1200 }],
    [4, { width: 1600, height: 1200 }],
    [5, { width: 800, height: 1200 }],
    [6, { width: 800, height: 1200 }],
  ]);

  it("recognizes landscape images", () => {
    expect(isLandscape(dimensions.get(4)!)).toBe(true);
  });

  it("recognizes portrait images", () => {
    expect(isLandscape(dimensions.get(2)!)).toBe(false);
  });

  it("keeps portrait pages paired", () => {
    expect(resolveSpread(2, 6, dimensions, true))
      .toEqual([2, 3]);
  });

  it("displays landscape pages independently", () => {
    expect(resolveSpread(4, 6, dimensions, true))
      .toEqual([4]);
  });

  it("does not pair a portrait with a landscape", () => {
    expect(resolveSpread(3, 6, dimensions, true))
      .toEqual([3]);
  });

  it("resumes normal pairing after landscape pages", () => {
    expect(resolveSpread(5, 6, dimensions, true))
      .toEqual([5, 6]);
  });

  it("handles unknown image dimensions", () => {
    expect(resolveSpread(2, 6, new Map(), true))
      .toEqual([2]);
  });
});

describe("swipeAction", () => {
  it("turns pages in reading direction", () => {
    expect(swipeAction(-120, 10, 200, single)).toBe("forward");
    expect(swipeAction(120, 10, 200, single)).toBe("backward");
    expect(swipeAction(-120, 10, 200, { ...single, direction: "rtl" })).toBe("backward");
  });

  it("ignores taps, scrolling and slow drags", () => {
    expect(swipeAction(5, 0, 100, single)).toBeNull();
    expect(swipeAction(-80, 200, 200, single)).toBeNull();
    expect(swipeAction(-120, 0, 1500, single)).toBeNull();
  });
});

describe("tapAction", () => {
  it("turns pages at the sides and keeps the middle for the controls", () => {
    const at = (position: number, direction: "ltr" | "rtl") =>
      tapAction(position, { ...single, direction });

    expect([0.1, 0.5, 0.9].map(position => at(position, "ltr")))
      .toEqual(["backward", "controls", "forward"]);
    expect([0.1, 0.5, 0.9].map(position => at(position, "rtl")))
      .toEqual(["forward", "controls", "backward"]);
  });
});
