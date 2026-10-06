import { describe, expect, it } from "vitest";
import { assertNever, formatDate, formatDuration, formatUsdMicros } from "../../src/utils";

describe("utils", () => {
  it("formatUsdMicros shows dollars and keeps sub-cent amounts visible", () => {
    expect(formatUsdMicros(1_234_567)).toBe("$1.23");
    expect(formatUsdMicros(0)).toBe("$0.00");
    expect(formatUsdMicros(1_200)).toBe("$0.0012");
    expect(formatUsdMicros(-2_500_000)).toBe("-$2.50");
    expect(formatUsdMicros(12_345_678, { digits: 0 })).toBe("$12");
    expect(formatUsdMicros(Number.NaN)).toBe("—");
  });

  it("formatDuration picks the two most useful units", () => {
    expect(formatDuration(850)).toBe("850 ms");
    expect(formatDuration(12_000)).toBe("12 s");
    expect(formatDuration(125_000)).toBe("2m 05s");
    expect(formatDuration(3_780_000)).toBe("1h 03m");
    expect(formatDuration(190_800_000)).toBe("2d 5h");
    expect(formatDuration(-1)).toBe("—");
  });

  it("formatDate is stable across machines (UTC by default)", () => {
    expect(formatDate("2026-10-06T18:36:27Z")).toBe("Oct 6, 2026, 6:36 PM");
    expect(formatDate(Date.UTC(2026, 9, 6), { style: "date" })).toBe("Oct 6, 2026");
    expect(formatDate("2026-10-06T18:36:27Z", { timeZone: "Europe/Madrid", style: "datetime" })).toBe("Oct 6, 2026, 8:36 PM");
    expect(formatDate("not a date")).toBe("—");
  });

  it("assertNever throws for a value that should be impossible", () => {
    expect(() => assertNever("x" as never)).toThrow("Unexpected value: x");
    expect(() => assertNever("x" as never, "custom")).toThrow("custom");
  });
});
