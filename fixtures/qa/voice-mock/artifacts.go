package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

//go:embed artifacts/*.json
var samples embed.FS

type ids struct{ TransactionID, ServerCID, ClientCID string }

type artifacts struct{ transcript, stats, qa, score map[string]any }

func newIDs(wav []byte, dest, template string) ids {
	sum := sha256.Sum256(append(append(append([]byte{}, wav...), dest...), template...))
	h := hex.EncodeToString(sum[:])
	cid := func(s string) string {
		return fmt.Sprintf("%s-%s-%s-%s-%s", s[0:8], s[8:12], s[12:16], s[16:20], s[20:32])
	}
	return ids{TransactionID: "CA" + h[:32], ServerCID: cid(h[32:]), ClientCID: cid(h[16:48])}
}

func sample(name string) map[string]any {
	raw, err := samples.ReadFile("artifacts/" + name)
	if err != nil {
		panic(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		panic(err)
	}
	return m
}

// buildArtifacts starts from the sample artifacts of FORGEQA/e2e-spec/examples, re-keys the two
// sessions with the call ids of this call and fills the telephony fields the templates read.
func buildArtifacts(id ids, bug bool) artifacts {
	a := artifacts{transcript: sample("sample_transcript.json"), stats: sample("sample_stats.json"), qa: sample("sample_qa.json"), score: sample("sample_score.json")}

	a.stats["transaction_id"] = id.TransactionID
	old, _ := a.stats["sessions"].(map[string]any)
	sessions := map[string]any{}
	keys := make([]string, 0, len(old))
	for k := range old {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	i := 0
	for _, k := range keys {
		v := old[k]
		cid, agent := id.ClientCID, false
		if i == 1 {
			cid, agent = id.ServerCID, true
		}
		tel, _ := v.(map[string]any)["telephony"].(map[string]any)
		tel["call_id"], tel["is_agent"], tel["dtmf_count"] = cid, agent, 5
		tel["bye_rx"], tel["bye_tx"] = !agent, agent
		tel["rtp_rx"] = 1200
		sessions[cid] = v
		i++
	}
	a.stats["sessions"] = sessions

	a.transcript["callid"] = id.TransactionID
	elems, _ := a.transcript["elements"].([]any)
	a.transcript["elements"] = append(elems, map[string]any{
		"participant": "agent", "timestamp": "2025-11-21T18:27:02.000000000Z",
		"text": "Who will I be today?", "translated": "Qui serai-je aujourd'hui ?", "source": "EN-US", "target": "FR-FR",
	})

	a.qa["intent_secondary"] = "N/A"
	a.score["call_id"], a.score["transaction_id"] = id.TransactionID, id.TransactionID
	if bug {
		analysis, _ := a.score["analysis"].(map[string]any)
		csat, _ := analysis["csat_score"].(map[string]any)
		csat["score"] = 9
	}
	return a
}

func (a artifacts) write(dir, tid string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for suffix, doc := range map[string]map[string]any{".json": a.transcript, "_stats.json": a.stats, "_qa.json": a.qa, "_score.json": a.score} {
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, tid+suffix), append(raw, '\n'), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (a artifacts) source(name string) map[string]any {
	switch name {
	case "TRANSCRIPT":
		return a.transcript
	case "STATS":
		return a.stats
	case "QA":
		return a.qa
	case "SCORE":
		return a.score
	}
	return nil
}

// silentWAV returns a mono 16-bit PCM WAV of n samples of silence.
func silentWAV(n int) []byte {
	data := n * 2
	h := make([]byte, 44)
	le32 := func(off int, v int) {
		h[off], h[off+1], h[off+2], h[off+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	}
	copy(h[0:], "RIFF")
	le32(4, 36+data)
	copy(h[8:], "WAVEfmt ")
	le32(16, 16)
	h[20], h[22] = 1, 1
	le32(24, 8000)
	le32(28, 16000)
	h[32], h[34] = 2, 16
	copy(h[36:], "data")
	le32(40, data)
	return append(h, make([]byte, data)...)
}
