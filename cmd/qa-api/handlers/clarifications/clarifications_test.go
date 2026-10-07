package clarifications_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	api "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/clarifications"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func TestClarifications_AC1_twoAnswersWriteMemoryAndResumeOnce(t *testing.T) {
	g := newRig(t)
	run, rec := g.twoBlocking(t)

	first := decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)
	if first.Status != common.ClarificationStatusOpen || first.Resumed {
		t.Fatalf("after answer 1: status %s resumed %v, want open and not resumed", first.Status, first.Resumed)
	}
	if got := g.runStatus(t, run); got != common.RunStatusAwaiting {
		t.Fatalf("run after answer 1 = %s, want awaiting: question 2 still blocks", got)
	}
	if n := len(g.bus.EventsOfType(bus.TypeRunResumed)); n != 0 {
		t.Fatalf("run.resumed published %d times after answer 1, want 0", n)
	}

	second := decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":2,"text":"docker compose -f test.yml up"}`), http.StatusOK)
	if second.Status != common.ClarificationStatusAnswered || !second.Resumed {
		t.Fatalf("after answer 2: status %s resumed %v, want answered and resumed", second.Status, second.Resumed)
	}
	if len(second.Answers) != 2 || second.Answers[1].Text != "docker compose -f test.yml up" || second.Answers[1].Actor != "u-qa" || second.Answers[1].At.IsZero() {
		t.Errorf("answers = %+v, want both with actor u-qa and a time", second.Answers)
	}

	entries := g.answers(t)
	if len(entries) != 2 {
		t.Fatalf("qa_answers entries = %d, want 2", len(entries))
	}
	for _, e := range entries {
		if e.Section != common.MemorySectionQaAnswers || e.Confidence != 1.0 || e.Status != common.MemoryStatusActive {
			t.Errorf("entry = %+v, want section qa_answers, confidence 1.0, active", e)
		}
	}
	bodies := entries[0].Body + "|" + entries[1].Body
	for _, want := range []string{"How do I run the service?", "make run", "docker compose -f test.yml up"} {
		if !strings.Contains(bodies, want) {
			t.Errorf("memory bodies %q lack %q", bodies, want)
		}
	}

	if n := len(g.bus.EventsOfType(bus.TypeClarificationAnswered)); n != 2 {
		t.Errorf("clarification.answered published %d times, want 2", n)
	}
	resumed := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(resumed) != 1 {
		t.Fatalf("run.resumed published %d times, want 1", len(resumed))
	}
	if d := resumed[0].Data; d["runId"] != run.ID || d["fromStage"] != "S06" || d["actor"] != "u-qa" {
		t.Errorf("run.resumed data = %v, want runId %s at S06 by u-qa", d, run.ID)
	}
	if got := g.runStatus(t, run); got != common.RunStatusRunning {
		t.Errorf("run after answer 2 = %s, want running", got)
	}
	answered := g.bus.EventsOfType(bus.TypeClarificationAnswered)
	if d := answered[1].Data; d["clarificationId"] != rec.ID || d["runId"] != run.ID || d["actor"] != "u-qa" || fmt.Sprint(d["n"]) != "2" {
		t.Errorf("clarification.answered data = %v", d)
	}
}

func TestClarifications_AC1_aNonBlockingQuestionDoesNotHoldTheRun(t *testing.T) {
	g := newRig(t)
	run := g.run(t, authtest.ProjectHOS, ticketRef, common.RunStatusAwaiting)
	rec := g.open(t, run, blocking(1, "How do I run it?", "step-1"), blocking(2, "Which region?"))

	got := decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)
	if !got.Resumed || got.Status != common.ClarificationStatusOpen {
		t.Fatalf("resumed %v status %s, want resumed while question 2 stays open", got.Resumed, got.Status)
	}
	later := decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":2,"text":"eu"}`), http.StatusOK)
	if later.Resumed || later.Status != common.ClarificationStatusAnswered {
		t.Errorf("late answer: resumed %v status %s, want not resumed again and answered", later.Resumed, later.Status)
	}
	if n := len(g.bus.EventsOfType(bus.TypeRunResumed)); n != 1 {
		t.Errorf("run.resumed published %d times, want 1", n)
	}
}

