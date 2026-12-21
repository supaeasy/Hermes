import { describe, expect, it } from "vitest";
import { versionLabel } from "./DatabaseSettings";

describe("versionLabel", () => {
  it.each([
    ["", "2026-12-15.2", true, "Not installed"],
    ["2026-12-15.1", "2026-12-15.2", true, "Installed: 2026-12-15. Available: 2026-12-15"],
    ["0", "2026-12-20 abcdef1", true, "Installed by hand. Available: 2026-12-20"],
    ["2026-12-15.2", "2026-12-15.2", false, "Installed: 2026-12-15. Up to date"],
    ["2026-12-15.2", "", false, "Installed: 2026-12-15"],
  ])("describes %s with %s", (installed, available, update, want) => {
    expect(versionLabel({ id: "catalog", installed, available, update })).toBe(want);
  });
});
