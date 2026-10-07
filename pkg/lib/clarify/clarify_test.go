package clarify_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/clarify"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/notify"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestClarify_AC1_requestDeliversAndParks(t *testing.T) {
	e := newEnv(t)
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	e.park(t)

	if !out.Awaiting || out.Request.Status != common.ClarificationStatusOpen || out.Request.ID == "" {
		t.Fatalf("outcome = %+v, want an open request that parks the run", out)
	}
	row, err := e.store.Get(ctx, out.Request.ID)
	if err != nil {
		t.Fatalf("row not stored: %v", err)
	}
	if row.Status != common.ClarificationStatusOpen || row.RunID != e.run.ID || row.Stage != common.StageS06 || len(row.Questions) != 2 {
		t.Errorf("row = %+v", row)
	}
	if want := e.clock.Now().Add(72 * time.Hour); row.ExpiresAt == nil || !row.ExpiresAt.Equal(want) {
		t.Errorf("expires_at = %v, want %v", row.ExpiresAt, want)
	}

	cs := comments(t, e)
	if len(cs) != 1 {
		t.Fatalf("tracker comments = %d, want 1", len(cs))
	}
	for _, want := range []string{"1. How do I run the service?", "2. Which URL serves the staging environment?", `/forge-qa answer <n> "…"`} {
		if !strings.Contains(cs[0].Body, want) {
			t.Errorf("comment lacks %q:\n%s", want, cs[0].Body)
		}
	}
	if cs[0].Marker != clarify.MarkerPrefix+row.ID {
		t.Errorf("marker = %q", cs[0].Marker)
	}

	msgs := e.notifier.Messages()
	if clarify.EventRequested != notify.EventClarificationRequested {
		t.Errorf("EventRequested = %q, want the notifier constant %q", clarify.EventRequested, notify.EventClarificationRequested)
	}
	if len(msgs) != 1 || msgs[0].Event != notify.EventClarificationRequested {
		t.Fatalf("notifier messages = %+v, want one clarification.requested", msgs)
	}
	if msgs[0].Payload["clarificationId"] != row.ID || msgs[0].Payload["questionCount"] != 2 {
		t.Errorf("payload = %+v", msgs[0].Payload)
	}
	if evs := e.bus.EventsOfType(bus.TypeClarificationRequested); len(evs) != 1 {
		t.Errorf("clarification.requested events = %d, want 1", len(evs))
	}
	if got := strings.Join(row.Channels, ","); got != "console,jira,slack" {
		t.Errorf("channels = %q", got)
	}
	if runs, _ := e.runs.History(ctx, project, ticket); runs[0].Status != common.RunStatusAwaiting {
		t.Errorf("run status = %s, want awaiting", runs[0].Status)
	}
}

func TestClarify_AC1_repeatedRequestReusesTheOpenRow(t *testing.T) {
	e := newEnv(t)
	first, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	second, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	if first.Request.ID != second.Request.ID {
		t.Errorf("a retried stage opened %s after %s", second.Request.ID, first.Request.ID)
	}
	if len(e.notifier.Messages()) != 1 || len(comments(t, e)) != 1 {
		t.Errorf("a retry delivered the request twice")
	}
}

func TestClarify_AC1_deliveryFailureStillParks(t *testing.T) {
	e := newEnv(t)
	e.tracker.FailWith("UpsertComment", errors.New("jira down"))
	e.notifier.FailWith("Send", errors.New("slack down"))
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	if strings.Join(out.DeliveryErrors, ",") != "jira,slack" {
		t.Errorf("delivery errors = %v", out.DeliveryErrors)
	}
	row, _ := e.store.Get(ctx, out.Request.ID)
	if strings.Join(row.Channels, ",") != "console" {
		t.Errorf("channels = %v, want only console", row.Channels)
	}
}

func TestClarify_AC1_ttlComesFromConfig(t *testing.T) {
	e := newEnv(t, withConfig(common.ClarificationConfig{Mode: common.ClarificationModeAsk, TTLHours: 24}))
	out, err := e.eng.Ask(ctx, e.run, common.StageS03b, twoQuestions()[:1])
	mustAwait(t, err)
	if want := e.clock.Now().Add(24 * time.Hour); !out.Request.ExpiresAt.Equal(want) {
		t.Errorf("expires_at = %v, want %v", out.Request.ExpiresAt, want)
	}
}