func TestClarifications_AC1_aRunParkedOnTheWholeRequestResumesOnAnyAnswer(t *testing.T) {
	g := newRig(t)
	run := g.run(t, authtest.ProjectHOS, ticketRef, common.RunStatusAwaiting)
	rec := g.open(t, run, blocking(1, "Which branch?"), blocking(2, "Which region?"))

	got := decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":2,"text":"eu"}`), http.StatusOK)
	if !got.Resumed || g.runStatus(t, run) != common.RunStatusRunning {
		t.Fatalf("resumed %v, run %s, want the first answer to resume the run", got.Resumed, g.runStatus(t, run))
	}
}

func TestClarifications_AC1_aRunThatIsNotAwaitingIsLeftAlone(t *testing.T) {
	g := newRig(t)
	run := g.run(t, authtest.ProjectHOS, ticketRef, common.RunStatusRunning)
	rec := g.open(t, run, blocking(1, "How do I run it?", "step-1"))

	got := decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)
	if got.Resumed || got.Status != common.ClarificationStatusAnswered {
		t.Fatalf("resumed %v status %s, want answered without a resume", got.Resumed, got.Status)
	}
	if n := len(g.bus.EventsOfType(bus.TypeRunResumed)); n != 0 {
		t.Errorf("run.resumed published %d times for a run that was not awaiting", n)
	}
}

func TestClarifications_AC1_aFailedMemoryWriteStoresNoAnswer(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	g.memory.FailWith("AnswerFromClarification", errors.New("memory down"))

	if code := g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`).Code; code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", code)
	}
	got, err := g.store.Get(context.Background(), rec.ID)
	if err != nil || len(got.Answers) != 0 || got.Status != common.ClarificationStatusOpen {
		t.Fatalf("record = %+v, %v; want the answer not stored", got, err)
	}
	g.memory.ClearFailures()
	decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)
}

func TestClarifications_AC1_aFailedBusPublishDoesNotUndoTheAnswer(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	g.svc.Bus = failingBus{}

	got := decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)
	if len(got.Answers) != 1 || len(g.answers(t)) != 1 {
		t.Fatalf("answers = %d, memory = %d, want the answer kept", len(got.Answers), len(g.answers(t)))
	}
}

type failingBus struct{}

func (failingBus) Publish(context.Context, bus.Event) error { return errors.New("bus down") }

func TestClarifications_AC2_unknownQuestionIs404(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)

	wantError(t, g.qaAnswer(rec.ID, `{"n":7,"text":"x"}`), http.StatusNotFound, "unknown_question")
	if len(g.answers(t)) != 0 || len(g.bus.Events()) != 0 {
		t.Errorf("a refused answer wrote memory or published: %d entries, %d events", len(g.answers(t)), len(g.bus.Events()))
	}
}

func TestClarifications_AC2_aClosedClarificationIs409(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)
	decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":2,"text":"make it"}`), http.StatusOK)
	events := len(g.bus.Events())

	wantError(t, g.qaAnswer(rec.ID, `{"n":1,"text":"again"}`), http.StatusConflict, "conflict")
	wantError(t, g.qaAnswer(rec.ID, `{"n":7,"text":"again"}`), http.StatusConflict, "conflict")
	if len(g.answers(t)) != 2 || len(g.bus.Events()) != events {
		t.Errorf("a refused answer wrote memory or published")
	}
}

func TestClarifications_AC2_theSameQuestionAnsweredTwiceIs409(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)

	wantError(t, g.qaAnswer(rec.ID, `{"n":1,"text":"make it"}`), http.StatusConflict, "conflict")
	got, _ := g.store.Get(context.Background(), rec.ID)
	if len(got.Answers) != 1 || got.Answers[0].Text != "make run" || len(g.answers(t)) != 1 {
		t.Errorf("answers = %+v, memory = %d, want the first answer kept", got.Answers, len(g.answers(t)))
	}
}

