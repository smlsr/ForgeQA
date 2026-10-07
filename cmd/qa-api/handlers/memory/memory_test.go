package memory_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	memoryapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	libmemory "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
)

type page struct {
	Items      []common.MemoryEntry `json:"items"`
	NextCursor *string              `json:"nextCursor"`
}

func TestMemory_AC1_ConfirmActivatesAndRendersInOrder(t *testing.T) {
	e := newEnv(t)
	doNot := e.seed(projHOS, common.MemorySectionDoNot, "Do not run perf tools against staging.")
	build := e.seed(projHOS, common.MemorySectionBuildRun, "Build with make build.")
	other := e.seed(projLoom, common.MemorySectionBuildRun, "Loom builds with npm run build.")

	for _, entry := range []common.MemoryEntry{doNot, build} {
		if entry.Status != common.MemoryStatusProposed || entry.Confidence >= 1 {
			t.Fatalf("seed %s = %s/%v, want proposed below 1.0", entry.ID, entry.Status, entry.Confidence)
		}
	}
	if rec := e.do(authtest.TokenT1Approver, projHOS, "GET", "/v1/memory/render", ""); strings.Contains(rec.Body.String(), build.Body) {
		t.Fatalf("a proposed entry is rendered: %s", rec.Body.String())
	}

	for _, id := range []string{doNot.ID, build.ID} {
		rec := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/memory/entries/"+id+"/confirm", `{"decision":"confirm"}`)
		var got common.MemoryEntry
		rec.json(t, &got)
		if rec.Code != http.StatusOK || got.Status != common.MemoryStatusActive || got.Confidence != 1 {
			t.Fatalf("confirm %s: %d %+v", id, rec.Code, got)
		}
	}
	events := e.bus.EventsOfType(bus.TypeMemoryConfirmed)
	if len(events) != 2 {
		t.Fatalf("%d memory.confirmed events, want 2", len(events))
	}
	if events[0].Data["entryId"] != doNot.ID || events[0].Data["status"] != "active" || events[0].Data["actor"] != "u-appr" {
		t.Errorf("event data = %v", events[0].Data)
	}

	rec := e.do(authtest.TokenT1Viewer, projHOS, "GET", "/v1/memory/render", "")
	md := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("render: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	iBuild, iDoNot := strings.Index(md, "## build_run"), strings.Index(md, "## do_not")
	if iBuild < 0 || iDoNot < 0 || iBuild > iDoNot {
		t.Fatalf("sections out of the fixed order:\n%s", md)
	}
	if !strings.Contains(md[iBuild:iDoNot], build.Body) || !strings.Contains(md[iDoNot:], doNot.Body) {
		t.Fatalf("a body is not under its heading:\n%s", md)
	}
	if strings.Contains(md, other.Body) {
		t.Fatalf("render leaks another project's entry:\n%s", md)
	}

	again := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/memory/entries/"+build.ID+"/confirm", `{"decision":"confirm"}`)
	if again.Code != http.StatusOK || len(e.bus.EventsOfType(bus.TypeMemoryConfirmed)) != 2 {
		t.Errorf("re-confirm: %d, %d events", again.Code, len(e.bus.EventsOfType(bus.TypeMemoryConfirmed)))
	}
}

func TestMemory_AC1_RejectRetiresAndGuardsRolesProjectsAndStates(t *testing.T) {
	e := newEnv(t)
	p := e.seed(projHOS, common.MemorySectionConventions, "Tests live beside packages.")
	path := "/v1/memory/entries/" + p.ID + "/confirm"

	if rec := e.do(authtest.TokenT1QA, projHOS, "POST", path, `{"decision":"confirm"}`); rec.Code != http.StatusForbidden {
		t.Errorf("qa confirm = %d, want 403", rec.Code)
	}
	if rec := e.do(authtest.TokenT1Admin, projLoom, "POST", path, `{"decision":"confirm"}`); rec.Code != http.StatusNotFound {
		t.Errorf("confirm through another project = %d, want 404", rec.Code)
	}
	if rec := e.do(authtest.TokenT1Approver, projHOS, "POST", path, `{"decision":"maybe"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad decision = %d, want 422", rec.Code)
	}
	if rec := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/memory/entries/nope/confirm", `{"decision":"confirm"}`); rec.Code != http.StatusNotFound {
		t.Errorf("unknown id = %d, want 404", rec.Code)
	}

	rec := e.do(authtest.TokenT1Approver, projHOS, "POST", path, `{"decision":"reject"}`)
	var got common.MemoryEntry
	rec.json(t, &got)
	if rec.Code != http.StatusOK || got.Status != common.MemoryStatusRetired {
		t.Fatalf("reject: %d %+v", rec.Code, got)
	}
	if ev := e.bus.EventsOfType(bus.TypeMemoryConfirmed); len(ev) != 1 || ev[0].Data["status"] != "retired" {
		t.Errorf("reject events = %v", ev)
	}
	for _, decision := range []string{"confirm", "reject"} {
		if rec := e.do(authtest.TokenT1Approver, projHOS, "POST", path, `{"decision":"`+decision+`"}`); rec.Code != http.StatusConflict {
			t.Errorf("%s on a retired entry = %d, want 409", decision, rec.Code)
		}
	}
}

func TestMemory_AC2_ViewerIs403AndQASectionRestricted(t *testing.T) {
	e := newEnv(t)
	body := `{"section":"build_run","body":"Run with make run."}`
	rec := e.do(authtest.TokenT1Viewer, projHOS, "POST", "/v1/memory/entries", body)
	if rec.Code != http.StatusForbidden || rec.code(t) != "forbidden" {
		t.Fatalf("viewer: %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/entries", `{"section":"do_not","body":"Never touch prod."}`)
	if rec.Code != http.StatusForbidden || rec.code(t) != "section_restricted" {
		t.Fatalf("qa into do_not: %d %s", rec.Code, rec.Body.String())
	}
	if all, _ := e.entries.List(context.Background(), projHOS); len(all) != 0 {
		t.Fatalf("a refused request stored %d entries", len(all))
	}

	for _, section := range []string{"build_run", "test_commands", "known_flakes"} {
		rec = e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/entries", `{"section":"`+section+`","body":"A fact for `+section+`."}`)
		var got common.MemoryEntry
		rec.json(t, &got)
		if rec.Code != http.StatusCreated || got.Status != common.MemoryStatusActive || got.Confidence != 1 ||
			got.Section != common.MemorySection(section) || got.Source == nil || got.Source.Kind != common.MemorySourceKindHuman || got.Source.Actor != "u-qa" {
			t.Errorf("qa into %s: %d %+v", section, rec.Code, got)
		}
	}

	rec = e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/memory/entries", `{"section":"do_not","body":"Never touch prod."}`)
	if rec.Code != http.StatusCreated {
		t.Errorf("approver into do_not: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMemory_AC2_EditableSectionsComeFromTheProjectSetting(t *testing.T) {
	e := newEnv(t, func(c *memoryapi.Config) {
		c.QAEditableSections = func(_ context.Context, project string) []common.MemorySection {
			if project == projHOS {
				return []common.MemorySection{common.MemorySectionGlossary}
			}
			return nil
		}
	})
	if rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/entries", `{"section":"glossary","body":"leg = one SIP session"}`); rec.Code != http.StatusCreated {
		t.Errorf("qa into configured section: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/entries", `{"section":"build_run","body":"make build"}`); rec.Code != http.StatusForbidden {
		t.Errorf("qa into a section the setting dropped: %d", rec.Code)
	}
}

func TestMemory_AC2_CreateValidatesTheBody(t *testing.T) {
	e := newEnv(t)
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"unknown section": {`{"section":"nope","body":"x"}`, http.StatusUnprocessableEntity},
		"no body":         {`{"section":"build_run"}`, http.StatusUnprocessableEntity},
		"blank body":      {`{"section":"build_run","body":"   "}`, http.StatusUnprocessableEntity},
		"no section":      {`{"body":"x"}`, http.StatusUnprocessableEntity},
		"unknown field":   {`{"section":"build_run","body":"x","status":"active"}`, http.StatusBadRequest},
		"not json":        {`nope`, http.StatusBadRequest},
	} {
		if rec := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/memory/entries", tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d (%s)", name, rec.Code, tc.want, rec.Body.String())
		}
	}
	if rec := e.do(authtest.TokenT1Approver, "", "POST", "/v1/memory/entries", `{"section":"build_run","body":"x"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("no project: %d, want 400", rec.Code)
	}
	if rec := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/memory/entries", `{"projectId":"p-loom","section":"build_run","body":"x"}`); rec.Code != http.StatusCreated {
		t.Fatalf("body project key: %d", rec.Code)
	}
	if all, _ := e.entries.List(context.Background(), projLoom); len(all) != 0 {
		t.Errorf("a project id in the body wrote into another project")
	}
}

func TestMemory_ListFiltersAndPages(t *testing.T) {
	e := newEnv(t)
	for i, body := range []string{"alpha fact one", "beta fact two", "gamma fact three", "delta fact four", "epsilon fact five"} {
		section := common.MemorySectionConventions
		if i%2 == 1 {
			section = common.MemorySectionGlossary
		}
		en := e.seed(projHOS, section, body)
		if i < 3 {
			if _, err := e.engine.Confirm(context.Background(), en.ID, "u-appr"); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.seed(projLoom, common.MemorySectionConventions, "other project fact")

	get := func(q string) page {
		t.Helper()
		rec := e.do(authtest.TokenT1Viewer, projHOS, "GET", "/v1/memory/entries"+q, "")
		var p page
		rec.json(t, &p)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", q, rec.Code, rec.Body.String())
		}
		return p
	}
	if p := get(""); len(p.Items) != 5 || p.NextCursor != nil {
		t.Errorf("all = %d items, cursor %v", len(p.Items), p.NextCursor)
	}
	if p := get("?status=proposed"); len(p.Items) != 2 {
		t.Errorf("proposed = %d, want 2", len(p.Items))
	}
	if p := get("?section=glossary"); len(p.Items) != 2 {
		t.Errorf("glossary = %d, want 2", len(p.Items))
	}
	if p := get("?section=glossary&status=active"); len(p.Items) != 1 {
		t.Errorf("glossary active = %d, want 1", len(p.Items))
	}
	var seen []string
	cursor := ""
	for i := 0; i < 5; i++ {
		q := "?limit=2"
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		p := get(q)
		for _, it := range p.Items {
			seen = append(seen, it.ID)
		}
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	if len(seen) != 5 {
		t.Errorf("paging saw %v, want 5 distinct entries", seen)
	}
	for _, q := range []string{"?section=bogus", "?status=bogus", "?limit=0"} {
		if rec := e.do(authtest.TokenT1Viewer, projHOS, "GET", "/v1/memory/entries"+q, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", q, rec.Code)
		}
	}
}

func TestMemory_UpdateBumpsVersionAndGuardsSections(t *testing.T) {
	e := newEnv(t)
	created := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/entries", `{"section":"build_run","body":"make build"}`)
	var en common.MemoryEntry
	created.json(t, &en)
	path := "/v1/memory/entries/" + en.ID

	rec := e.do(authtest.TokenT1QA, projHOS, "PUT", path, `{"body":"make build && make run"}`)
	var got common.MemoryEntry
	rec.json(t, &got)
	if rec.Code != http.StatusOK || got.Version != en.Version+1 || got.Body != "make build && make run" || got.Status != common.MemoryStatusActive || got.Confidence != 1 {
		t.Fatalf("edit body: %d %+v (was version %d)", rec.Code, got, en.Version)
	}
	if rec := e.do(authtest.TokenT1QA, projHOS, "PUT", path, `{"section":"do_not"}`); rec.Code != http.StatusForbidden || rec.code(t) != "section_restricted" {
		t.Errorf("qa moves an entry into do_not: %d", rec.Code)
	}
	rec = e.do(authtest.TokenT1Approver, projHOS, "PUT", path, `{"section":"do_not"}`)
	rec.json(t, &got)
	if rec.Code != http.StatusOK || got.Section != common.MemorySectionDoNot || got.Version != en.Version+2 {
		t.Errorf("approver moves it: %d %+v", rec.Code, got)
	}
	if rec := e.do(authtest.TokenT1QA, projHOS, "PUT", path, `{"body":"x"}`); rec.Code != http.StatusForbidden {
		t.Errorf("qa edits an entry that sits in do_not: %d, want 403", rec.Code)
	}
	for name, tc := range map[string]struct {
		token, project, path, body string
		want                       int
	}{
		"empty":           {authtest.TokenT1Approver, projHOS, path, `{}`, http.StatusUnprocessableEntity},
		"blank body":      {authtest.TokenT1Approver, projHOS, path, `{"body":" "}`, http.StatusUnprocessableEntity},
		"unknown section": {authtest.TokenT1Approver, projHOS, path, `{"section":"zz"}`, http.StatusUnprocessableEntity},
		"unknown id":      {authtest.TokenT1Approver, projHOS, "/v1/memory/entries/nope", `{"body":"x"}`, http.StatusNotFound},
		"other project":   {authtest.TokenT1Admin, projLoom, path, `{"body":"x"}`, http.StatusNotFound},
		"viewer":          {authtest.TokenT1Viewer, projHOS, path, `{"body":"x"}`, http.StatusForbidden},
	} {
		if rec := e.do(tc.token, tc.project, "PUT", tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d", name, rec.Code, tc.want)
		}
	}
	e.do(authtest.TokenT1Approver, projHOS, "DELETE", path, "")
	if rec := e.do(authtest.TokenT1Approver, projHOS, "PUT", path, `{"body":"x"}`); rec.Code != http.StatusConflict {
		t.Errorf("edit of a retired entry: %d, want 409", rec.Code)
	}
}

func TestMemory_DeleteRetiresSoftlyAndIsIdempotent(t *testing.T) {
	e := newEnv(t)
	var en common.MemoryEntry
	e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/memory/entries", `{"section":"conventions","body":"Tests beside packages."}`).json(t, &en)
	path := "/v1/memory/entries/" + en.ID

	for i := 0; i < 2; i++ {
		if rec := e.do(authtest.TokenT1Approver, projHOS, "DELETE", path, ""); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("delete #%d: %d %q", i+1, rec.Code, rec.Body.String())
		}
	}
	row, err := e.entries.Get(context.Background(), en.ID)
	if err != nil || row.Status != common.MemoryStatusRetired {
		t.Fatalf("row after delete = %+v, %v; want a retired row, not a missing one", row, err)
	}
	if md := e.do(authtest.TokenT1Viewer, projHOS, "GET", "/v1/memory/render", "").Body.String(); strings.Contains(md, en.Body) {
		t.Errorf("a retired entry is rendered:\n%s", md)
	}
	if rec := e.do(authtest.TokenT1Admin, projLoom, "DELETE", path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete through another project: %d, want 404", rec.Code)
	}
	if rec := e.do(authtest.TokenT1Viewer, projHOS, "DELETE", path, ""); rec.Code != http.StatusForbidden {
		t.Errorf("viewer delete: %d, want 403", rec.Code)
	}
	e2 := newEnv(t)
	var doNot common.MemoryEntry
	e2.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/memory/entries", `{"section":"do_not","body":"No prod."}`).json(t, &doNot)
	if rec := e2.do(authtest.TokenT1QA, projHOS, "DELETE", "/v1/memory/entries/"+doNot.ID, ""); rec.Code != http.StatusForbidden || rec.code(t) != "section_restricted" {
		t.Errorf("qa retires a do_not entry: %d", rec.Code)
	}
}

func TestMemory_AC5_ImportProposesPerBulletAndWarnsOnUnknownHeadings(t *testing.T) {
	e := newEnv(t)
	example := repoFile(t, "examples/.forge/qa/MEMORY.md")
	bullets := 0
	for _, l := range strings.Split(example, "\n") {
		if strings.HasPrefix(l, "- ") {
			bullets++
		}
	}
	if bullets == 0 {
		t.Fatal("the example file has no bullets")
	}

	rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/import", example, "Content-Type", "text/markdown")
	var out struct {
		Proposals []common.MemoryEntry `json:"proposals"`
		Unchanged int                  `json:"unchanged"`
		Warnings  []string             `json:"warnings"`
	}
	rec.json(t, &out)
	if rec.Code != http.StatusAccepted || len(out.Proposals) != bullets {
		t.Fatalf("import: %d, %d proposals for %d bullets\n%s", rec.Code, len(out.Proposals), bullets, rec.Body.String())
	}
	if out.Warnings == nil || len(out.Warnings) != 0 {
		t.Errorf("warnings on the example = %v, want an empty list", out.Warnings)
	}
	for _, p := range out.Proposals {
		if p.Status != common.MemoryStatusProposed || p.ProjectID != projHOS || p.Source == nil || p.Source.Kind != common.MemorySourceKindImport {
			t.Fatalf("proposal = %+v", p)
		}
	}
	if all, _ := e.entries.List(context.Background(), projHOS); len(all) != bullets {
		t.Errorf("%d entries stored, want %d", len(all), bullets)
	}

	again := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/import", example, "Content-Type", "text/markdown")
	var second struct {
		Proposals []common.MemoryEntry `json:"proposals"`
		Unchanged int                  `json:"unchanged"`
	}
	again.json(t, &second)
	if len(second.Proposals) != 0 || second.Unchanged != bullets {
		t.Errorf("second import: %d new, %d unchanged; want 0 and %d", len(second.Proposals), second.Unchanged, bullets)
	}

	withUnknown := e.do(authtest.TokenT1QA, projLoom, "POST", "/v1/memory/import", "## overview\n- Loom is a video tool.\n\n## frobnicate\n- not a section\n- nor this\n", "Content-Type", "text/markdown")
	if withUnknown.Code != http.StatusForbidden {
		t.Fatalf("qa token of another project: %d, want 403", withUnknown.Code)
	}
	unknown := e.do(authtest.TokenT1Admin, projLoom, "POST", "/v1/memory/import", "## overview\n- Loom is a video tool.\n\n## frobnicate\n- not a section\n- nor this\n", "Content-Type", "text/markdown")
	var u struct {
		Proposals []common.MemoryEntry `json:"proposals"`
		Warnings  []string             `json:"warnings"`
	}
	unknown.json(t, &u)
	if len(u.Proposals) != 1 || len(u.Warnings) != 1 || !strings.Contains(u.Warnings[0], "frobnicate") {
		t.Errorf("unknown heading: %d proposals, warnings %v", len(u.Proposals), u.Warnings)
	}

	if rec := e.do(authtest.TokenT1Viewer, projHOS, "POST", "/v1/memory/import", example); rec.Code != http.StatusForbidden {
		t.Errorf("viewer import: %d, want 403", rec.Code)
	}
	if rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/import", "  \n"); rec.Code != http.StatusBadRequest {
		t.Errorf("empty import: %d, want 400", rec.Code)
	}
	if rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/memory/import", strings.Repeat("a", (1<<20)+1)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("huge import: %d, want 413", rec.Code)
	}
}

