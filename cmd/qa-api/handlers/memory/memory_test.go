package memory

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	memlib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/scout"
)

func TestMemory_AC1_confirmActivatesAndRenders(t *testing.T) {
	h := newHarness(t)
	h.seedEntry(common.MemorySectionPurpose, "Go monorepo with two services.", common.MemoryStatusActive)
	h.storeReport("SC1", reportOf(
		memoryProposal(common.MemorySectionTestCommands, "`make test`"),
		memoryProposal(common.MemorySectionBuildRun, "`make build`"),
	))
	apply := h.do("POST", "/v1/scout/SC1/apply", authtest.TokenT1Approver, `{"proposalIds":["`+proposalID(memoryProposal(common.MemorySectionTestCommands, "`make test`"))+`"]}`)
	if apply.Code != http.StatusOK {
		t.Fatalf("apply = %d %s", apply.Code, apply.Body.String())
	}
	proposed := h.entries("?status=proposed")
	if len(proposed) != 1 || proposed[0].Section != common.MemorySectionTestCommands {
		t.Fatalf("proposed entries = %+v, want the one applied proposal", proposed)
	}
	id := proposed[0].ID
	if render := h.do("GET", "/v1/memory/render", authtest.TokenT1Viewer, ""); strings.Contains(render.Body.String(), "make test") {
		t.Fatalf("a proposed entry is rendered:\n%s", render.Body.String())
	}

	got := h.do("POST", "/v1/memory/entries/"+id+"/confirm", authtest.TokenT1Approver, `{"decision":"confirm"}`)
	if got.Code != http.StatusOK {
		t.Fatalf("confirm = %d %s", got.Code, got.Body.String())
	}
	var entry common.MemoryEntry
	got.json(t, &entry)
	if entry.Status != common.MemoryStatusActive || entry.Confidence != 1 {
		t.Errorf("entry after confirm = %s/%v, want active/1.0", entry.Status, entry.Confidence)
	}
	events := h.bus.EventsOfType(bus.TypeMemoryConfirmed)
	if len(events) != 1 || events[0].Data["entryId"] != id || events[0].Data["status"] != "active" || events[0].Data["actor"] != "u-appr" {
		t.Fatalf("memory.confirmed events = %+v, want one for %s", events, id)
	}

	render := h.do("GET", "/v1/memory/render", authtest.TokenT1Viewer, "")
	if render.Code != http.StatusOK || !strings.HasPrefix(render.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("render = %d %q", render.Code, render.Header().Get("Content-Type"))
	}
	md := render.Body.String()
	purpose, tests := strings.Index(md, "## purpose\n- Go monorepo"), strings.Index(md, "## test_commands\n- `make test`")
	if purpose < 0 || tests < 0 || purpose > tests {
		t.Fatalf("render must list the body under its section heading in the fixed order:\n%s", md)
	}
}

func TestMemory_AC2_viewerAndRestrictedSectionAre403(t *testing.T) {
	h := newHarness(t)
	post := func(token, section string) reply {
		return h.do("POST", "/v1/memory/entries", token, `{"section":"`+section+`","body":"never run perf tests on staging"}`)
	}
	if r := post(authtest.TokenT1Viewer, "build_run"); r.Code != http.StatusForbidden || r.errCode(t) != "forbidden" {
		t.Errorf("viewer = %d %s, want 403 forbidden", r.Code, r.Body.String())
	}
	if r := post(authtest.TokenT1QA, "do_not"); r.Code != http.StatusForbidden || r.errCode(t) != "section_restricted" {
		t.Errorf("qa into do_not = %d %s, want 403 section_restricted", r.Code, r.Body.String())
	}
	for _, section := range []string{"build_run", "test_commands", "known_flakes"} {
		r := post(authtest.TokenT1QA, section)
		var entry common.MemoryEntry
		r.json(t, &entry)
		if r.Code != http.StatusCreated || entry.Status != common.MemoryStatusActive || entry.Confidence != 1 || entry.Source == nil || entry.Source.Kind != common.MemorySourceKindHuman {
			t.Errorf("qa into %s = %d %s, want 201 active human 1.0", section, r.Code, r.Body.String())
		}
	}
	if r := post(authtest.TokenT1Approver, "do_not"); r.Code != http.StatusCreated {
		t.Errorf("approver into do_not = %d %s, want 201", r.Code, r.Body.String())
	}
	if n := len(h.entries("")); n != 4 {
		t.Errorf("%d entries stored, want 4: a refused request must store nothing", n)
	}
}