func TestClarifications_AC2_badBodiesAndUnknownIds(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	for name, tc := range map[string]struct {
		id, body string
		status   int
		code     string
	}{
		"blank text":    {rec.ID, `{"n":1,"text":"   "}`, http.StatusUnprocessableEntity, "unprocessable"},
		"missing n":     {rec.ID, `{"text":"x"}`, http.StatusUnprocessableEntity, "unprocessable"},
		"unknown field": {rec.ID, `{"n":1,"text":"x","extra":1}`, http.StatusBadRequest, "bad_request"},
		"not json":      {rec.ID, `nope`, http.StatusBadRequest, "bad_request"},
		"unknown id":    {"01NOSUCH", `{"n":1,"text":"x"}`, http.StatusNotFound, "not_found"},
	} {
		t.Run(name, func(t *testing.T) { wantError(t, g.qaAnswer(tc.id, tc.body), tc.status, tc.code) })
	}
	if len(g.answers(t)) != 0 {
		t.Errorf("a refused answer wrote memory")
	}
}

func TestClarifications_AC3_assumeAndFlagStoresAssumedWithoutParkingTheRun(t *testing.T) {
	g := newRig(t)
	g.mode = common.ClarificationModeAssumeAndFlag
	run := g.run(t, authtest.ProjectHOS, ticketRef, common.RunStatusRunning)
	rec, err := g.svc.Open(context.Background(), run, common.StageS06,
		[]common.ClarificationQuestion{blocking(1, "How do I run it?", "step-1"), blocking(2, "Which region?")},
		map[int]string{1: "Assume `make run` starts the service."})
	if err != nil {
		t.Fatal(err)
	}

	list := decode[page](t, g.qaGet("/v1/clarifications"), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].ID != rec.ID {
		t.Fatalf("listing = %v, want the created clarification", ids(list.Items))
	}
	it := list.Items[0]
	if it.Status != common.ClarificationStatusAssumed || !it.Risk || it.RiskNote == "" {
		t.Errorf("status %s risk %v note %q, want assumed with the risk flag", it.Status, it.Risk, it.RiskNote)
	}
	if len(it.Assumptions) != 2 || it.Assumptions[0] != "Assume `make run` starts the service." || !strings.Contains(it.Assumptions[1], "question 2") {
		t.Errorf("assumptions = %q, want the scripted one then the default", it.Assumptions)
	}
	if it.Run.ID != run.ID || it.Run.Status != common.RunStatusRunning {
		t.Errorf("run = %+v, want %s still running", it.Run, run.ID)
	}
	if got := g.runStatus(t, run); got != common.RunStatusRunning {
		t.Errorf("run = %s, want running: assume_and_flag never parks", got)
	}
	if len(g.bus.Events()) != 0 {
		t.Errorf("events = %d, want none: nothing was asked of a person", len(g.bus.Events()))
	}
	wantError(t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusConflict, "conflict")
}

func TestClarifications_AC3_askModeStoresOpenWithNoAssumptions(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	if rec.Status != common.ClarificationStatusOpen || rec.Risk || len(rec.Assumptions) != 0 {
		t.Fatalf("record = %+v, want open without assumptions", rec)
	}
}

func TestClarifications_AC3_openRefusesAnEmptyQuestionList(t *testing.T) {
	g := newRig(t)
	run := g.run(t, authtest.ProjectHOS, ticketRef, common.RunStatusRunning)
	if _, err := g.svc.Open(context.Background(), run, common.StageS06, nil, nil); err == nil {
		t.Fatal("Open with no questions succeeded")
	}
}

func TestClarifications_AC4_aViewerCannotAnswerOrAssume(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	viewer := []reqOpt{as(authtest.TokenT1Viewer), project(authtest.ProjectHOS)}

	wantError(t, g.do(http.MethodPost, "/v1/clarifications/"+rec.ID+"/answers", `{"n":1,"text":"make run"}`, viewer...), http.StatusForbidden, "forbidden")
	wantError(t, g.do(http.MethodPost, "/v1/clarifications/"+rec.ID+"/assume", `{}`, viewer...), http.StatusForbidden, "forbidden")
	if g := decode[page](t, g.do(http.MethodGet, "/v1/clarifications", "", viewer...), http.StatusOK); len(g.Items) != 1 {
		t.Errorf("a viewer lists %d items, want 1: reading is allowed", len(g.Items))
	}
	if len(g.answers(t)) != 0 {
		t.Errorf("a forbidden answer wrote memory")
	}
}

