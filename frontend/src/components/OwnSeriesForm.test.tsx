import { expect, it } from "vitest";
import { joinedSeries, seriesLabel } from "./OwnSeriesForm";

const known = [
  { name: "Flash", publisher: "Panini", startYear: 2012, runVolume: null },
  { name: "Fan Tales", publisher: "", startYear: null, runVolume: null },
];

it("tells whether a comic joins a series of the library", () => {
  const joins = (series: string, publisher = "", startYear: number | null = null) =>
    joinedSeries({ series, number: "1", publisher, startYear }, known)?.name;

  expect(joins(" fan tales ")).toBe("Fan Tales");
  expect(joins("Flash", "panini", 2012)).toBe("Flash");
  expect(joins("Flash", "Panini", 1999)).toBeUndefined();
  expect(joins("Flash", "", 2012)).toBeUndefined();
});

it("names series with their start year", () => {
  expect(known.map(seriesLabel)).toEqual(["Flash (2012)", "Fan Tales"]);
});