func TestMemory_AC2_qaEditableSectionsComeFromConfig(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.QAEditableSections = []common.MemorySection{common.MemorySectionGlossary} })
	if r := h.do("POST", "/v1/memory/entries", authtest.TokenT1QA, `{"section":"glossary","body":"leg = one SIP session"}`); r.Code != http.StatusCreated {
		t.Errorf("configured section = %d %s", r.Code, r.Body.String())
	}
	if r := h.do("POST", "/v1/memory/entries", authtest.TokenT1QA, `{"section":"build_run","body":"make build"}`); r.Code != http.StatusForbidden || r.errCode(t) != "section_restricted" {
		t.Errorf("default section outside the config = %d %s", r.Code, r.Body.String())
	}
}

func TestMemory_AC3_editRetireAndRejectFollowTheRules(t *testing.T) {
	h := newHarness(t)
	flake := h.seedEntry(common.MemorySectionKnownFlakes, "TestSIPReinviteRace is flaky", common.MemoryStatusActive)
	rule := h.seedEntry(common.MemorySectionDoNot, "Do not edit XServer", common.MemoryStatusActive)

	r := h.do("PUT", "/v1/memory/entries/"+flake.ID, authtest.TokenT1QA, `{"body":"TestSIPReinviteRace is flaky under gVisor"}`)
	var edited common.MemoryEntry
	r.json(t, &edited)
	if r.Code != http.StatusOK || edited.Version != 2 || edited.Body != "TestSIPReinviteRace is flaky under gVisor" || edited.Status != common.MemoryStatusActive {
		t.Fatalf("edit = %d %s, want 200 version 2", r.Code, r.Body.String())
	}
	if r := h.do("PUT", "/v1/memory/entries/"+flake.ID, authtest.TokenT1QA, `{"section":"do_not"}`); r.Code != http.StatusForbidden || r.errCode(t) != "section_restricted" {
		t.Errorf("qa moving an entry into do_not = %d %s", r.Code, r.Body.String())
	}
	if r := h.do("PUT", "/v1/memory/entries/"+rule.ID, authtest.TokenT1QA, `{"body":"x y z"}`); r.Code != http.StatusForbidden || r.errCode(t) != "section_restricted" {
		t.Errorf("qa editing a do_not entry = %d %s", r.Code, r.Body.String())
	}
	if r := h.do("PUT", "/v1/memory/entries/"+flake.ID, authtest.TokenT1Approver, `{"section":"glossary"}`); r.Code != http.StatusOK {
		t.Errorf("approver moving an entry = %d %s", r.Code, r.Body.String())
	}
	if r := h.do("PUT", "/v1/memory/entries/"+flake.ID, authtest.TokenT1Approver, `{}`); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("empty edit = %d, want 422", r.Code)
	}
	if r := h.do("PUT", "/v1/memory/entries/"+flake.ID, authtest.TokenT1Approver, `{"section":"nope"}`); r.Code != http.StatusUnprocessableEntity || r.errCode(t) != "invalid_section" {
		t.Errorf("unknown section = %d %s, want 422 invalid_section", r.Code, r.Body.String())
	}

	if r := h.do("DELETE", "/v1/memory/entries/"+rule.ID, authtest.TokenT1QA, ""); r.Code != http.StatusForbidden {
		t.Errorf("qa retiring a do_not entry = %d, want 403", r.Code)
	}
	for i := 0; i < 2; i++ {
		if r := h.do("DELETE", "/v1/memory/entries/"+rule.ID, authtest.TokenT1Approver, ""); r.Code != http.StatusNoContent {
			t.Errorf("retire #%d = %d, want 204 (repeatable)", i+1, r.Code)
		}
	}
	if got := h.entries("?status=retired"); len(got) != 1 || got[0].ID != rule.ID {
		t.Errorf("retired entries = %+v", got)
	}

	proposed := h.seedEntry(common.MemorySectionConventions, "tests live beside packages", common.MemoryStatusProposed)
	if r := h.do("POST", "/v1/memory/entries/"+proposed.ID+"/confirm", authtest.TokenT1QA, `{"decision":"reject"}`); r.Code != http.StatusForbidden {
		t.Errorf("qa deciding = %d, want 403", r.Code)
	}
	if r := h.do("POST", "/v1/memory/entries/"+proposed.ID+"/confirm", authtest.TokenT1Approver, `{"decision":"maybe"}`); r.Code != http.StatusUnprocessableEntity || r.errCode(t) != "invalid_decision" {
		t.Errorf("unknown decision = %d %s", r.Code, r.Body.String())
	}
	rej := h.do("POST", "/v1/memory/entries/"+proposed.ID+"/confirm", authtest.TokenT1Approver, `{"decision":"reject"}`)
	var rejected common.MemoryEntry
	rej.json(t, &rejected)
	if rej.Code != http.StatusOK || rejected.Status != common.MemoryStatusRetired {
		t.Fatalf("reject = %d %s, want retired", rej.Code, rej.Body.String())
	}
	if ev := h.bus.EventsOfType(bus.TypeMemoryConfirmed); len(ev) == 0 || ev[len(ev)-1].Data["status"] != "retired" {
		t.Errorf("reject published %+v, want memory.confirmed with status retired", ev)
	}
	if r := h.do("POST", "/v1/memory/entries/"+proposed.ID+"/confirm", authtest.TokenT1Approver, `{"decision":"reject"}`); r.Code != http.StatusConflict || r.errCode(t) != "not_proposed" {
		t.Errorf("rejecting twice = %d %s, want 409 not_proposed", r.Code, r.Body.String())
	}
	if r := h.do("POST", "/v1/memory/entries/"+proposed.ID+"/confirm", authtest.TokenT1Approver, `{"decision":"confirm"}`); r.Code != http.StatusConflict || r.errCode(t) != "retired" {
		t.Errorf("confirming a retired entry = %d %s, want 409 retired", r.Code, r.Body.String())
	}
}

