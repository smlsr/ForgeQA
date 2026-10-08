import { Button } from "@forge-qa/ui/primitives/button";
import { Checkbox } from "@forge-qa/ui/primitives/checkbox";
import { ControlLabel } from "@forge-qa/ui/primitives/label";
import { useDraft, useDraftStore } from "../model/draft-store";
import { PARTIES, type Turn } from "../model/types";
import { Pick, TextInput } from "./inputs";

const numberOrUndefined = (text: string): number | undefined => {
  if (text.trim() === "") return undefined;
  const value = Number(text);
  return Number.isFinite(value) && value >= 0 ? value : undefined;
};

/** Edits the selected turn in place: party, language, text, SSML, voice, gap, start, DTMF and overlap. */
export function TurnEditor({ index, onSelect }: { index: number; onSelect: (index: number | null) => void }) {
  const store = useDraftStore();
  const turn = useDraft((state) => state.turns[index]);
  const count = useDraft((state) => state.turns.length);
  if (turn === undefined) return null;
  const update = (patch: Partial<Turn>) => store.getState().updateTurn(index, patch);
  return (
    <section aria-label={`Turn ${index + 1} editor`} className="flex flex-col gap-3 rounded-md border border-border p-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-[13px] font-semibold">Turn {index + 1}</h3>
        <div className="flex gap-1">
          <Button
            variant="outline"
            size="sm"
            disabled={index === 0}
            onClick={() => {
              store.getState().moveTurn(index, index - 1);
              onSelect(index - 1);
            }}
          >
            Move earlier
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={index === count - 1}
            onClick={() => {
              store.getState().moveTurn(index, index + 1);
              onSelect(index + 1);
            }}
          >
            Move later
          </Button>
          <Button
            variant="destructive"
            size="sm"
            onClick={() => {
              store.getState().removeTurn(index);
              onSelect(null);
            }}
          >
            Remove turn
          </Button>
        </div>
      </div>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="flex flex-col gap-1">
          <span className="text-[13px] font-medium">Party</span>
          <Pick label="Turn party" value={turn.party} options={PARTIES.map((party) => ({ value: party, label: party }))} onChange={(party) => update({ party: party === "agent" ? "agent" : "caller" })} />
        </div>
        <TextInput label="Turn language" value={turn.lang} onChange={(lang) => update({ lang })} placeholder="en-US" />
        <TextInput className="sm:col-span-2" label="Turn text" value={turn.text} onChange={(text) => update({ text })} />
        <TextInput className="sm:col-span-2" label="Turn SSML" value={turn.ssml ?? ""} onChange={(ssml) => update({ ssml })} placeholder="<speak>…</speak>" mono />
        <TextInput label="Turn voice" value={turn.voice ?? ""} onChange={(voice) => update({ voice })} />
        <TextInput label="Turn DTMF digits" value={turn.dtmf ?? ""} onChange={(dtmf) => update({ dtmf })} placeholder="12#" mono />
        <TextInput label="Gap before the turn (ms)" type="number" value={turn.gapMs === undefined ? "" : String(turn.gapMs)} onChange={(text) => update({ gapMs: numberOrUndefined(text) })} />
        <TextInput label="Start offset (ms)" type="number" value={turn.startMs === undefined ? "" : String(turn.startMs)} onChange={(text) => update({ startMs: numberOrUndefined(text) })} />
        <ControlLabel>
          <Checkbox checked={turn.overlap === true} onCheckedChange={(checked) => update({ overlap: checked })} />
          Overlaps the previous turn
        </ControlLabel>
      </div>
    </section>
  );
}
