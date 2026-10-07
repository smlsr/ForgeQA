import { useState } from "react";
import { cx } from "../model/cx";
import { formatSeconds, layoutTurns, waveformBars } from "../model/layout";
import type { Turn } from "../model/types";

export interface TurnTimelineProps {
  turns: readonly Turn[];
  leadInMs?: number;
  selected: number | null;
  onSelect: (index: number) => void;
  onMove: (from: number, to: number) => void;
  /** Real audio length from the last compile; the preview waveform appears once it is known. */
  compiledSeconds: number | undefined;
  callerLanguage: string;
  agentLanguage: string;
}

const LANES = { caller: "top-1", agent: "top-[3.75rem]" } as const;

function describe(turn: Turn, index: number): string {
  const spoken = turn.dtmf !== undefined && turn.dtmf !== "" ? `DTMF ${turn.dtmf.split("").join(" ")}` : turn.text;
  return `Turn ${index + 1}, ${turn.party}, ${turn.lang}: ${spoken}`;
}

/**
 * The call on a millisecond axis, caller on the top lane and agent below. A turn is a button: Enter or a
 * click selects it, a drag onto another turn reorders, and the turn editor has Move earlier / later for
 * keyboard users.
 */
export function TurnTimeline({ turns, leadInMs = 0, selected, onSelect, onMove, compiledSeconds, callerLanguage, agentLanguage }: TurnTimelineProps) {
  const layout = layoutTurns(turns, leadInMs);
  const [dragFrom, setDragFrom] = useState<number | null>(null);
  const percent = (ms: number) => `${(ms / layout.totalMs) * 100}%`;
  return (
    <div className="flex flex-col gap-2">
      <p className="text-[12px] text-muted-foreground">
        L = caller {callerLanguage || "?"} · R = agent {agentLanguage || "?"} · {formatSeconds(layout.totalMs)}
        {turns.length > 1 ? " · drag a turn onto another to reorder" : ""}
      </p>
      {turns.length === 0 ? (
        <p className="rounded-md bg-muted px-3 py-6 text-center text-[13px] text-muted-foreground">No turns yet. Add the first turn.</p>
      ) : (
        <ol aria-label="Turns" className="relative m-0 h-[7.5rem] list-none overflow-x-auto rounded-md bg-muted p-0">
          {layout.items.map((item) => {
            const isDtmf = item.turn.dtmf !== undefined && item.turn.dtmf !== "";
            return (
              <li
                key={item.index}
                data-turn={item.index}
                className={cx("absolute h-14", LANES[item.party])}
                style={{ left: percent(item.startMs), width: `max(${percent(item.endMs - item.startMs)}, 8rem)` }}
                onDragOver={(event) => event.preventDefault()}
                onDrop={(event) => {
                  event.preventDefault();
                  if (dragFrom !== null) onMove(dragFrom, item.index);
                  setDragFrom(null);
                }}
              >
                <button
                  type="button"
                  draggable
                  aria-label={describe(item.turn, item.index)}
                  aria-pressed={selected === item.index}
                  onClick={() => onSelect(item.index)}
                  onDragStart={() => setDragFrom(item.index)}
                  onDragEnd={() => setDragFrom(null)}
                  className={cx(
                    "flex h-full w-full flex-col items-start justify-center gap-0.5 overflow-hidden rounded-md px-2 text-left text-[11.5px] text-white",
                    item.party === "caller" ? "bg-primary" : "bg-info",
                    item.overlaps && "ring-2 ring-awaiting",
                    selected === item.index && "outline outline-2 outline-offset-1 outline-foreground",
                  )}
                >
                  <span className="w-full truncate">
                    {item.party}: {isDtmf && item.turn.text === "" ? `DTMF ${item.turn.dtmf?.split("").join(" ") ?? ""}` : item.turn.text}
                  </span>
                  <span className="flex w-full items-center gap-1 text-[10.5px] opacity-90">
                    <span>{item.turn.lang}</span>
                    {item.overlaps ? <span>· overlap</span> : null}
                    {isDtmf ? (
                      <span
                        role="img"
                        data-marker="dtmf"
                        aria-label={`DTMF ${item.turn.dtmf?.split("").join(" ") ?? ""}`}
                        className="rounded-sm bg-white/25 px-1 font-mono"
                      >
                        # {item.turn.dtmf}
                      </span>
                    ) : null}
                  </span>
                </button>
              </li>
            );
          })}
        </ol>
      )}
      {compiledSeconds === undefined ? null : <Waveform layout={layout} seconds={compiledSeconds} />}
    </div>
  );
}

function Waveform({ layout, seconds }: { layout: ReturnType<typeof layoutTurns>; seconds: number }) {
  const bars = waveformBars(layout);
  return (
    <figure className="m-0 flex flex-col gap-1">
      <svg role="img" aria-label={`Waveform preview of the compiled audio, ${seconds.toFixed(1)} seconds`} viewBox={`0 0 ${bars.length} 20`} preserveAspectRatio="none" className="h-10 w-full rounded-md bg-muted">
        {bars.map((height, index) => (
          <rect key={index} x={index + 0.15} y={10 - height * 9} width={0.7} height={height * 18} className="fill-primary" />
        ))}
      </svg>
      <figcaption className="text-[11.5px] text-muted-foreground">Compiled audio, {seconds.toFixed(1)} s (preview)</figcaption>
    </figure>
  );
}