func TestMemory_AC2_anotherProjectOrTenantSeesNothing(t *testing.T) {
	h := newHarness(t)
	en := h.seedEntry(common.MemorySectionGlossary, "leg = one SIP session", common.MemoryStatusActive)
	path := "/v1/memory/entries/" + en.ID

	if r := h.doIn("PUT", path, authtest.TokenT1Loom, authtest.ProjectLoom, `{"body":"hijacked"}`); r.Code != http.StatusNotFound || r.errCode(t) != "not_found" || strings.Contains(r.Body.String(), "SIP") {
		t.Errorf("entry of p-hos through p-loom = %d %s, want a plain 404", r.Code, r.Body.String())
	}
	if r := h.doIn("GET", "/v1/memory/entries", authtest.TokenT2QA, project, ""); r.Code != http.StatusNotFound {
		t.Errorf("other tenant = %d, want 404", r.Code)
	}
	if r := h.doIn("GET", "/v1/memory/entries", authtest.TokenT1Viewer, "", ""); r.Code != http.StatusBadRequest {
		t.Errorf("no project = %d, want 400", r.Code)
	}
	if cur, _ := h.store.Get(context.Background(), en.ID); cur.Body != en.Body || cur.Version != 1 {
		t.Errorf("a foreign project changed the entry: %+v", cur)
	}
}