func TestClarifications_AC4_anotherTenantGets404(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	other := []reqOpt{as(authtest.TokenT2QA), project(authtest.ProjectHOS)}

	wantError(t, g.do(http.MethodPost, "/v1/clarifications/"+rec.ID+"/answers", `{"n":1,"text":"make run"}`, other...), http.StatusNotFound, "not_found")
	wantError(t, g.do(http.MethodGet, "/v1/clarifications/"+rec.ID, "", other...), http.StatusNotFound, "not_found")
	wantError(t, g.do(http.MethodGet, "/v1/clarifications", "", other...), http.StatusNotFound, "not_found")
}

func TestClarifications_AC4_anotherProjectOfTheTenantGets404(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	loom := []reqOpt{as(authtest.TokenT1Loom), project(authtest.ProjectLoom)}

	wantError(t, g.do(http.MethodPost, "/v1/clarifications/"+rec.ID+"/answers", `{"n":1,"text":"make run"}`, loom...), http.StatusNotFound, "not_found")
	wantError(t, g.do(http.MethodGet, "/v1/clarifications/"+rec.ID, "", loom...), http.StatusNotFound, "not_found")
	wantError(t, g.do(http.MethodPost, "/v1/clarifications/"+rec.ID+"/assume", `{}`, as(authtest.TokenT1Admin), project(authtest.ProjectLoom)), http.StatusNotFound, "not_found")
	if list := decode[page](t, g.do(http.MethodGet, "/v1/clarifications", "", loom...), http.StatusOK); len(list.Items) != 0 {
		t.Errorf("p-loom lists %v, want nothing of p-hos", ids(list.Items))
	}
	if len(g.answers(t)) != 0 {
		t.Errorf("a cross-project answer wrote memory")
	}
}

