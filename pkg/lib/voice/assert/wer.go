package assert

import (
	"strings"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Tokens normalizes text for word comparison: lowercase, apostrophes dropped,
// every other punctuation or symbol character a separator, then split on
// whitespace. Accents are kept.
func Tokens(text string) []string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == '\'' || r == '\u2019':
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return strings.Fields(b.String())
}

// Distance is the word-level Levenshtein distance between two token lists.
func Distance(ref, hyp []string) int {
	prev := make([]int, len(hyp)+1)
	cur := make([]int, len(hyp)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ref); i++ {
		cur[0] = i
		for j := 1; j <= len(hyp); j++ {
			cost := 1
			if ref[i-1] == hyp[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(hyp)]
}

func rate(edits, refTokens int) float64 {
	return float64(edits) / float64(max(refTokens, 1))
}

// WERTurn is the word error rate of one scripted turn group against the
// transcript run it was matched with.
type WERTurn struct {
	Index      int     `json:"index"`
	Party      Party   `json:"party"`
	Reference  string  `json:"reference"`
	Hypothesis string  `json:"hypothesis"`
	Edits      int     `json:"edits"`
	RefTokens  int     `json:"refTokens"`
	WER        float64 `json:"wer"`
	StartMs    int64   `json:"startMs"`
	Missing    bool    `json:"missing,omitempty"`
}

// WERReport is the word error rate per turn group, per party and overall.
// Overall is the total edits over the total reference tokens. UnscriptedRuns
// counts transcript runs beyond the script, such as a route greeting.
type WERReport struct {
	Turns          []WERTurn         `json:"turns"`
	Overall        float64           `json:"overall"`
	ByParty        map[Party]float64 `json:"byParty"`
	Edits          int               `json:"edits"`
	RefTokens      int               `json:"refTokens"`
	UnscriptedRuns int               `json:"unscriptedRuns,omitempty"`
}

type run struct {
	party Party
	text  []string
	start int64
}

// ComputeWER compares the scripted text with the transcript. Consecutive
// scripted turns of one party form a turn group, and so do consecutive
// transcript elements of one party; group k of a party is compared with run k
// of that party. A run the transcript lacks counts every reference word as an
// error. A turn without text (DTMF only) is not scripted speech and is skipped.
func ComputeWER(turns []common.VoiceTurn, obs []Observation) WERReport {
	var script []run
	for _, t := range turns {
		if len(Tokens(t.Text)) == 0 {
			continue
		}
		p := Party(t.Party)
		if n := len(script); n > 0 && script[n-1].party == p {
			script[n-1].text = append(script[n-1].text, t.Text)
			continue
		}
		script = append(script, run{party: p, text: []string{t.Text}, start: int64(t.StartMs)})
	}
	var heard []run
	for _, o := range obs {
		if n := len(heard); n > 0 && heard[n-1].party == o.Party {
			heard[n-1].text = append(heard[n-1].text, o.Text)
			continue
		}
		heard = append(heard, run{party: o.Party, text: []string{o.Text}, start: o.RelMs})
	}
	byParty := map[Party][]run{}
	for _, h := range heard {
		byParty[h.party] = append(byParty[h.party], h)
	}
	next := map[Party]int{}
	rep := WERReport{ByParty: map[Party]float64{}}
	partyEdits, partyRef := map[Party]int{}, map[Party]int{}
	for i, s := range script {
		ref := strings.Join(s.text, " ")
		turn := WERTurn{Index: i, Party: s.party, Reference: ref}
		if k := next[s.party]; k < len(byParty[s.party]) {
			h := byParty[s.party][k]
			turn.Hypothesis = strings.Join(h.text, " ")
			turn.StartMs = h.start
		} else {
			turn.Missing = true
		}
		next[s.party]++
		refTok := Tokens(ref)
		turn.RefTokens = len(refTok)
		turn.Edits = Distance(refTok, Tokens(turn.Hypothesis))
		turn.WER = rate(turn.Edits, turn.RefTokens)
		rep.Turns = append(rep.Turns, turn)
		rep.Edits += turn.Edits
		rep.RefTokens += turn.RefTokens
		partyEdits[s.party] += turn.Edits
		partyRef[s.party] += turn.RefTokens
	}
	for p, e := range partyEdits {
		rep.ByParty[p] = rate(e, partyRef[p])
	}
	rep.Overall = rate(rep.Edits, rep.RefTokens)
	for p, runs := range byParty {
		if extra := len(runs) - next[p]; extra > 0 {
			rep.UnscriptedRuns += extra
		}
	}
	return rep
}
