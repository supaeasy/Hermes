import { describe, expect, it } from "vitest";
import {
  issueLabel,
  recognitionLabel,
  waitLabel,
} from "./CoverRecognitionSettings";

const status = {
  total: 3, matched: 1, unmatched: 1, pending: 1, state: "idle" as const,
  linkable: 0, linked: 0, linkPending: 0,
  current: "", message: "", waitSeconds: 0, login: true, intensive: [],
};

const result = {
  bookId: "a", file: "a.cbr", series: "Lobo", number: "1",
  publisher: "Dino Verlag", startYear: 1997, distance: 16, reason: "", suggestedIssue: 0, contents: "",
};

describe("cover recognition labels", () => {
  it("separates open work from a finished run", () => {
    expect(recognitionLabel(status)).toBe("Queued");
    expect(recognitionLabel({ ...status, pending: 0 })).toBe("Up to date");
    expect(recognitionLabel({ ...status, state: "paused" })).toBe("Paused");
  });

  it("rounds waiting periods up to full minutes", () => {
    expect(waitLabel(45)).toBe("45 s");
    expect(waitLabel(61)).toBe("2 min");
  });

  it("leaves out unknown parts of an issue", () => {
    expect(issueLabel(result)).toBe("Lobo (1997) #1");
    expect(issueLabel({ ...result, startYear: null, number: "" })).toBe("Lobo");
    expect(issueLabel({ ...result, series: "", reason: "intensive" })).toBe("Not found by the intensive check either");
  });
});
