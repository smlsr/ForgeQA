import { describe, expect, it } from "vitest";
import { createDraftStore, isBodyDirty } from "./model/draft-store";
import { numericPathSet, parseExpected, pathSuggestions } from "./model/expectations";
import { estimateDurationMs, layoutTurns, moveItem } from "./model/layout";
import { findingsFromError, hintFor, validateDraft } from "./model/lint";
import { effectiveStatus, filterRoutes, routeNeeds, routeProvides, suggestDest } from "./model/routes";
import { editorSearchSchema, listSearchSchema, routesSearchSchema } from "./model/search";
import { ArtifactSourcePageSchema, RoutePageSchema, ScenarioSchema, TimelineSchema, type Turn } from "./model/types";
import { buildBody, checkBody, metadataOf } from "./model/wire";

const turn = (patch: Partial<Turn> = {}): Turn => ({ party: "caller", lang: "en-US", text: "hello there", ...patch });

describe("VoiceStudio timeline layout", () => {
  it("places turns one after another with their gap, and an overlap halfway into the previous turn", () => {
    const layout = layoutTurns([turn({ text: "x".repeat(40) }), turn({ party: "agent", gapMs: 500 }), turn({ overlap: true }), turn({ startMs: 9000 })]);
    const [a, b, c, d] = layout.items;
    expect(a?.startMs).toBe(0);
    expect(a?.endMs).toBe(estimateDurationMs(turn({ text: "x".repeat(40) })));
    expect(b?.startMs).toBe((a?.endMs ?? 0) + 500);
    expect(c?.overlaps).toBe(true);
    expect(c?.startMs).toBeLessThan(b?.endMs ?? 0);
    expect(d?.startMs).toBe(9000);
    expect(layout.totalMs).toBe(d?.endMs);
  });

  it("estimates a DTMF turn from its digits and gives every turn a minimum length", () => {
    expect(estimateDurationMs(turn({ text: "", dtmf: "12#" }))).toBe(3 * 250 + 400);
    expect(estimateDurationMs(turn({ text: "" }))).toBe(800);
  });

  it("moveItem returns a reordered copy and ignores an index out of range", () => {
    expect(moveItem(["a", "b", "c"], 0, 2)).toEqual(["b", "c", "a"]);
    expect(moveItem(["a", "b", "c"], 2, 0)).toEqual(["c", "a", "b"]);
    expect(moveItem(["a", "b"], 0, 5)).toEqual(["a", "b"]);
  });
});

describe("VoiceStudio route matching", () => {
  const routes = RoutePageSchema.parse({
    items: [
      { dest: "12345", features: ["translation"], languages: ["en", "fr"], costClass: "low" },
      { dest: "12345-dlp", features: ["dlp"], languages: ["en"], costClass: "low" },
    ],
  }).items;

  it("needs translation when the languages differ, plus the ticked features, and both language subtags", () => {
    expect(routeNeeds({ caller: "es-MX", agent: "en-US" })).toEqual({ features: ["translation"], languages: ["es", "en"] });
    expect(routeNeeds({ caller: "en-US", agent: "en-GB" }, ["dlp"])).toEqual({ features: ["dlp"], languages: ["en"] });
    expect(routeNeeds(undefined)).toEqual({ features: [], languages: [] });
  });

  it("a route provides what is needed only when it has every feature and speaks every language", () => {
    const [first, second] = routes;
    if (first === undefined || second === undefined) throw new Error("no routes");
    expect(routeProvides(first, routeNeeds({ caller: "en-US", agent: "fr-CA" }))).toBe(true);
    expect(routeProvides(first, routeNeeds({ caller: "ja-JP", agent: "en-US" }))).toBe(false);
    expect(routeProvides(second, routeNeeds({ caller: "en-US", agent: "en-US" }, ["translation"]))).toBe(false);
  });

  it("filters by feature and language, and derives needs_route from the stored status", () => {
    expect(filterRoutes(routes, { feature: "dlp" }).map((route) => route.dest)).toEqual(["12345-dlp"]);
    expect(filterRoutes(routes, { language: "fr-CA" }).map((route) => route.dest)).toEqual(["12345"]);
    const scenario = ScenarioSchema.parse({ id: "s", route: "12345", status: "compiled", timeline: { name: "s", route: "12345", languages: { caller: "ja-JP", agent: "en-US" }, turns: [] } });
    expect(effectiveStatus(scenario, routes)).toBe("needs_route");
    expect(effectiveStatus(scenario, undefined)).toBe("compiled");
    expect(effectiveStatus({ ...scenario, status: "promoted" }, routes)).toBe("promoted");
  });

  it("suggests a route user from a scenario name", () => {
    expect(suggestDest("Translation: refund (es→en)")).toBe("translation-refund-es-en");
    expect(suggestDest("???")).toBe("new-route");
  });
});