func TestMemory_AC1_listFiltersAndPages(t *testing.T) {
	h := newHarness(t)
	for i, body := range []string{"one", "two", "three"} {
		status := common.MemoryStatusActive
		if i == 2 {
			status = common.MemoryStatusProposed
		}
		h.seedEntry(common.MemorySectionGlossary, body, status)
	}
	h.seedEntry(common.MemorySectionBuildRun, "make build", common.MemoryStatusActive)

	if got := h.entries("?section=glossary"); len(got) != 3 {
		t.Errorf("section filter returned %d, want 3", len(got))
	}
	if got := h.entries("?section=glossary&status=proposed"); len(got) != 1 || got[0].Body != "three" {
		t.Errorf("section+status filter = %+v", got)
	}
	var first struct {
		Items      []common.MemoryEntry `json:"items"`
		NextCursor *string              `json:"nextCursor"`
	}
	h.do("GET", "/v1/memory/entries?limit=3", authtest.TokenT1Viewer, "").json(t, &first)
	if len(first.Items) != 3 || first.NextCursor == nil {
		t.Fatalf("first page = %d items, cursor %v", len(first.Items), first.NextCursor)
	}
	var second struct {
		Items      []common.MemoryEntry `json:"items"`
		NextCursor *string              `json:"nextCursor"`
	}
	h.do("GET", "/v1/memory/entries?limit=3&cursor="+*first.NextCursor, authtest.TokenT1Viewer, "").json(t, &second)
	if len(second.Items) != 1 || second.NextCursor != nil || second.Items[0].Body != "make build" {
		t.Errorf("second page = %+v cursor %v", second.Items, second.NextCursor)
	}
	for _, q := range []string{"?section=nope", "?status=nope", "?limit=0"} {
		if r := h.do("GET", "/v1/memory/entries"+q, authtest.TokenT1Viewer, ""); r.Code != http.StatusBadRequest {
			t.Errorf("GET entries%s = %d, want 400", q, r.Code)
		}
	}
}

func TestMemory_AC5_importProposesPerBulletAndWarns(t *testing.T) {
	h := newHarness(t)
	example := repoFile(t, "examples/.forge/qa/MEMORY.md")
	bullets, _ := memlib.ParseMarkdown(example)
	if len(bullets) == 0 {
		t.Fatal("the example MEMORY.md has no recognised bullets")
	}
	md := example + "\n## roadmap\n- ship the console\n- ship the scout\n"

	r := h.do("POST", "/v1/memory/import", authtest.TokenT1Approver, md)
	if r.Code != http.StatusAccepted {
		t.Fatalf("import = %d %s", r.Code, r.Body.String())
	}
	var out struct {
		Proposals []common.MemoryEntry `json:"proposals"`
		Unchanged int                  `json:"unchanged"`
		Warnings  []string             `json:"warnings"`
	}
	r.json(t, &out)
	if len(out.Proposals)+out.Unchanged != len(bullets) {
		t.Errorf("%d proposals + %d unchanged, want one per bullet (%d)", len(out.Proposals), out.Unchanged, len(bullets))
	}
	perSection := map[common.MemorySection]int{}
	for _, b := range bullets {
		perSection[b.Section]++
	}
	got := map[common.MemorySection]int{}
	for _, p := range out.Proposals {
		got[p.Section]++
		if p.Status != common.MemoryStatusProposed || p.Source == nil || p.Source.Kind != common.MemorySourceKindImport {
			t.Errorf("proposal %+v must be proposed with source import", p)
		}
	}
	for section, n := range perSection {
		if got[section] != n {
			t.Errorf("section %s: %d proposals, want %d", section, got[section], n)
		}
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "roadmap") {
		t.Errorf("warnings = %v, want one naming the unknown heading roadmap", out.Warnings)
	}
	if n := len(h.entries("?status=proposed")); n != len(out.Proposals) {
		t.Errorf("%d proposed entries stored, want %d", n, len(out.Proposals))
	}

	again := h.do("POST", "/v1/memory/import", authtest.TokenT1Approver, md)
	var second struct {
		Proposals []common.MemoryEntry `json:"proposals"`
		Warnings  []string             `json:"warnings"`
	}
	again.json(t, &second)
	if len(second.Proposals) != 0 {
		t.Errorf("importing the same file again proposed %d entries", len(second.Proposals))
	}
	if r := h.do("POST", "/v1/memory/import", authtest.TokenT1QA, md); r.Code != http.StatusForbidden {
		t.Errorf("qa import = %d, want 403", r.Code)
	}
	if r := h.do("POST", "/v1/memory/import", authtest.TokenT1Approver, "  \n"); r.Code != http.StatusBadRequest {
		t.Errorf("empty import = %d, want 400", r.Code)
	}
	if r := h.do("POST", "/v1/memory/import", authtest.TokenT1Approver, "# nothing here\n"); r.Code != http.StatusAccepted || !strings.Contains(r.Body.String(), `"proposals":[]`) || !strings.Contains(r.Body.String(), `"warnings":[]`) {
		t.Errorf("a file with no facts = %d %s, want empty arrays", r.Code, r.Body.String())
	}
}

