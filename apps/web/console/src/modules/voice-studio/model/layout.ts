import type { Party, Turn } from "./types";

const MIN_TURN_MS = 800;
const MS_PER_CHAR = 55;
const DTMF_MS_PER_DIGIT = 250;
const DTMF_PADDING_MS = 400;

/** How long a turn is spoken, estimated from its text until a compile gives the real audio length. */
export function estimateDurationMs(turn: Turn): number {
  if (turn.dtmf !== undefined && turn.dtmf !== "") return turn.dtmf.length * DTMF_MS_PER_DIGIT + DTMF_PADDING_MS;
  return Math.max(MIN_TURN_MS, turn.text.length * MS_PER_CHAR);
}

export interface LaidOutTurn {
  index: number;
  turn: Turn;
  party: Party;
  startMs: number;
  endMs: number;
  /** True when the turn starts before the previous one has ended. */
  overlaps: boolean;
}

export interface TimelineLayout {
  items: LaidOutTurn[];
  totalMs: number;
}

/**
 * Places the turns on a millisecond axis. A turn with `startMs` starts there; an overlap without `startMs`
 * starts halfway through the previous turn; any other turn starts after the previous one plus its `gapMs`.
 */
export function layoutTurns(turns: readonly Turn[], leadInMs = 0): TimelineLayout {
  const items: LaidOutTurn[] = [];
  let previousStart = leadInMs;
  let previousEnd = leadInMs;
  let furthest = leadInMs;
  turns.forEach((turn, index) => {
    const duration = estimateDurationMs(turn);
    let startMs: number;
    if (turn.startMs !== undefined) startMs = turn.startMs;
    else if (turn.overlap === true && index > 0) startMs = previousStart + Math.round((previousEnd - previousStart) / 2);
    else startMs = previousEnd + (turn.gapMs ?? 0);
    const endMs = startMs + duration;
    items.push({ index, turn, party: turn.party, startMs, endMs, overlaps: index > 0 && startMs < previousEnd });
    previousStart = startMs;
    previousEnd = endMs;
    furthest = Math.max(furthest, endMs);
  });
  return { items, totalMs: Math.max(furthest, 1) };
}

/** A copy of `turns` with the turn at `from` moved to position `to`. Out-of-range indexes return the input. */
export function moveItem<T>(items: readonly T[], from: number, to: number): T[] {
  const copy = [...items];
  if (from === to || from < 0 || to < 0 || from >= copy.length || to >= copy.length) return copy;
  const [moved] = copy.splice(from, 1);
  if (moved === undefined) return copy;
  copy.splice(to, 0, moved);
  return copy;
}

export function formatSeconds(ms: number): string {
  return `${(ms / 1000).toFixed(1)} s`;
}

/** Bar heights (0..1) of the waveform preview: deterministic, one bar per 100 ms, quiet where nobody speaks. */
export function waveformBars(layout: TimelineLayout, bars = 120): number[] {
  const step = layout.totalMs / bars;
  return Array.from({ length: bars }, (_, i) => {
    const at = i * step + step / 2;
    const speaking = layout.items.filter((item) => at >= item.startMs && at <= item.endMs);
    if (speaking.length === 0) return 0.06;
    const seed = speaking.reduce((sum, item) => sum + item.index + 1, 0);
    return 0.35 + 0.65 * Math.abs(Math.sin(i * 1.7 + seed));
  });
}
