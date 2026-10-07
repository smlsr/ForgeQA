package replay

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

func mustContain(t *testing.T, page string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(page, w) {
			t.Errorf("page does not contain %q", w)
		}
	}
}

func TestReplay_AC1_twoColumnTranscriptNativeAndAgentTables(t *testing.T) {
	out := renderMock(t, nil)
	page := out.HTML

	mustContain(t, page,
		`<th scope="col">Caller (L)</th><th scope="col">Agent (R)</th>`,
		"Order status with a PIN", "12345", "CAmock0001",
	)
	res := mockResult()
	for i, turn := range res.Turns {
		if !strings.Contains(page, `id="turn-`+string(rune('1'+i))+`"`) {
			t.Errorf("turn %d has no row", i+1)
		}
		for _, text := range []string{turn.Scripted, turn.ASR, turn.Translated} {
			if text != "" && !strings.Contains(page, text) {
				t.Errorf("turn %d text %q is not on the page", i+1, text)
			}
		}
	}
	if n := strings.Count(page, `class="turn"`); n != len(res.Turns) {
		t.Errorf("transcript has %d rows, want %d", n, len(res.Turns))
	}
	// per-turn WER: turn 4 is 1 error in 7 words; turn 1 is exact; turn 5 was given as 0.
	mustContain(t, page, "14.3%", "0.0%")
	mustContain(t, page, "low_confidence")

	native := section(t, page, `id="native"`)
	for _, n := range res.Native {
		mustContain(t, native, ">"+n.Name+"<", n.Op, "Expected", "Have")
		if n.Have != "" {
			mustContain(t, native, n.Have)
		}
	}
	mustContain(t, native, "twoway native", `class="chip st-pass">pass<`)

	agent := section(t, page, `id="agent"`)
	mustContain(t, agent, "Agent assertions", "wer", "caller turn 4", "timing", "e2e_latency_ms", "0.143", "940")
}

func TestReplay_AC1_validHTMLAndNonceOnEveryScript(t *testing.T) {
	out := renderMock(t, nil)
	if problems := validateHTML(out.HTML); len(problems) > 0 {
		t.Fatalf("the page is not valid HTML:\n%s", strings.Join(problems, "\n"))
	}
	scripts := regexp.MustCompile(`<script\b[^>]*>`).FindAllString(out.HTML, -1)
	if len(scripts) == 0 {
		t.Fatal("expected the one nonce-guarded script")
	}
	for _, s := range scripts {
		if !strings.Contains(s, `nonce="`+testNonce+`"`) {
			t.Errorf("script tag without the page nonce: %s", s)
		}
		if strings.Contains(s, "src=") {
			t.Errorf("external script: %s", s)
		}
	}
	if n := strings.Count(out.HTML, "<script"); n != 1 {
		t.Errorf("want exactly one script, got %d", n)
	}
	for _, bad := range []string{"javascript:", " onclick=", " onload=", ` style="`, "<link", "@import", "<iframe", "<object", "<embed"} {
		if strings.Contains(out.HTML, bad) {
			t.Errorf("page contains %q", bad)
		}
	}
	if out.Nonce != testNonce || !strings.Contains(out.CSP, "'nonce-"+testNonce+"'") {
		t.Errorf("nonce %q is not in CSP %q", out.Nonce, out.CSP)
	}
}

func TestReplay_AC1_audioElementsUseSignedURLs(t *testing.T) {
	out := renderMock(t, nil)
	audio := regexp.MustCompile(`<audio\b[^>]*>`).FindAllString(out.HTML, -1)
	if len(audio) != 2 {
		t.Fatalf("want 2 audio elements, got %d: %v", len(audio), audio)
	}
	for i, want := range []string{urlIn, urlOut} {
		escaped := strings.ReplaceAll(want, "&", "&amp;")
		if !strings.Contains(audio[i], `src="`+escaped+`"`) {
			t.Errorf("audio %d does not play the signed URL %s: %s", i, want, audio[i])
		}
		if !strings.Contains(audio[i], "controls") || !strings.Contains(audio[i], `crossorigin="anonymous"`) {
			t.Errorf("audio %d lacks controls or crossorigin: %s", i, audio[i])
		}
	}
	mustContain(t, out.HTML, `data-mode="L" aria-pressed="false">Caller (L)`, `data-mode="R" aria-pressed="false">Agent (R)`, `data-mode="both"`)
}