// syncEngine answers the repository calls the in-memory engine has no
// repository for.
type syncEngine struct {
	*libmemory.Engine
	pull func() (libmemory.ImportResult, error)
	push func() (common.PullRequest, error)
}

func (s syncEngine) SyncFromRepo(context.Context, string, string) (libmemory.ImportResult, error) {
	return s.pull()
}

func (s syncEngine) PushToRepo(context.Context, string, string) (common.PullRequest, error) {
	return s.push()
}

func TestMemory_SyncMapsEngineOutcomes(t *testing.T) {
	var pullErr, pushErr error
	e := newEnv(t, func(c *memoryapi.Config) {
		eng := c.Memory.(*libmemory.Engine)
		c.Memory = syncEngine{
			Engine: eng,
			pull: func() (libmemory.ImportResult, error) {
				return libmemory.ImportResult{Proposals: []common.MemoryEntry{{ID: "x", Section: common.MemorySectionGlossary, Status: common.MemoryStatusProposed}}, Unchanged: 2, Warnings: []string{"w"}}, pullErr
			},
			push: func() (common.PullRequest, error) {
				return common.PullRequest{ID: "7", URL: "https://scm/pr/7"}, pushErr
			},
		}
	})
	post := func(token, body string) resp {
		return e.do(token, projHOS, "POST", "/v1/memory/sync", body)
	}

	rec := post(authtest.TokenT1Admin, `{"direction":"pull"}`)
	var pull struct {
		Direction string               `json:"direction"`
		Proposals []common.MemoryEntry `json:"proposals"`
		Unchanged int                  `json:"unchanged"`
	}
	rec.json(t, &pull)
	if rec.Code != http.StatusAccepted || pull.Direction != "pull" || len(pull.Proposals) != 1 || pull.Unchanged != 2 {
		t.Errorf("pull: %d %s", rec.Code, rec.Body.String())
	}
	rec = post(authtest.TokenT1Admin, `{"direction":"push"}`)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"pullRequest"`) || !strings.Contains(rec.Body.String(), `"upToDate":false`) {
		t.Errorf("push: %d %s", rec.Code, rec.Body.String())
	}
	pushErr = libmemory.ErrUpToDate
	if rec := post(authtest.TokenT1Admin, `{"direction":"push"}`); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"upToDate":true`) {
		t.Errorf("push up to date: %d %s", rec.Code, rec.Body.String())
	}
	for _, tc := range []struct {
		err  error
		want int
	}{{libmemory.ErrSyncOff, 409}, {libmemory.ErrNoRepo, 409}, {libmemory.ErrOutsideFile, 409}, {errors.New("scm down"), 500}} {
		pushErr, pullErr = tc.err, tc.err
		for _, dir := range []string{"push", "pull"} {
			rec := post(authtest.TokenT1Admin, `{"direction":"`+dir+`"}`)
			if rec.Code != tc.want || strings.Contains(rec.Body.String(), "scm down") {
				t.Errorf("%s with %v: %d %s, want %d without the cause", dir, tc.err, rec.Code, rec.Body.String(), tc.want)
			}
		}
	}
	if rec := post(authtest.TokenT1Admin, `{"direction":"sideways"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad direction: %d, want 422", rec.Code)
	}
	for _, token := range []string{authtest.TokenT1QA, authtest.TokenT1Approver, authtest.TokenT1Viewer} {
		if rec := post(token, `{"direction":"pull"}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s sync: %d, want 403", token, rec.Code)
		}
	}
}

func TestMemory_RoutesStayOffWithoutAnEngine(t *testing.T) {
	e := newEnv(t, func(c *memoryapi.Config) { c.Memory, c.Scout = nil, nil })
	for _, path := range []string{"/v1/memory/entries", "/v1/memory/render", "/v1/scout"} {
		if rec := e.do(authtest.TokenT1Admin, projHOS, "GET", path, ""); rec.Code == http.StatusOK {
			t.Errorf("GET %s answered 200 with no engine", path)
		}
	}
}
