package replay

import (
	"fmt"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// orderedTurns validates the observed turns and returns them by start time
// (stable, so equal starts keep the order they were given in).
func orderedTurns(in []Turn) ([]Turn, error) {
	turns := make([]Turn, len(in))
	copy(turns, in)
	for i, t := range turns {
		if t.Party != "caller" && t.Party != "agent" {
			return nil, fmt.Errorf("%w: turn %d has party %q, want caller or agent", ports.ErrInvalid, i+1, t.Party)
		}
		if t.StartMs < 0 || t.EndMs < t.StartMs {
			return nil, fmt.Errorf("%w: turn %d spans %d..%d ms", ports.ErrInvalid, i+1, t.StartMs, t.EndMs)
		}
	}
	sort.SliceStable(turns, func(i, j int) bool { return turns[i].StartMs < turns[j].StartMs })
	return turns, nil
}

func buildTurnDocs(turns []Turn) []TurnDoc {
	docs := make([]TurnDoc, len(turns))
	for i, t := range turns {
		t.Scripted = redact.String(t.Scripted)
		t.ASR = redact.String(t.ASR)
		t.Translated = redact.String(t.Translated)
		flags := make([]string, len(t.QualityFlags))
		for k, f := range t.QualityFlags {
			flags[k] = redact.String(f)
		}
		t.QualityFlags = flags
		if t.WER == nil && t.Scripted != "" && t.ASR != "" {
			w := WordErrorRate(t.Scripted, t.ASR)
			t.WER = &w
		}
		docs[i] = TurnDoc{Index: i + 1, Turn: t}
	}
	return docs
}

// buildTimeline places every turn on the axis, finds the spans where two turns
// sound at once and marks DTMF at the start of the turn that sent it.
func buildTimeline(turns []TurnDoc, audioMs int) Timeline {
	tl := Timeline{
		Turns:    make([]TimelineTurn, len(turns)),
		Overlaps: []Overlap{},
		DTMF:     []DTMFMark{},
	}
	end := audioMs
	for i, t := range turns {
		tl.Turns[i] = TimelineTurn{Index: t.Index, Party: t.Party, Lang: t.Lang, StartMs: t.StartMs, EndMs: t.EndMs}
		end = max(end, t.EndMs, t.StartMs)
		if t.DTMF != "" {
			tl.DTMF = append(tl.DTMF, DTMFMark{AtMs: t.StartMs, Digits: t.DTMF, Party: t.Party, Turn: t.Index})
		}
		for j := 0; j < i; j++ {
			o := turns[j]
			s, e := max(o.StartMs, t.StartMs), min(o.EndMs, t.EndMs)
			if e > s {
				tl.Overlaps = append(tl.Overlaps, Overlap{StartMs: s, EndMs: e, Turns: [2]int{o.Index, t.Index}})
			}
		}
	}
	tl.DurationMs = max(end, 1)
	return tl
}