func TestReplay_AC2_overlapAndDTMFGoldenJSON(t *testing.T) {
	out := renderMock(t, nil)
	var doc Document
	if err := json.Unmarshal(out.ReplayJSON, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Timeline.Overlaps) != 1 {
		t.Fatalf("overlaps = %+v, want one", doc.Timeline.Overlaps)
	}
	if o := doc.Timeline.Overlaps[0]; o.StartMs != 3000 || o.EndMs != 3200 || o.Turns != [2]int{1, 2} {
		t.Errorf("overlap = %+v, want 3000..3200 between turns 1 and 2", o)
	}
	if len(doc.Timeline.DTMF) != 1 {
		t.Fatalf("dtmf = %+v, want one marker", doc.Timeline.DTMF)
	}
	if m := doc.Timeline.DTMF[0]; m.AtMs != 7000 || m.Digits != "1234#" || m.Party != "caller" || m.Turn != 3 {
		t.Errorf("dtmf marker = %+v", m)
	}
	golden(t, "replay.golden.json", string(out.ReplayJSON))

	mustContain(t, out.HTML, `class="overlap"`, `data-start="3000" data-end="3200"`, "DTMF 1234# at 0:07.000",
		"Overlap of turns 1 and 2, 0:03.000 to 0:03.200", "1 overlap region", "1 DTMF marker")
}

func TestReplay_AC3_missingScoreSaysEnableQAScoringAndClassifiesEnvironment(t *testing.T) {
	out := renderMock(t, func(r *VoiceRunResult, a Artifacts) {
		delete(a, SourceScore)
		r.Missing = []string{SourceScore}
		r.Native[3].Have, r.Native[3].Status = "", StatusErr
	})
	const hint = "not produced — enable qa_scoring on route 12345"
	score := section(t, out.HTML, `id="score"`)
	mustContain(t, score, hint)
	if strings.Contains(score, "<table") {
		t.Error("the SCORE panel renders a table although the artifact is absent")
	}
	banner := section(t, out.HTML, `id="classification"`)
	mustContain(t, banner, "Classification: environment")
	mustContain(t, out.HTML, `data-class="environment"`)

	var doc Document
	if err := json.Unmarshal(out.ReplayJSON, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Classification.Class != ClassEnvironment || !strings.Contains(doc.Classification.Reason, hint) {
		t.Errorf("classification = %+v", doc.Classification)
	}
	if doc.Panels.Score.Produced || doc.Panels.Score.Message != hint {
		t.Errorf("score panel = %+v", doc.Panels.Score)
	}
	if doc.Overall != StatusRisk {
		t.Errorf("overall = %q, want risk", doc.Overall)
	}
}

func TestReplay_AC3_absentArtifactAloneImpliesEnvironmentOnlyWhenATestReadsIt(t *testing.T) {
	absent := func(r *VoiceRunResult, a Artifacts) { delete(a, SourceScore) }
	out := renderMock(t, absent)
	mustContain(t, section(t, out.HTML, `id="classification"`), "Classification: environment")

	out = renderMock(t, func(r *VoiceRunResult, a Artifacts) {
		absent(r, a)
		r.Native = r.Native[:3]
		r.Agent = r.Agent[:1]
		r.Scenario.ACIDs = []string{"AC-1", "AC-2"}
	})
	mustContain(t, section(t, out.HTML, `id="classification"`), "Classification: pass")
	mustContain(t, section(t, out.HTML, `id="score"`), "not produced — enable qa_scoring on route 12345")
}

func TestReplay_AC4_summaryGoldenPassing(t *testing.T) {
	in, out := mockAudio()
	md, err := RenderSummary(mockResult(), mockArtifacts(t), in, out, Options{ReplayURL: "https://console.example.test/runs/01JFAKERUN/replay"})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "summary.pass.golden.md", md)
	mustContain(t, md, "**pass**", "Failed assertions:\n- none")
}

func TestReplay_AC4_summaryGoldenFailingListsACIDs(t *testing.T) {
	in, out := mockAudio()
	md, err := RenderSummary(failingResult(), mockArtifacts(t), in, out, Options{ReplayURL: "https://console.example.test/runs/01JFAKERUN/replay"})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "summary.fail.golden.md", md)
	mustContain(t, md, "**fail**", "Classification: **product**",
		"- `AC-3` · twoway native `CSAT_Min`", "have `2`, expected `4`",
		"- `AC-1` · agent wer `caller turn 4`: measured 0.31, threshold 0.15")
	if strings.Contains(md, "`AC-2`: **pass**") == false {
		t.Error("the passing criterion AC-2 is not listed as pass")
	}
}