func TestClarify_AC2_answersWriteMemoryAndResumeOnce(t *testing.T) {
	e := newEnv(t)
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	e.park(t)
	id := out.Request.ID

	req, err := e.eng.Answer(ctx, id, 1, "make run", "dana")
	if err != nil {
		t.Fatalf("Answer 1: %v", err)
	}
	if req.Status != common.ClarificationStatusOpen {
		t.Errorf("status after one answer = %s, want open", req.Status)
	}
	if n := len(e.bus.EventsOfType(bus.TypeRunResumed)); n != 0 {
		t.Fatalf("run.resumed published %d times after the first answer", n)
	}
	req, err = e.eng.Answer(ctx, id, 2, "https://staging.example.test", "dana")
	if err != nil {
		t.Fatalf("Answer 2: %v", err)
	}
	if req.Status != common.ClarificationStatusAnswered || len(req.Answers) != 2 {
		t.Errorf("request = %+v, want answered with two answers", req)
	}

	mem := qaAnswers(t, e)
	if len(mem) != 2 {
		t.Fatalf("qa_answers entries = %d, want 2", len(mem))
	}
	for _, m := range mem {
		if m.Confidence != 1.0 || m.Status != common.MemoryStatusActive {
			t.Errorf("entry %+v, want active at confidence 1.0", m)
		}
	}
	if !strings.Contains(mem[0].Body+mem[1].Body, "make run") {
		t.Errorf("answers not stored: %q %q", mem[0].Body, mem[1].Body)
	}
	if evs := e.bus.EventsOfType(bus.TypeRunResumed); len(evs) != 1 || evs[0].Data["fromStage"] != "S06" {
		t.Fatalf("run.resumed events = %+v, want exactly one at S06", evs)
	}
	if n := len(e.bus.EventsOfType(bus.TypeClarificationAnswered)); n != 2 {
		t.Errorf("clarification.answered events = %d, want 2", n)
	}
	if n := len(e.runs.CallsTo("Resume")); n != 1 {
		t.Errorf("Resume calls = %d, want 1", n)
	}

	if _, err := e.eng.Answer(ctx, id, 2, "https://staging.example.test", "dana"); err != nil {
		t.Fatalf("repeating an answer: %v", err)
	}
	if n := len(e.bus.EventsOfType(bus.TypeRunResumed)); n != 1 {
		t.Errorf("a repeated answer resumed the run again (%d events)", n)
	}
}