describe("VoiceStudio lint model", () => {
  it("validateDraft reports a numeric != from the expected value or the registry type, and the rules the API enforces", () => {
    const sources = ArtifactSourcePageSchema.parse({ items: [{ source: "STATS", wellKnownPaths: [{ path: "legs", valueType: "int" }] }] }).items;
    const base = TimelineSchema.parse({ name: "n", route: "r", turns: [turn()], expectations: [{ source: "STATS", location: "legs", op: "!=", expected: "0" }] });
    expect(validateDraft(base, numericPathSet(sources)).map((f) => f.rule)).toEqual(["no_numeric_not_equal"]);
    expect(validateDraft(base).map((f) => f.rule)).toEqual([]);
    const numeric = TimelineSchema.parse({ name: "n", route: "r", turns: [turn()], expectations: [{ source: "QA", location: "hold_time", op: "!=", expected: 3 }] });
    expect(validateDraft(numeric).map((f) => f.rule)).toEqual(["no_numeric_not_equal"]);
    const broken = TimelineSchema.parse({ name: " ", route: "", turns: [turn({ dtmf: "9Z", overlap: true })] });
    expect(validateDraft(broken).map((f) => f.message)).toEqual([
      "name is required",
      "route is required: pick a route or send a route request",
      "turns[0].dtmf: use digits 0-9, A-D, * and #",
      "turns[0].startMs: an overlapping turn needs a start offset",
    ]);
  });

  it("reads findings from a lint_failed body and from invalid_scenario issues, and has a hint for every rule", () => {
    expect(findingsFromError({ code: "lint_failed", lint: [{ level: "error", rule: "value_type_required", message: "m" }, { nope: true }] })).toEqual([
      { level: "error", rule: "value_type_required", message: "m" },
    ]);
    expect(findingsFromError({ issues: [{ path: "turns[0].lang", message: "bad tag" }, { path: "expectations[1]", message: "there is no numeric !=; use Range or two tests" }] })).toEqual([
      { level: "error", rule: "invalid_scenario", message: "turns[0].lang: bad tag" },
      { level: "error", rule: "no_numeric_not_equal", message: "expectations[1]: there is no numeric !=; use Range or two tests" },
    ]);
    expect(findingsFromError({ message: "boom" })).toEqual([{ level: "error", rule: "lint", message: "boom" }]);
    expect(findingsFromError(undefined)).toEqual([]);
    expect(hintFor("no_numeric_not_equal")).toContain("Range");
    expect(hintFor("something_new")).toContain("compile again");
  });
});