func TestMemory_AC1_syncFollowsTheProjectMode(t *testing.T) {
	h := newHarness(t)
	sync := func(token, direction string) reply {
		return h.do("POST", "/v1/memory/sync", token, `{"direction":"`+direction+`"}`)
	}
	if r := sync(authtest.TokenT1Approver, "pull"); r.Code != http.StatusConflict || r.errCode(t) != "sync_off" {
		t.Errorf("store_only pull = %d %s, want 409 sync_off", r.Code, r.Body.String())
	}
	if r := sync(authtest.TokenT1Approver, "sideways"); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown direction = %d, want 422", r.Code)
	}
	if r := sync(authtest.TokenT1QA, "pull"); r.Code != http.StatusForbidden {
		t.Errorf("qa sync = %d, want 403", r.Code)
	}

	h.setSync(common.SyncModeRepoFile)
	h.scm.SetFile("main", memlib.RepoMemoryPath, []byte("## build_run\n- Build with `make build`. [human]\n"))
	r := sync(authtest.TokenT1Approver, "pull")
	var pulled SyncResult
	r.json(t, &pulled)
	if r.Code != http.StatusAccepted || pulled.Status != "synced" || pulled.Proposals != 1 {
		t.Fatalf("repo_file pull = %d %s", r.Code, r.Body.String())
	}

	h.setSync(common.SyncModeBoth)
	if _, err := h.engine.Add(context.Background(), project, common.MemorySectionGlossary, "leg = one SIP session", "alice"); err != nil {
		t.Fatal(err)
	}
	r = sync(authtest.TokenT1Approver, "push")
	var pushed SyncResult
	r.json(t, &pushed)
	if r.Code != http.StatusAccepted || pushed.PullRequest == nil {
		t.Fatalf("both push = %d %s, want a pull request", r.Code, r.Body.String())
	}
	md, _ := h.engine.Render(context.Background(), project)
	h.scm.SetFile("main", memlib.RepoMemoryPath, []byte(md))
	r = sync(authtest.TokenT1Approver, "push")
	var current SyncResult
	r.json(t, &current)
	if r.Code != http.StatusAccepted || current.Status != "up_to_date" || current.PullRequest != nil {
		t.Errorf("push of a current file = %d %s, want up_to_date", r.Code, r.Body.String())
	}
}