func TestClarify_AC2_answerValidation(t *testing.T) {
	e := newEnv(t)
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	cases := []struct {
		name string
		id   string
		n    int
		text string
		want error
	}{
		{"unknown id", "nope", 1, "x", ports.ErrNotFound},
		{"unknown n", out.Request.ID, 9, "x", ports.ErrInvalid},
		{"empty text", out.Request.ID, 1, "  ", ports.ErrInvalid},
	}
	for _, c := range cases {
		if _, err := e.eng.Answer(ctx, c.id, c.n, c.text, "dana"); !errors.Is(err, c.want) {
			t.Errorf("%s: error = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestClarify_AC2_resumeFailureIsRetriedByTheNextAnswer(t *testing.T) {
	e := newEnv(t)
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions()[:1])
	mustAwait(t, err)
	e.park(t)
	e.runs.FailWith("Resume", errors.New("api down"))
	if _, err := e.eng.Answer(ctx, out.Request.ID, 1, "make run", "dana"); err == nil {
		t.Fatal("Answer hid a failed resume")
	}
	e.runs.ClearFailures()
	if _, err := e.eng.Answer(ctx, out.Request.ID, 1, "make run", "dana"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if n := len(e.bus.EventsOfType(bus.TypeRunResumed)); n != 1 {
		t.Errorf("run.resumed events = %d, want 1", n)
	}
}

func TestClarify_AC3_memoryAnswerReplacesTheQuestion(t *testing.T) {
	e := newEnv(t)
	if _, err := e.memory.AnswerFromClarification(ctx, project,
		common.ClarificationQuestion{N: 1, Text: "How do I run the service?"}, common.ClarificationAnswer{N: 1, Text: "make run"}); err != nil {
		t.Fatalf("seed MEMORY: %v", err)
	}
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, []common.ClarificationQuestion{{N: 1, Text: "How do I run the service?"}})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if out.Awaiting || out.Request.ID != "" || out.Request.Status != common.ClarificationStatusAnswered {
		t.Errorf("outcome = %+v, want answered with no row", out)
	}
	if len(out.MemoryHits) != 1 || out.MemoryHits[0].Answer != "make run" || out.MemoryHits[0].N != 1 || out.MemoryHits[0].EntryID == "" {
		t.Errorf("memory hits = %+v", out.MemoryHits)
	}
	if rows, _ := e.store.ListByRun(ctx, e.run.ID); len(rows) != 0 {
		t.Errorf("rows = %d, want none", len(rows))
	}
	if len(e.notifier.Messages()) != 0 || len(comments(t, e)) != 0 {
		t.Error("a memory hit still asked a person")
	}
}

func TestClarify_AC3_similarQuestionAndOtherSectionsHit(t *testing.T) {
	e := newEnv(t)
	if _, err := e.memory.AnswerFromClarification(ctx, project,
		common.ClarificationQuestion{N: 1, Text: "How do I run the service?"}, common.ClarificationAnswer{N: 1, Text: "make run"}); err != nil {
		t.Fatal(err)
	}
	entry, err := e.memory.Propose(ctx, common.MemoryEntry{ProjectID: project, Section: common.MemorySectionEnvironments, Body: "Which URL serves the staging environment? https://staging.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.memory.Confirm(ctx, entry.ID, "dana"); err != nil {
		t.Fatal(err)
	}
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, []common.ClarificationQuestion{
		{Text: "How do I run the service"},
		{Text: "Which URL serves the staging environment"},
		{Text: "What is the totally unrelated gizmo flavour?"},
	})
	mustAwait(t, err)
	if len(out.MemoryHits) != 2 || out.MemoryHits[0].Answer != "make run" || out.MemoryHits[0].N != 1 || out.MemoryHits[1].Section != "environments" {
		t.Fatalf("memory hits = %+v, want the first two questions", out.MemoryHits)
	}
	if len(out.Request.Questions) != 1 || out.Request.Questions[0].N != 3 {
		t.Errorf("open questions = %+v, want only question 3", out.Request.Questions)
	}
}

func TestClarify_AC3_withoutModelsMatchesQuestionText(t *testing.T) {
	e := newEnv(t, withoutModels())
	if _, err := e.memory.AnswerFromClarification(ctx, project,
		common.ClarificationQuestion{N: 1, Text: "How do I run the service?"}, common.ClarificationAnswer{N: 1, Text: "make run"}); err != nil {
		t.Fatal(err)
	}
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, []common.ClarificationQuestion{{N: 1, Text: "how do I run the service"}})
	if err != nil || len(out.MemoryHits) != 1 {
		t.Fatalf("Ask = %+v, %v; want a memory hit by text", out, err)
	}
}

func TestClarify_AC3_embeddingFailureFallsBackToText(t *testing.T) {
	e := newEnv(t)
	e.embed.fail = errors.New("embed down")
	_, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
}

func TestClarify_AC4_assumeModeRecordsAndDoesNotPark(t *testing.T) {
	e := newEnv(t, withConfig(common.ClarificationConfig{Mode: common.ClarificationModeAssumeAndFlag}))
	e.embed.reply = "  make run  "
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	if err != nil {
		t.Fatalf("assume mode must not park, got %v", err)
	}
	if out.Awaiting || out.Request.Status != common.ClarificationStatusAssumed {
		t.Fatalf("outcome = %+v, want assumed and not awaiting", out)
	}
	if len(out.Assumptions) != 2 || out.Assumptions[0].Answer != "make run" || out.Assumptions[0].Question != "How do I run the service?" {
		t.Errorf("assumptions = %+v", out.Assumptions)
	}
	if len(out.RiskNotes) != 2 || !strings.HasPrefix(out.RiskNotes[0], "RISK:") || !strings.Contains(out.RiskNotes[0], "How do I run the service?") {
		t.Errorf("risk notes = %v", out.RiskNotes)
	}
	row, err := e.store.Get(ctx, out.Request.ID)
	if err != nil || row.Status != common.ClarificationStatusAssumed || row.ExpiresAt != nil {
		t.Errorf("row = %+v, %v", row, err)
	}
	if len(e.notifier.Messages()) != 0 || len(comments(t, e)) != 0 {
		t.Error("assume mode pinged a person")
	}

	notes, err := e.eng.RiskNotes(ctx, e.run.ID)
	if err != nil || len(notes) != 2 {
		t.Fatalf("RiskNotes = %v, %v", notes, err)
	}
	as, _ := e.eng.Assumptions(ctx, e.run.ID)
	if len(as) != 2 {
		t.Errorf("Assumptions = %+v", as)
	}
}

func TestClarify_AC4_assumedRequestRejectsAnswers(t *testing.T) {
	e := newEnv(t, withConfig(common.ClarificationConfig{Mode: common.ClarificationModeAssumeAndFlag}))
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.eng.Answer(ctx, out.Request.ID, 1, "make run", "dana"); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("error = %v, want ErrInvalidState", err)
	}
}

