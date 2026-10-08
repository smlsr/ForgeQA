import { postVoiceScenariosBody } from "@forge-qa/contracts/voice";
import { parse } from "@forge-qa/contracts/parse";
import type { DraftBody } from "./draft-store";
import type { Expectation, Timeline } from "./types";

export interface Metadata {
  name: string;
  acIds: string;
  callerLanguage: string;
  agentLanguage: string;
  route: string;
}

export const splitList = (text: string): string[] =>
  text
    .split(/[,\n]/)
    .map((item) => item.trim())
    .filter((item) => item !== "");

export function metadataOf(timeline: Pick<Timeline, "name" | "acIds" | "route" | "languages">): Metadata {
  return {
    name: timeline.name,
    acIds: timeline.acIds.join(", "),
    callerLanguage: timeline.languages?.caller ?? "",
    agentLanguage: timeline.languages?.agent ?? "",
    route: timeline.route,
  };
}

/** Only the keys schemas/voice-scenario.json names: the API decodes a scenario strictly. */
function wireExpectation(expectation: Expectation): Record<string, unknown> {
  const wire: Record<string, unknown> = { source: expectation.source, location: expectation.location, op: expectation.op };
  if (expectation.expected !== undefined && expectation.expected !== "") wire["expected"] = expectation.expected;
  if (expectation.acId !== undefined && expectation.acId !== "") wire["acId"] = expectation.acId;
  if (expectation.tolerance !== undefined) wire["tolerance"] = expectation.tolerance;
  return wire;
}

export function buildBody(meta: Metadata, draft: DraftBody, audio: Timeline["audio"]): Record<string, unknown> {
  const languages: Record<string, string> = {};
  if (meta.callerLanguage !== "") languages["caller"] = meta.callerLanguage;
  if (meta.agentLanguage !== "") languages["agent"] = meta.agentLanguage;
  const body: Record<string, unknown> = {
    name: meta.name.trim(),
    acIds: splitList(meta.acIds),
    route: meta.route,
    turns: draft.turns.map((turn) => {
      const wire: Record<string, unknown> = { party: turn.party, lang: turn.lang, text: turn.text };
      for (const key of ["ssml", "voice", "dtmf"] as const) {
        const value = turn[key];
        if (value !== undefined && value !== "") wire[key] = value;
      }
      if (turn.startMs !== undefined) wire["startMs"] = turn.startMs;
      if (turn.gapMs !== undefined && turn.gapMs > 0) wire["gapMs"] = turn.gapMs;
      if (turn.overlap === true) wire["overlap"] = true;
      return wire;
    }),
    expectations: draft.expectations.map(wireExpectation),
    agentAssertions: draft.agentAssertions.map((a) => ({ kind: a.kind, target: a.target, threshold: a.threshold })),
  };
  if (Object.keys(languages).length > 0) body["languages"] = languages;
  if (audio !== undefined) body["audio"] = audio;
  return body;
}

/** Checks a body with the contract schema; the issues are the messages the lint panel shows. */
export function checkBody(body: Record<string, unknown>): { ok: true } | { ok: false; messages: string[] } {
  const result = parse(postVoiceScenariosBody, body);
  if (result.ok) return { ok: true };
  return { ok: false, messages: result.error.issues.map((issue) => `${issue.path === "(root)" ? "scenario" : issue.path}: ${issue.message}`) };
}