func TestReplay_AC5_htmlGolden(t *testing.T) {
	out := renderMock(t, nil)
	golden(t, "replay.golden.html", normalizeHTML(out.HTML, testNonce))
}

func TestReplay_AC5_replayJSONGolden(t *testing.T) {
	out := renderMock(t, nil)
	if !json.Valid(out.ReplayJSON) {
		t.Fatal("replay.json is not valid JSON")
	}
	golden(t, "replay.golden.json", string(out.ReplayJSON))
	var doc Document
	if err := json.Unmarshal(out.ReplayJSON, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != DocumentVersion || len(doc.Turns) != 5 || len(doc.Native) != 4 || len(doc.Agent) != 2 {
		t.Errorf("document = version %d, %d turns, %d native, %d agent", doc.Version, len(doc.Turns), len(doc.Native), len(doc.Agent))
	}
}

func TestReplay_AC5_cspHeader(t *testing.T) {
	out := renderMock(t, nil)
	want := "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'; img-src data:; " +
		"media-src https://artifacts.example.test; style-src 'nonce-" + testNonce + "'; script-src 'nonce-" + testNonce + "'"
	if out.CSP != want {
		t.Errorf("CSP =\n%s\nwant\n%s", out.CSP, want)
	}
	h := out.Headers()
	if h.Get("Content-Security-Policy") != want {
		t.Errorf("header CSP = %q", h.Get("Content-Security-Policy"))
	}
	if h.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Errorf("headers = %v", h)
	}
	for _, banned := range []string{"unsafe-inline", "unsafe-eval", "*", "http:"} {
		if strings.Contains(out.CSP, banned) {
			t.Errorf("CSP contains %q", banned)
		}
	}
	mustContain(t, out.HTML, `<meta http-equiv="Content-Security-Policy" content="`)
	if meta := regexp.MustCompile(`http-equiv="Content-Security-Policy" content="([^"]*)"`).FindStringSubmatch(out.HTML); meta == nil ||
		strings.Contains(meta[1], "frame-ancestors") || !strings.Contains(strings.ReplaceAll(meta[1], "&#39;", "'"), "script-src 'nonce-"+testNonce+"'") {
		t.Errorf("meta CSP = %v", meta)
	}

	noAudio := contentSecurityPolicy(testNonce)
	if !strings.Contains(noAudio, "media-src 'none'") {
		t.Errorf("no audio should allow no media: %s", noAudio)
	}
}

func TestReplay_AC5_missingArtifactRendering(t *testing.T) {
	out := renderMock(t, func(r *VoiceRunResult, a Artifacts) {
		delete(a, SourceStats)
		delete(a, SourceQA)
		delete(a, SourceScore)
		r.Missing = []string{SourceStats, SourceQA, SourceScore}
	})
	if problems := validateHTML(out.HTML); len(problems) > 0 {
		t.Fatalf("invalid HTML:\n%s", strings.Join(problems, "\n"))
	}
	for _, id := range []string{"stats", "qa", "score"} {
		mustContain(t, section(t, out.HTML, `id="`+id+`"`), "not produced — enable qa_scoring on route 12345")
	}
	mustContain(t, section(t, out.HTML, `id="raw"`), "SCORE: <span class=\"muted\">not produced</span>")

	in := Audio{}
	_, wavOut := mockAudio()
	res, art := mockResult(), mockArtifacts(t)
	page, err := Render(res, art, in, wavOut, Options{Nonce: testNonce})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, page.HTML, "Audio not produced for this run.")
	if n := strings.Count(page.HTML, "<audio"); n != 1 {
		t.Errorf("want one audio element, got %d", n)
	}
	if !strings.Contains(page.CSP, "media-src https://artifacts.example.test;") {
		t.Errorf("CSP = %s", page.CSP)
	}

	garbled := mockArtifacts(t)
	garbled[SourceQA] = Artifact{Body: []byte("{not json")}
	page, err = Render(res, garbled, in, wavOut, Options{Nonce: testNonce})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, section(t, page.HTML, `id="qa"`), "unreadable —")
}

