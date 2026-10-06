import { describe, expect, it } from "vitest";
import { parse } from "../src/parse";
import { RunDetailSchema, RunSchema, StageResultSchema } from "../src/runs";
import { runPassFixture, STAGE_IDS, without } from "./helpers";

describe("runs contract", () => {
  it("AC-1 parses the run-pass fixture with RunDetailSchema into typed fields", () => {
    const result = parse(RunDetailSchema, runPassFixture());
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.overall).toBe("pass");
    expect(result.value.stages).toHaveLength(13);
    expect(result.value.stages?.map((stage) => stage.stage)).toEqual([...STAGE_IDS]);
    expect(result.value.id).toBe("run-1");
    expect(result.value.cases).toHaveLength(2);
  });

  it("AC-2 a response missing overall returns an error listing the path overall and never throws", () => {
    const withoutOverall = without(runPassFixture(), "overall");
    let result: ReturnType<typeof parse> | undefined;
    expect(() => {
      result = parse(RunDetailSchema, withoutOverall);
    }).not.toThrow();
    expect(result?.ok).toBe(false);
    if (result === undefined || result.ok) return;
    expect(result.error.kind).toBe("Contract");
    expect(result.error.issues.map((issue) => issue.path)).toContain("overall");
    expect(result.error.message).toContain("overall");
  });

  it("AC-2 an overall outside the spec enum is rejected at the path overall", () => {
    const result = parse(RunDetailSchema, { ...runPassFixture(), overall: "green" });
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error.issues.map((issue) => issue.path)).toContain("overall");
  });

  it("AC-2 a malformed stage names its index and field", () => {
    const fixture = runPassFixture();
    const stages = (fixture.stages as Record<string, unknown>[]).map((stage, index) =>
      index === 2 ? { ...stage, status: "exploded" } : stage,
    );
    const result = parse(RunDetailSchema, { ...fixture, stages });
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error.issues.map((issue) => issue.path)).toContain("stages.2.status");
  });

  it("AC-1 a run without stage rows still parses (stages are optional)", () => {
    const result = parse(RunDetailSchema, without(runPassFixture(), "stages"));
    expect(result.ok).toBe(true);
  });

  it("AC-1 RunSchema parses the run fields without overall", () => {
    expect(parse(RunSchema, without(runPassFixture(), "overall", "cases", "stages")).ok).toBe(true);
  });

  it("AC-1 StageResultSchema rejects cost beyond the safe integer range and negative cost", () => {
    const stage = { id: "s", runId: "r", stage: "S00", status: "ok", output: null };
    expect(parse(StageResultSchema, { ...stage, costUsdMicros: 2 ** 53 }).ok).toBe(false);
    expect(parse(StageResultSchema, { ...stage, costUsdMicros: -1 }).ok).toBe(false);
    expect(parse(StageResultSchema, { ...stage, costUsdMicros: 1.5 }).ok).toBe(false);
    expect(parse(StageResultSchema, { ...stage, costUsdMicros: 2 ** 53 - 1 }).ok).toBe(true);
  });
});