func TestScout_AC3_requestPublishesAndReportListsProposals(t *testing.T) {
	h := newHarness(t)
	r := h.do("POST", "/v1/scout", authtest.TokenT1QA, `{"repos":["api","web"],"full":true}`)
	var accepted struct {
		ScoutRunID string `json:"scoutRunId"`
	}
	r.json(t, &accepted)
	if r.Code != http.StatusAccepted || accepted.ScoutRunID == "" {
		t.Fatalf("POST /v1/scout = %d %s, want 202 with scoutRunId", r.Code, r.Body.String())
	}
	id := accepted.ScoutRunID

	run, err := h.scouts.Get(context.Background(), project, id)
	if err != nil || run.Status != ScoutPending || run.RequestedBy != "u-qa" || !run.Full || len(run.Repos) != 2 {
		t.Fatalf("stored run = %+v (%v), want a pending run of u-qa", run, err)
	}
	events := h.bus.EventsOfType("com.forgeqa.scout.requested")
	if len(events) != 1 || events[0].Data["scoutRunId"] != id || events[0].Data["projectId"] != project || events[0].Data["actor"] != "u-qa" || events[0].Data["full"] != true {
		t.Fatalf("scout.requested events = %+v", events)
	}

	var pending scoutDetail
	h.do("GET", "/v1/scout/"+id, authtest.TokenT1Viewer, "").json(t, &pending)
	if pending.Status != ScoutPending || len(pending.Proposals) != 0 || string(pending.Report) != "null" {
		t.Errorf("pending run = %+v", pending)
	}
	if r := h.do("POST", "/v1/scout/"+id+"/apply", authtest.TokenT1Approver, `{"proposalIds":["x"]}`); r.Code != http.StatusConflict || r.errCode(t) != "scout_pending" {
		t.Errorf("apply on a pending run = %d %s, want 409 scout_pending", r.Code, r.Body.String())
	}

	rep := reportOf(
		memoryProposal(common.MemorySectionBuildRun, "`make start`"),
		memoryProposal(common.MemorySectionTestCommands, "`make test`"),
		memoryProposal(common.MemorySectionServices, "api: Go (chi)"),
		common.ScoutProposal{Kind: "environment", Body: "local-compose: capabilities docker, postgres", Confidence: 0.7},
		common.ScoutProposal{Kind: "area", Body: "billing", Confidence: 0.5},
	)
	rep.Diff = []scout.DiffEntry{
		{Kind: "memory", Section: "build_run", Key: "`make start`", State: scout.DiffConflict, Proposed: "`make start`", Current: "`make run`"},
		{Kind: "memory", Section: "test_commands", Key: "`make test`", State: scout.DiffNew, Proposed: "`make test`"},
	}
	h.storeReport(id, rep)

	var done scoutDetail
	got := h.do("GET", "/v1/scout/"+id, authtest.TokenT1Viewer, "")
	got.json(t, &done)
	if got.Code != http.StatusOK || done.Status != ScoutFinished || len(done.Proposals) != 5 {
		t.Fatalf("finished run = %d with %d proposals: %s", got.Code, len(done.Proposals), got.Body.String())
	}
	byBody := map[string]proposalView{}
	for _, p := range done.Proposals {
		if p.ID == "" || p.DiffVsCurrent.State == "" || p.Applied {
			t.Errorf("proposal %+v needs an id, a diffVsCurrent and applied=false", p)
		}
		byBody[p.Body] = p
	}
	if c := byBody["`make start`"].DiffVsCurrent; c.State != scout.DiffConflict || c.Current != "`make run`" {
		t.Errorf("conflict diff = %+v, want conflict against make run", c)
	}
	if byBody["`make test`"].DiffVsCurrent.State != scout.DiffNew || byBody["billing"].DiffVsCurrent.State != scout.DiffNew {
		t.Errorf("new diffs = %+v / %+v", byBody["`make test`"].DiffVsCurrent, byBody["billing"].DiffVsCurrent)
	}
	if byBody["api: Go (chi)"].Section != "services" || byBody["billing"].Kind != "area" {
		t.Errorf("kind and section are not carried: %+v %+v", byBody["api: Go (chi)"], byBody["billing"])
	}

	var list struct {
		Items []scoutSummary `json:"items"`
	}
	h.do("GET", "/v1/scout", authtest.TokenT1Viewer, "").json(t, &list)
	if len(list.Items) != 1 || list.Items[0].ID != id || list.Items[0].ProposalCount != 5 || list.Items[0].Status != ScoutFinished {
		t.Errorf("history = %+v", list.Items)
	}
	if r := h.doIn("GET", "/v1/scout/"+id, authtest.TokenT1Loom, authtest.ProjectLoom, ""); r.Code != http.StatusNotFound {
		t.Errorf("a run read through another project = %d, want 404", r.Code)
	}
	if r := h.do("POST", "/v1/scout", authtest.TokenT1Viewer, ""); r.Code != http.StatusForbidden {
		t.Errorf("viewer requesting a scout = %d, want 403", r.Code)
	}
}