func TestReplay_AC5_markdownSummary(t *testing.T) {
	in, out := mockAudio()
	art := mockArtifacts(t)
	delete(art, SourceScore)
	res := mockResult()
	res.Missing = []string{SourceScore}
	md, err := RenderSummary(res, art, in, out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, md, "Classification: **environment**", "Scores: not produced — enable qa_scoring on route 12345", "QA: dead_air_time 3, hold_time 0")
	if strings.Contains(md, "Replay:") {
		t.Error("no replay URL was given, the summary must not print a Replay line")
	}
}

func TestReplay_verdictsAndOverall(t *testing.T) {
	res := failingResult()
	res.Scenario.ACIDs = append(res.Scenario.ACIDs, "AC-4")
	in, out := mockAudio()
	o, err := Render(res, mockArtifacts(t), in, out, Options{Nonce: testNonce})
	if err != nil {
		t.Fatal(err)
	}
	var doc Document
	if err := json.Unmarshal(o.ReplayJSON, &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range doc.Verdicts {
		got[v.ACID] = v.Status
	}
	want := map[string]string{"AC-1": StatusFail, "AC-2": StatusPass, "AC-3": StatusFail, "AC-4": StatusRisk}
	for id, status := range want {
		if got[id] != status {
			t.Errorf("verdict %s = %q, want %q", id, got[id], status)
		}
	}
	if doc.Overall != StatusFail || doc.Classification.Class != ClassProduct {
		t.Errorf("overall %q classification %+v", doc.Overall, doc.Classification)
	}
}

func TestReplay_invalidInputs(t *testing.T) {
	in, out := mockAudio()
	art := mockArtifacts(t)
	cases := map[string]func(*VoiceRunResult, *Audio, Artifacts){
		"no transaction id": func(r *VoiceRunResult, _ *Audio, _ Artifacts) { r.TransactionID = "" },
		"bad party":         func(r *VoiceRunResult, _ *Audio, _ Artifacts) { r.Turns[0].Party = "bot" },
		"end before start":  func(r *VoiceRunResult, _ *Audio, _ Artifacts) { r.Turns[0].EndMs = -5 },
		"javascript url":    func(_ *VoiceRunResult, a *Audio, _ Artifacts) { a.URL = "javascript:alert(1)" },
		"relative url":      func(_ *VoiceRunResult, a *Audio, _ Artifacts) { a.URL = "/qa/input.wav" },
		"artifact url": func(_ *VoiceRunResult, _ *Audio, art Artifacts) {
			art[SourceQA] = Artifact{URL: "ftp://x/y", Body: []byte("{}")}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			res := mockResult()
			wavIn := in
			a := Artifacts{}
			for k, v := range art {
				a[k] = v
			}
			mutate(&res, &wavIn, a)
			if _, err := Render(res, a, wavIn, out, Options{}); !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("err = %v, want ports.ErrInvalid", err)
			}
			if _, err := RenderSummary(res, a, wavIn, out, Options{}); !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("summary err = %v, want ports.ErrInvalid", err)
			}
		})
	}
}

func TestReplay_escapesTranscriptTextAndRedactsSecrets(t *testing.T) {
	redact.ResetSecrets()
	redact.RegisterSecret("hunter2-token")
	t.Cleanup(redact.ResetSecrets)
	out := renderMock(t, func(r *VoiceRunResult, a Artifacts) {
		r.Turns[0].ASR = `<script>alert("x")</script> hunter2-token and card 4111 1111 1111 1111`
		r.Native[0].Have = `<img src=x onerror=alert(1)>`
		r.Scenario.Name = `Order <b>status</b>`
	})
	for _, banned := range []string{"<script>alert", "<img src=x", "hunter2-token", "4111 1111 1111 1111", "<b>status"} {
		if strings.Contains(out.HTML, banned) || strings.Contains(string(out.ReplayJSON), banned) {
			t.Errorf("output contains %q", banned)
		}
	}
	mustContain(t, out.HTML, "&lt;script&gt;alert", "***")
	if problems := validateHTML(out.HTML); len(problems) > 0 {
		t.Errorf("invalid HTML: %v", problems)
	}
}