func TestClarify_AC4_assumeWithoutAModelSaysUnknown(t *testing.T) {
	e := newEnv(t, withoutModels(), withConfig(common.ClarificationConfig{Mode: common.ClarificationModeAssumeAndFlag}))
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions()[:1])
	if err != nil || !strings.Contains(out.Assumptions[0].Answer, "unknown") {
		t.Fatalf("assumptions = %+v, %v", out.Assumptions, err)
	}
}

func TestClarify_AC4_assumeStillUsesMemory(t *testing.T) {
	e := newEnv(t, withConfig(common.ClarificationConfig{Mode: common.ClarificationModeAssumeAndFlag}))
	if _, err := e.memory.AnswerFromClarification(ctx, project,
		common.ClarificationQuestion{N: 1, Text: "How do I run the service?"}, common.ClarificationAnswer{N: 1, Text: "make run"}); err != nil {
		t.Fatal(err)
	}
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.MemoryHits) != 1 || len(out.Assumptions) != 1 || out.Assumptions[0].N != 2 {
		t.Errorf("outcome = %+v, want one memory hit and one assumption", out)
	}
}

func TestClarify_AC5_expireKicksBackWithUnansweredQuestions(t *testing.T) {
	e := newEnv(t)
	out, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	e.park(t)
	if _, err := e.eng.Answer(ctx, out.Request.ID, 1, "make run", "dana"); err != nil {
		t.Fatal(err)
	}

	e.clock.Advance(71 * time.Hour)
	if done, err := e.eng.Expire(ctx); err != nil || len(done) != 0 {
		t.Fatalf("Expire before the ttl = %v, %v", done, err)
	}
	e.clock.Advance(2 * time.Hour)
	done, err := e.eng.Expire(ctx)
	if err != nil || len(done) != 1 || done[0].Status != common.ClarificationStatusExpired {
		t.Fatalf("Expire = %+v, %v", done, err)
	}

	row, _ := e.store.Get(ctx, out.Request.ID)
	if row.Status != common.ClarificationStatusExpired {
		t.Errorf("status = %s, want expired", row.Status)
	}
	if k := e.kicker.all(); len(k) != 1 || k[0].RunID != e.run.ID || k[0].ProjectID != project || k[0].Reason != clarify.ReasonExpired {
		t.Errorf("kicks = %+v", k)
	}
	cs := comments(t, e)
	if len(cs) != 1 {
		t.Fatalf("comments = %d, want the request comment updated in place", len(cs))
	}
	if !strings.Contains(cs[0].Body, "2. Which URL serves the staging environment?") || strings.Contains(cs[0].Body, "How do I run the service?") {
		t.Errorf("expiry comment must list only the unanswered question:\n%s", cs[0].Body)
	}
	evs := e.bus.EventsOfType(bus.TypeRunKickedBack)
	if len(evs) != 1 || evs[0].Data["reason"] != clarify.ReasonExpired {
		t.Fatalf("run.kicked_back events = %+v", evs)
	}
	if missing, _ := evs[0].Data["missing"].([]any); len(missing) != 1 || missing[0] != "Which URL serves the staging environment?" {
		t.Errorf("missing = %v", evs[0].Data["missing"])
	}

	if _, err := e.eng.Answer(ctx, out.Request.ID, 2, "late", "dana"); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("answering an expired request: %v", err)
	}
	if again, _ := e.eng.Expire(ctx); len(again) != 0 {
		t.Errorf("a second sweep expired %d requests", len(again))
	}
}

func TestClarify_AC5_sweepContinuesPastAFailingRun(t *testing.T) {
	e := newEnv(t)
	_, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	e.kicker.fail = errors.New("runner down")
	e.clock.Advance(73 * time.Hour)
	if _, err := e.eng.Expire(ctx); err == nil {
		t.Fatal("Expire hid a kick-back failure")
	}
}