describe("VoiceStudio draft store", () => {
  it("is a factory: two stores never share a draft, and dirty compares with the saved baseline", () => {
    const one = createDraftStore({ turns: [turn()], expectations: [], agentAssertions: [] });
    const two = createDraftStore({ turns: [turn()], expectations: [], agentAssertions: [] });
    one.getState().addTurn(turn({ party: "agent" }));
    expect(one.getState().turns).toHaveLength(2);
    expect(two.getState().turns).toHaveLength(1);
    expect(isBodyDirty(one.getState())).toBe(true);
    expect(isBodyDirty(two.getState())).toBe(false);
    one.getState().markSaved();
    expect(isBodyDirty(one.getState())).toBe(false);
    one.getState().moveTurn(0, 1);
    expect(one.getState().turns.map((t) => t.party)).toEqual(["agent", "caller"]);
    expect(isBodyDirty(one.getState())).toBe(true);
    one.getState().toggleFeature("dlp");
    one.getState().toggleFeature("dlp");
    expect(one.getState().features).toEqual([]);
  });

  it("edits, adds and removes expectations and assertions by index", () => {
    const store = createDraftStore({ turns: [], expectations: [], agentAssertions: [] });
    store.getState().addExpectation({ source: "QA", location: "a", op: "=" });
    store.getState().updateExpectation(0, { location: "b" });
    store.getState().addAssertion({ kind: "wer", target: "t", threshold: 1 });
    store.getState().updateAssertion(0, { threshold: 2 });
    expect(store.getState().expectations[0]?.location).toBe("b");
    expect(store.getState().agentAssertions[0]?.threshold).toBe(2);
    store.getState().removeExpectation(0);
    store.getState().removeAssertion(0);
    expect(store.getState().expectations).toEqual([]);
    expect(store.getState().agentAssertions).toEqual([]);
  });
});

describe("VoiceStudio wire model", () => {
  it("reads the A-018 shape and the flat shape of the shared mock", () => {
    const api = ScenarioSchema.parse({ id: "a", name: "A", route: "r", status: "compiled", lastRunId: "run-1", timeline: { name: "A", route: "r", turns: [turn()] } });
    expect(api.status).toBe("compiled");
    expect(api.timeline.turns).toHaveLength(1);
    expect(api.lastRunId).toBe("run-1");
    const flat = ScenarioSchema.parse({ id: "b", name: "B", route: "r", state: "draft", turns: [turn()], languages: { caller: "en", agent: "en" } });
    expect(flat.status).toBe("draft");
    expect(flat.timeline.languages?.caller).toBe("en");
  });

  it("buildBody writes only keys the scenario schema names and checkBody applies the contract schema", () => {
    const timeline = TimelineSchema.parse({ name: "n", route: "r", acIds: ["AC-1"], languages: { caller: "en", agent: "es" }, turns: [turn({ gapMs: 0, ssml: "", dtmf: "1" })] });
    const body = buildBody(metadataOf(timeline), { turns: timeline.turns, expectations: [{ source: "QA", location: "x", op: "=", valueType: "int", expected: 1, acId: "" }], agentAssertions: [{ kind: "wer", target: "t", threshold: 0.1, extra: 1 }] }, undefined);
    expect(body).toEqual({
      name: "n",
      acIds: ["AC-1"],
      route: "r",
      languages: { caller: "en", agent: "es" },
      turns: [{ party: "caller", lang: "en-US", text: "hello there", dtmf: "1" }],
      expectations: [{ source: "QA", location: "x", op: "=", expected: 1 }],
      agentAssertions: [{ kind: "wer", target: "t", threshold: 0.1 }],
    });
    expect(checkBody(body)).toEqual({ ok: true });
    const bad = checkBody({ ...body, turns: [{ party: "robot", lang: "en", text: "x" }] });
    expect(bad.ok).toBe(false);
  });

  it("expected values follow the registry type of the path", () => {
    expect(parseExpected("3", "int")).toBe(3);
    expect(parseExpected("abc", "int")).toBe("abc");
    expect(parseExpected("true", "bool")).toBe(true);
    expect(parseExpected("3", undefined)).toBe("3");
    expect(pathSuggestions([], "STATS")).toEqual([]);
  });

  it("search schemas accept the parsed URL values and reject the rest", () => {
    expect(editorSearchSchema.parse({ turn: 2, panel: "replay" })).toEqual({ turn: 2, panel: "replay" });
    expect(editorSearchSchema.safeParse({ turn: -1 }).success).toBe(false);
    expect(listSearchSchema.safeParse({ status: "needs_route", q: "x" }).success).toBe(true);
    expect(listSearchSchema.safeParse({ status: "weird" }).success).toBe(false);
    expect(routesSearchSchema.parse({ add: true, edit: "12345" })).toEqual({ add: true, edit: "12345" });
  });
});