func TestReplay_nonceIsFreshAndOutputOtherwiseDeterministic(t *testing.T) {
	in, outAudio := mockAudio()
	a, err := Render(mockResult(), mockArtifacts(t), in, outAudio, Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(mockResult(), mockArtifacts(t), in, outAudio, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if a.Nonce == "" || a.Nonce == b.Nonce || len(a.Nonce) != 32 {
		t.Errorf("nonces %q and %q", a.Nonce, b.Nonce)
	}
	if normalizeHTML(a.HTML, a.Nonce) != normalizeHTML(b.HTML, b.Nonce) || string(a.ReplayJSON) != string(b.ReplayJSON) {
		t.Error("two renders of the same call differ beyond the nonce")
	}
}

func TestReplay_noTurnsAndUnsortedTurns(t *testing.T) {
	in, out := mockAudio()
	res := mockResult()
	res.Turns = nil
	o, err := Render(res, mockArtifacts(t), in, out, Options{Nonce: testNonce})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, o.HTML, "No turns were observed.")
	if problems := validateHTML(o.HTML); len(problems) > 0 {
		t.Errorf("invalid HTML: %v", problems)
	}

	res = mockResult()
	res.Turns[0], res.Turns[4] = res.Turns[4], res.Turns[0]
	o, err = Render(res, mockArtifacts(t), in, out, Options{Nonce: testNonce})
	if err != nil {
		t.Fatal(err)
	}
	var doc Document
	if err := json.Unmarshal(o.ReplayJSON, &doc); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(doc.Turns); i++ {
		if doc.Turns[i].StartMs < doc.Turns[i-1].StartMs || doc.Turns[i].Index != i+1 {
			t.Errorf("turns are not ordered by start: %+v", doc.Turns)
		}
	}
}

func TestReplay_channelMappingFollowsTheScenario(t *testing.T) {
	out := renderMock(t, func(r *VoiceRunResult, _ Artifacts) {
		r.Scenario.Audio.Channels = common.VoiceChannels{Caller: "R", Agent: "L"}
	})
	mustContain(t, out.HTML, `data-mode="L" aria-pressed="false">Agent (L)`, `data-mode="R" aria-pressed="false">Caller (R)`, `Caller (R)</th>`)
}

func TestWordErrorRate(t *testing.T) {
	cases := []struct {
		ref, hyp string
		want     float64
	}{
		{"Hello, world!", "hello world", 0},
		{"a b c d", "a x c", 0.5},
		{"one two", "", 1},
		{"", "", 0},
		{"", "noise", 1},
		{"it's fine", "its fine", 0.5},
	}
	for _, c := range cases {
		if got := WordErrorRate(c.ref, c.hyp); got != c.want {
			t.Errorf("WER(%q, %q) = %v, want %v", c.ref, c.hyp, got, c.want)
		}
	}
}

func TestValidator_rejectsBrokenPages(t *testing.T) {
	broken := map[string]string{
		"no doctype":      "<html lang=\"en\"></html>",
		"unclosed":        "<!doctype html>\n<html lang=\"en\"><head><title>t</title></head><body><main><div></main></body></html>",
		"script no nonce": "<!doctype html>\n<html lang=\"en\"><head><title>t</title></head><body><main></main><script>1</script></body></html>",
		"duplicate id":    "<!doctype html>\n<html lang=\"en\"><head><title>t</title></head><body><main><p id=\"a\"></p><p id=\"a\"></p></main></body></html>",
		"li outside list": "<!doctype html>\n<html lang=\"en\"><head><title>t</title></head><body><main><li>x</li></main></body></html>",
		"event handler":   "<!doctype html>\n<html lang=\"en\"><head><title>t</title></head><body><main><p onclick=\"x\"></p></main></body></html>",
	}
	for name, page := range broken {
		if len(validateHTML(page)) == 0 {
			t.Errorf("%s: the validator accepted a broken page", name)
		}
	}
}

// section returns the page text from the element carrying marker to its closing tag.
func section(t *testing.T, page, marker string) string {
	t.Helper()
	i := strings.Index(page, marker)
	if i < 0 {
		t.Fatalf("page has no element with %s", marker)
	}
	start := strings.LastIndex(page[:i], "<")
	m := regexp.MustCompile(`^<([a-z0-9]+)`).FindStringSubmatch(page[start:])
	tag := m[1]
	rest := page[start:]
	depth := 0
	for _, loc := range regexp.MustCompile(`</?`+tag+`\b[^>]*>`).FindAllStringIndex(rest, -1) {
		if rest[loc[0]+1] == '/' {
			depth--
		} else {
			depth++
		}
		if depth == 0 {
			return rest[:loc[1]]
		}
	}
	t.Fatalf("element with %s is not closed", marker)
	return ""
}