func TestScout_AC3_requestValidatesAndSurvivesABusFailure(t *testing.T) {
	h := newHarness(t)
	if r := h.do("POST", "/v1/scout", authtest.TokenT1QA, ""); r.Code != http.StatusAccepted {
		t.Errorf("an empty body = %d %s, want 202 with defaults", r.Code, r.Body.String())
	}
	if r := h.do("POST", "/v1/scout", authtest.TokenT1QA, `{"repos":[""]}`); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("empty repo name = %d, want 422", r.Code)
	}
	if r := h.do("POST", "/v1/scout", authtest.TokenT1QA, `{"surprise":1}`); r.Code != http.StatusBadRequest {
		t.Errorf("unknown field = %d, want 400", r.Code)
	}

	down := newHarness(t, func(c *Config) { c.Bus = failingBus{} })
	r := down.do("POST", "/v1/scout", authtest.TokenT1QA, `{}`)
	if r.Code != http.StatusBadGateway || r.errCode(t) != "bus_unavailable" {
		t.Fatalf("publish failure = %d %s, want 502 bus_unavailable", r.Code, r.Body.String())
	}
	runs, _ := down.scouts.List(context.Background(), project)
	if len(runs) != 1 || runs[0].Status != ScoutFailed {
		t.Errorf("runs after a publish failure = %+v, want one failed run", runs)
	}

	none := newHarness(t, func(c *Config) { c.Bus = nil })
	if r := none.do("POST", "/v1/scout", authtest.TokenT1QA, `{}`); r.Code != http.StatusServiceUnavailable {
		t.Errorf("no bus = %d, want 503", r.Code)
	}
}

func TestScout_AC4_applyIsIdempotent(t *testing.T) {
	h := newHarness(t)
	memA := memoryProposal(common.MemorySectionBuildRun, "`make run`")
	memB := memoryProposal(common.MemorySectionTestCommands, "`make test`")
	env := common.ScoutProposal{Kind: "environment", Body: "local-compose: capabilities docker", Confidence: 0.7}
	h.storeReport("SC4", reportOf(memA, memB, env, common.ScoutProposal{Kind: "area", Body: "billing"}))
	ids := `["` + proposalID(memA) + `","` + proposalID(memB) + `","` + proposalID(env) + `"]`

	r := h.do("POST", "/v1/scout/SC4/apply", authtest.TokenT1Approver, `{"proposalIds":`+ids+`}`)
	var first applyResponse
	r.json(t, &first)
	if r.Code != http.StatusOK || len(first.Applied) != 3 || len(first.Skipped) != 0 {
		t.Fatalf("first apply = %d %s", r.Code, r.Body.String())
	}
	proposed := h.entries("?status=proposed")
	if len(proposed) != 2 {
		t.Fatalf("%d proposed entries, want 2", len(proposed))
	}
	for _, p := range proposed {
		if p.Source == nil || p.Source.Kind != common.MemorySourceKindScout || p.Source.RunID != "SC4" {
			t.Errorf("entry %+v must carry source scout run SC4", p)
		}
	}
	if rows := h.applier.Rows(project, "environment"); len(rows) != 1 || rows[0].Body != env.Body {
		t.Errorf("environment rows = %+v, want one", rows)
	}
	if rows := h.applier.Rows(project, ""); len(rows) != 1 {
		t.Errorf("%d non-memory rows created, want only the environment", len(rows))
	}

	r = h.do("POST", "/v1/scout/SC4/apply", authtest.TokenT1Approver, `{"proposalIds":`+ids+`}`)
	var second applyResponse
	r.json(t, &second)
	if r.Code != http.StatusOK || len(second.Applied) != 0 || len(second.Skipped) != 3 || !strings.Contains(r.Body.String(), `"applied":[]`) {
		t.Fatalf("second apply = %d %s, want 200 with applied []", r.Code, r.Body.String())
	}
	if n := len(h.entries("")); n != 2 {
		t.Errorf("%d entries after the repeat, want 2", n)
	}
	if rows := h.applier.Rows(project, ""); len(rows) != 1 {
		t.Errorf("%d rows after the repeat, want 1", len(rows))
	}

	var detail scoutDetail
	h.do("GET", "/v1/scout/SC4", authtest.TokenT1Viewer, "").json(t, &detail)
	applied := 0
	for _, p := range detail.Proposals {
		if p.Applied {
			applied++
		}
	}
	if applied != 3 {
		t.Errorf("%d proposals marked applied, want 3", applied)
	}
}