func TestClarify_AC6_portRoundTrip(t *testing.T) {
	e := newEnv(t)
	var p ports.Clarify = e.eng.Port()
	req, err := p.Request(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	e.park(t)
	if req.Status != common.ClarificationStatusOpen {
		t.Fatalf("request = %+v", req)
	}
	if _, err := p.Answer(ctx, req.ID, 1, "make run", "dana"); err != nil {
		t.Fatal(err)
	}
	done, err := p.Answer(ctx, req.ID, 2, "https://staging.example.test", "dana")
	if err != nil || done.Status != common.ClarificationStatusAnswered {
		t.Fatalf("Answer = %+v, %v", done, err)
	}
	again, err := p.Request(ctx, e.run, common.StageS06, twoQuestions()[:1])
	if err != nil || again.Status != common.ClarificationStatusAnswered || len(again.Answers) != 1 || again.Answers[0].Text != "make run" {
		t.Errorf("a re-asked stage = %+v, %v; want the stored answer without a question", again, err)
	}
	if _, err := p.Answer(ctx, "missing", 1, "x", "dana"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
}

func TestClarify_AC6_requestValidation(t *testing.T) {
	e := newEnv(t)
	bad := []struct {
		name string
		run  common.Run
		st   common.StageID
		qs   []common.ClarificationQuestion
	}{
		{"no run", common.Run{}, common.StageS06, twoQuestions()},
		{"no stage", e.run, "", twoQuestions()},
		{"no questions", e.run, common.StageS06, nil},
		{"blank text", e.run, common.StageS06, []common.ClarificationQuestion{{N: 1, Text: " "}}},
		{"duplicate number", e.run, common.StageS06, []common.ClarificationQuestion{{N: 1, Text: "a"}, {N: 1, Text: "b"}}},
	}
	for _, c := range bad {
		if _, err := e.eng.Ask(ctx, c.run, c.st, c.qs); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", c.name, err)
		}
	}
}

func TestClarify_AC6_newReportsMissingDeps(t *testing.T) {
	_, err := clarify.New(clarify.Deps{}, clarify.Options{})
	if !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), "Store") || !strings.Contains(err.Error(), "Kicker") {
		t.Errorf("error = %v", err)
	}
}

func TestClarify_AC6_configErrorStopsTheRequest(t *testing.T) {
	e := newEnv(t, func(d *clarify.Deps, e *env) { d.Config = e.config })
	if _, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions()); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("error = %v, want the config error", err)
	}
}

func TestClarify_AC6_portPassesTheClarifyConformanceSuite(t *testing.T) {
	portstest.ClarifySuite(t, func() ports.Clarify {
		e := newEnv(t, func(d *clarify.Deps, _ *env) { d.Runs = anyRuns{d.Runs} })
		return e.eng.Port()
	})
}

func TestClarify_AC1_retryShrunkByMemoryReusesTheOpenRow(t *testing.T) {
	e := newEnv(t)
	first, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	if _, err := e.memory.AnswerFromClarification(ctx, project,
		common.ClarificationQuestion{N: 1, Text: "How do I run the service?"}, common.ClarificationAnswer{N: 1, Text: "make run"}); err != nil {
		t.Fatalf("seed MEMORY: %v", err)
	}
	second, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions())
	mustAwait(t, err)
	if second.Request.ID != first.Request.ID {
		t.Errorf("retry opened %s after %s", second.Request.ID, first.Request.ID)
	}
	rows, _ := e.store.ListByRun(ctx, e.run.ID)
	open := 0
	for _, r := range rows {
		if r.Status == common.ClarificationStatusOpen {
			open++
		}
	}
	if len(rows) != 1 || open != 1 {
		t.Errorf("rows = %d, open = %d; want one open row", len(rows), open)
	}
	if len(e.notifier.Messages()) != 1 || len(comments(t, e)) != 1 {
		t.Error("the retry delivered the request again")
	}
}

func TestClarify_AC1_differentQuestionsCloseTheOriginalRow(t *testing.T) {
	e := newEnv(t)
	first, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions()[:1])
	mustAwait(t, err)
	second, err := e.eng.Ask(ctx, e.run, common.StageS06, []common.ClarificationQuestion{{N: 1, Text: "Which branch holds the fixtures?"}})
	mustAwait(t, err)
	if second.Request.ID == first.Request.ID {
		t.Fatal("different questions reused the old row")
	}
	old, err := e.store.Get(ctx, first.Request.ID)
	if err != nil || old.Status == common.ClarificationStatusOpen {
		t.Errorf("original row = %+v, %v; want it closed", old.Status, err)
	}
	if cur, ok, _ := e.store.FindOpen(ctx, e.run.ID, common.StageS06); !ok || cur.ID != second.Request.ID {
		t.Errorf("open row = %+v, want %s", cur.ID, second.Request.ID)
	}
}

func TestClarify_AC4_assumeModePublishesNoClarificationRequested(t *testing.T) {
	e := newEnv(t, withConfig(common.ClarificationConfig{Mode: common.ClarificationModeAssumeAndFlag}))
	if _, err := e.eng.Ask(ctx, e.run, common.StageS06, twoQuestions()); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if evs := e.bus.EventsOfType(bus.TypeClarificationRequested); len(evs) != 0 {
		t.Errorf("assume mode published %d clarification.requested events", len(evs))
	}
}