func TestClarifications_AC4_aProjectIsRequiredAndABodyProjectIsIgnored(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)

	wantError(t, g.do(http.MethodGet, "/v1/clarifications", "", as(authtest.TokenT1QA)), http.StatusBadRequest, "bad_request")
	decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"x","projectId":"p-loom"}`), http.StatusOK)
	if entries := g.answers(t); len(entries) != 1 || entries[0].ProjectID != authtest.ProjectHOS {
		t.Errorf("memory entries = %+v, want one in p-hos: a body project is ignored", entries)
	}
}

func TestClarifications_AC4_everyRouteHasARoleRule(t *testing.T) {
	for _, tc := range []struct {
		method, pattern string
		allowed, denied common.Role
	}{
		{http.MethodGet, api.ListPath, common.RoleViewer, ""},
		{http.MethodGet, api.DetailPath, common.RoleViewer, ""},
		{http.MethodPost, api.AnswerPath, common.RoleQa, common.RoleViewer},
		{http.MethodPost, api.AnswerPath, common.RoleApprover, common.RoleViewer},
		{http.MethodPost, api.AssumePath, common.RoleProjectAdmin, common.RoleQa},
		{http.MethodPost, api.AssumePath, common.RoleTenantAdmin, common.RoleApprover},
	} {
		rule, ok := auth.Routes.Lookup(tc.method, tc.pattern)
		if !ok || !rule.Project {
			t.Fatalf("%s %s has no project scoped rule", tc.method, tc.pattern)
		}
		if !rule.Allows([]common.Role{tc.allowed}) {
			t.Errorf("%s %s refuses %s", tc.method, tc.pattern, tc.allowed)
		}
		if tc.denied != "" && rule.Allows([]common.Role{tc.denied}) {
			t.Errorf("%s %s allows %s", tc.method, tc.pattern, tc.denied)
		}
	}
}

func TestClarifications_AC5_listFiltersByStatusAndTicketRef(t *testing.T) {
	g := newRig(t)
	runA := g.run(t, authtest.ProjectHOS, "FQA-1", common.RunStatusAwaiting)
	runB := g.run(t, authtest.ProjectHOS, "FQA-2", common.RunStatusAwaiting)
	a := g.open(t, runA, blocking(1, "How do I run it?", "step-1"))
	b := g.open(t, runB, blocking(1, "Which region?", "step-9"))
	decode[api.AnswerResponse](t, g.qaAnswer(b.ID, `{"n":1,"text":"eu"}`), http.StatusOK)

	for query, want := range map[string][]string{
		"":                             {a.ID, b.ID},
		"?status=open":                 {a.ID},
		"?status=answered":             {b.ID},
		"?status=assumed":              nil,
		"?ticketRef=FQA-2":             {b.ID},
		"?ticketRef=FQA-404":           nil,
		"?status=open&ticketRef=FQA-2": nil,
	} {
		got := decode[page](t, g.qaGet("/v1/clarifications"+query), http.StatusOK)
		if !slices.Equal(ids(got.Items), want) && !(len(want) == 0 && len(got.Items) == 0) {
			t.Errorf("list %q = %v, want %v", query, ids(got.Items), want)
		}
	}
	wantError(t, g.qaGet("/v1/clarifications?status=bogus"), http.StatusBadRequest, "bad_request")
}

func TestClarifications_AC5_listItemsCarryQuestionsAnswersRunAndBlocks(t *testing.T) {
	g := newRig(t)
	run, rec := g.twoBlocking(t)
	decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)

	it := decode[page](t, g.qaGet("/v1/clarifications"), http.StatusOK).Items[0]
	if it.ID != rec.ID || it.TicketRef != ticketRef || it.Stage != common.StageS06 {
		t.Errorf("identity = %+v", it)
	}
	if len(it.Questions) != 2 || it.Questions[0].Text != "How do I run the service?" || !slices.Equal(it.Questions[0].Blocks, []string{"step-1"}) {
		t.Errorf("questions = %+v", it.Questions)
	}
	if len(it.Answers) != 1 || it.Answers[0].N != 1 || it.Answers[0].Text != "make run" || it.Answers[0].Actor != "u-qa" {
		t.Errorf("answers = %+v", it.Answers)
	}
	if !slices.Equal(it.Blocks, []string{"step-1", "step-2"}) {
		t.Errorf("blocks = %v, want both step ids", it.Blocks)
	}
	if it.Run.ID != run.ID || it.Run.Status != common.RunStatusAwaiting || it.Run.Href != "/v1/runs/"+run.ID {
		t.Errorf("run = %+v, want a link to the awaiting run", it.Run)
	}
	if it.Assumptions == nil || it.Risk {
		t.Errorf("assumptions %v risk %v, want an empty array and no risk", it.Assumptions, it.Risk)
	}
}

func TestClarifications_AC5_listPaginatesWithAnOpaqueCursor(t *testing.T) {
	g := newRig(t)
	var want []string
	for _, ticket := range []string{"FQA-1", "FQA-2", "FQA-3"} {
		run := g.run(t, authtest.ProjectHOS, ticket, common.RunStatusAwaiting)
		want = append(want, g.open(t, run, blocking(1, "Q?", "s")).ID)
	}

	first := decode[page](t, g.qaGet("/v1/clarifications?limit=2"), http.StatusOK)
	if !slices.Equal(ids(first.Items), want[:2]) || first.NextCursor == nil {
		t.Fatalf("first page = %v next %v", ids(first.Items), first.NextCursor)
	}
	second := decode[page](t, g.qaGet("/v1/clarifications?limit=2&cursor="+*first.NextCursor), http.StatusOK)
	if !slices.Equal(ids(second.Items), want[2:]) || second.NextCursor != nil {
		t.Fatalf("second page = %v next %v", ids(second.Items), second.NextCursor)
	}
	wantError(t, g.qaGet("/v1/clarifications?cursor=bogus"), http.StatusBadRequest, "bad_request")
	wantError(t, g.qaGet("/v1/clarifications?limit=0"), http.StatusBadRequest, "bad_request")
}

func TestClarifications_AC5_getReturnsOneClarification(t *testing.T) {
	g := newRig(t)
	run, rec := g.twoBlocking(t)

	it := decode[api.Item](t, g.qaGet("/v1/clarifications/"+rec.ID), http.StatusOK)
	if it.ID != rec.ID || len(it.Questions) != 2 || it.Run.ID != run.ID || it.Run.Status != common.RunStatusAwaiting {
		t.Errorf("item = %+v", it)
	}
	wantError(t, g.qaGet("/v1/clarifications/01NOSUCH"), http.StatusNotFound, "not_found")
}

func TestClarifications_AC5_assumeRecordsAssumptionsFlagsRiskAndResumes(t *testing.T) {
	g := newRig(t)
	run, rec := g.twoBlocking(t)

	got := decode[api.AnswerResponse](t, g.adminAssume(rec.ID, `{"assumptions":["Assume make run.","  ","Assume compose."]}`), http.StatusOK)
	if got.Status != common.ClarificationStatusAssumed || !got.Risk || got.RiskNote == "" || !got.Resumed {
		t.Fatalf("status %s risk %v note %q resumed %v", got.Status, got.Risk, got.RiskNote, got.Resumed)
	}
	if !slices.Equal(got.Assumptions, []string{"Assume make run.", "Assume compose."}) {
		t.Errorf("assumptions = %q", got.Assumptions)
	}
	if st := g.runStatus(t, run); st != common.RunStatusRunning {
		t.Errorf("run = %s, want resumed", st)
	}
	resumed := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(resumed) != 1 || resumed[0].Data["actor"] != "u-admin" {
		t.Errorf("run.resumed = %v, want one by u-admin", resumed)
	}
	if len(g.answers(t)) != 0 {
		t.Errorf("an assumption wrote %d MEMORY entries; only a person's answer does", len(g.answers(t)))
	}
	wantError(t, g.adminAssume(rec.ID, `{}`), http.StatusConflict, "conflict")
	wantError(t, g.qaAnswer(rec.ID, `{"n":1,"text":"late"}`), http.StatusConflict, "conflict")
}

func TestClarifications_AC5_assumeWithNoBodyUsesDefaultAssumptionsForUnansweredQuestions(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)
	decode[api.AnswerResponse](t, g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`), http.StatusOK)

	got := decode[api.AnswerResponse](t, g.adminAssume(rec.ID, ``), http.StatusOK)
	if len(got.Assumptions) != 1 || !strings.Contains(got.Assumptions[0], "question 2") {
		t.Errorf("assumptions = %q, want one default for question 2", got.Assumptions)
	}
	if len(got.Answers) != 1 {
		t.Errorf("answers = %+v, want the earlier answer kept", got.Answers)
	}
}