func TestScout_AC4_applyRefusesWhatItCannotApply(t *testing.T) {
	h := newHarness(t)
	mem := memoryProposal(common.MemorySectionBuildRun, "`make run`")
	h.storeReport("SC4B", reportOf(mem, common.ScoutProposal{Kind: "area", Body: "billing"}))
	apply := func(token, body string) reply { return h.do("POST", "/v1/scout/SC4B/apply", token, body) }

	if r := apply(authtest.TokenT1QA, `{"proposalIds":["x"]}`); r.Code != http.StatusForbidden {
		t.Errorf("qa apply = %d, want 403", r.Code)
	}
	if r := apply(authtest.TokenT1Approver, `{"proposalIds":[]}`); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("no ids = %d, want 422", r.Code)
	}
	if r := apply(authtest.TokenT1Approver, `{"proposalIds":["`+proposalID(mem)+`","nope"]}`); r.Code != http.StatusUnprocessableEntity || r.errCode(t) != "unknown_proposal" {
		t.Errorf("unknown id = %d %s, want 422 unknown_proposal", r.Code, r.Body.String())
	}
	if n := len(h.entries("")); n != 0 {
		t.Errorf("a refused apply stored %d entries, want none (all ids are checked first)", n)
	}
	if r := h.do("POST", "/v1/scout/nope/apply", authtest.TokenT1Approver, `{"proposalIds":["x"]}`); r.Code != http.StatusNotFound {
		t.Errorf("unknown run = %d, want 404", r.Code)
	}

	bare := newHarness(t, func(c *Config) { c.Applier = nil })
	bare.storeReport("SC4C", reportOf(common.ScoutProposal{Kind: "area", Body: "billing"}))
	id := proposalID(common.ScoutProposal{Kind: "area", Body: "billing"})
	if r := bare.do("POST", "/v1/scout/SC4C/apply", authtest.TokenT1Approver, `{"proposalIds":["`+id+`"]}`); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("area proposal without an applier = %d, want 422", r.Code)
	}
}

func TestMemory_AC6_routesStayUnmountedWithoutTheirEngines(t *testing.T) {
	memoryOnly := newHarness(t, func(c *Config) { c.ScoutStore = nil })
	if r := memoryOnly.do("GET", "/v1/scout", authtest.TokenT1Viewer, ""); r.Code != http.StatusNotFound {
		t.Errorf("scout without a store = %d, want 404", r.Code)
	}
	scoutOnly := newHarness(t, func(c *Config) { c.Entries = nil })
	if r := scoutOnly.do("GET", "/v1/memory/entries", authtest.TokenT1Viewer, ""); r.Code != http.StatusNotFound {
		t.Errorf("memory without an engine = %d, want 404", r.Code)
	}
	if r := scoutOnly.do("GET", "/v1/scout", authtest.TokenT1Viewer, ""); r.Code != http.StatusOK {
		t.Errorf("scout alone = %d, want 200", r.Code)
	}
}

func TestMemory_AC6_mapErrAnswersFromTheError(t *testing.T) {
	if mapErr(nil) != nil {
		t.Error("nil must stay nil")
	}
	other := errors.New("db down")
	if mapErr(other) != other {
		t.Error("an unknown error must pass through so httpx logs it and answers 500")
	}
}

type failingBus struct{}

func (failingBus) Publish(context.Context, bus.Event) error { return errors.New("sidecar down") }

func TestMemory_AC6_everyRouteHasARuleAndEveryRuleARoute(t *testing.T) {
	h := newHarness(t)
	mounted := map[string]bool{}
	err := chi.Walk(h.handler.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		mounted[method+" "+route] = true
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s is mounted but has no rule in pkg/lib/auth/routes.go", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range auth.Routes {
		if (strings.HasPrefix(rule.Pattern, "/v1/memory") || strings.HasPrefix(rule.Pattern, "/v1/scout")) && !mounted[rule.Method+" "+rule.Pattern] {
			t.Errorf("rule %s %s has no mounted route", rule.Method, rule.Pattern)
		}
		if (strings.HasPrefix(rule.Pattern, "/v1/memory") || strings.HasPrefix(rule.Pattern, "/v1/scout")) && !rule.Project {
			t.Errorf("rule %s %s must require a project", rule.Method, rule.Pattern)
		}
	}
	if len(mounted) != 12 {
		t.Errorf("%d routes mounted, want the 12 of the API", len(mounted))
	}
}