func TestClarifications_AC5_aQAUserCannotAssume(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)

	wantError(t, g.do(http.MethodPost, "/v1/clarifications/"+rec.ID+"/assume", `{}`, as(authtest.TokenT1QA), project(authtest.ProjectHOS)), http.StatusForbidden, "forbidden")
	if got, _ := g.store.Get(context.Background(), rec.ID); got.Status != common.ClarificationStatusOpen {
		t.Errorf("status = %s, want open", got.Status)
	}
}

func TestClarifications_AC5_anApproverCanAnswer(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)

	got := decode[api.AnswerResponse](t, g.do(http.MethodPost, "/v1/clarifications/"+rec.ID+"/answers", `{"n":1,"text":"make run"}`,
		as(authtest.TokenT1Approver), project(authtest.ProjectHOS)), http.StatusOK)
	if got.Answers[0].Actor != "u-appr" {
		t.Errorf("actor = %q, want u-appr", got.Answers[0].Actor)
	}
}

func TestClarifications_AC5_concurrentAnswersToOneQuestionStoreExactlyOne(t *testing.T) {
	g := newRig(t)
	_, rec := g.twoBlocking(t)

	codes := make(chan int, 8)
	for range cap(codes) {
		go func() { codes <- g.qaAnswer(rec.ID, `{"n":1,"text":"make run"}`).Code }()
	}
	ok := 0
	for range cap(codes) {
		switch c := <-codes; c {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
		default:
			t.Errorf("status = %d, want 200 or 409", c)
		}
	}
	if ok != 1 || len(g.answers(t)) != 1 {
		t.Errorf("%d answers accepted, %d memory entries, want exactly one", ok, len(g.answers(t)))
	}
}

func TestClarifications_AC5_mountNeedsAWholeService(t *testing.T) {
	for name, svc := range map[string]*api.Service{
		"nil":     nil,
		"no runs": {Store: api.NewMemStore(), Bus: bus.NewFakeBus("qa-api")},
	} {
		t.Run(name, func(t *testing.T) {
			r := chi.NewRouter()
			api.Mount(r, svc)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/clarifications", nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want 404: the routes are not mounted", rec.Code)
			}
		})
	}
}
