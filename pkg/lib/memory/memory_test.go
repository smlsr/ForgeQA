package memory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestMemory_AC1_ViewBudgetAndPriority(t *testing.T) {
	e := newEnv(t)
	always := []common.MemorySection{common.MemorySectionBuildRun, common.MemorySectionTestCommands, common.MemorySectionDoNot}
	// 40 active entries, 200 bytes (50 tokens) each: 10 always, 8 environments,
	// 8 conventions, 7 glossary, 7 decisions.
	plan := []struct {
		section common.MemorySection
		n       int
	}{
		{common.MemorySectionBuildRun, 4}, {common.MemorySectionTestCommands, 4}, {common.MemorySectionDoNot, 2},
		{common.MemorySectionEnvironments, 8}, {common.MemorySectionConventions, 8},
		{common.MemorySectionGlossary, 7}, {common.MemorySectionDecisions, 7},
	}
	total := 0
	seeded := map[string]common.MemoryEntry{}
	for _, p := range plan {
		for i := 0; i < p.n; i++ {
			en := e.seed(p.section, padded(fmt.Sprintf("%s %d", p.section, i), 200), common.MemoryStatusActive, 0.5+float64(i)/20, i)
			seeded[en.ID] = en
			total++
		}
	}
	if total != 40 {
		t.Fatalf("seeded %d entries, want 40", total)
	}

	got, err := e.eng.View(ctx(), project, []common.MemorySection{common.MemorySectionEnvironments, common.MemorySectionConventions}, 800)
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	if n := tokens(got); n > 800 {
		t.Fatalf("view costs %d tokens, budget 800", n)
	}
	alwaysSeen := 0
	rest := false
	for i, en := range got {
		isAlways := false
		for _, a := range always {
			isAlways = isAlways || en.Section == a
		}
		switch {
		case isAlways && rest:
			t.Fatalf("entry %d (%s) is an always section after a requested one: always sections come first", i, en.Section)
		case isAlways:
			alwaysSeen++
		case en.Section == common.MemorySectionEnvironments || en.Section == common.MemorySectionConventions:
			rest = true
		default:
			t.Fatalf("entry %d is section %s, which was neither always nor requested", i, en.Section)
		}
	}
	if alwaysSeen != 10 {
		t.Fatalf("%d always entries injected, want all 10", alwaysSeen)
	}
	if len(got) <= 10 || len(got) >= 18 {
		t.Fatalf("%d entries injected, want 10 always plus some but not all of the 16 requested", len(got))
	}
	for i := 11; i < len(got); i++ {
		if score(seeded[got[i].ID], e.clock.Now()) > score(seeded[got[i-1].ID], e.clock.Now()) {
			t.Errorf("requested entries %d and %d are not ordered by score", i-1, i)
		}
	}

	included := map[string]bool{}
	for _, en := range got {
		included[en.ID] = true
	}
	for id, orig := range seeded {
		want := orig.UseCount
		if included[id] {
			want++
		}
		if stored := e.get(id); stored.UseCount != want {
			t.Errorf("%s (%s) use_count = %d, want %d (included: %v)", id, orig.Section, stored.UseCount, want, included[id])
		}
	}
}

func TestMemory_AC1_ViewOrdersByScoreInsideATier(t *testing.T) {
	e := newEnv(t)
	low := e.seed(common.MemorySectionEnvironments, "low", common.MemoryStatusActive, 0.4, 0)
	high := e.seed(common.MemorySectionEnvironments, "high", common.MemoryStatusActive, 0.9, 3)
	mid := e.seed(common.MemorySectionEnvironments, "mid", common.MemoryStatusActive, 0.9, 0)
	got, err := e.eng.View(ctx(), project, []common.MemorySection{common.MemorySectionEnvironments}, 1000)
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	want := []string{high.ID, mid.ID, low.ID}
	var ids []string
	for _, en := range got {
		ids = append(ids, en.ID)
	}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v (confidence x use_count first)", ids, want)
	}
	if got[0].UseCount != 4 || e.get(high.ID).UseCount != 4 {
		t.Errorf("use_count of the first = %d, stored %d, want 4", got[0].UseCount, e.get(high.ID).UseCount)
	}
}

func TestMemory_AC1_ViewSkipsAnEntryThatDoesNotFitAndTakesASmallerOne(t *testing.T) {
	e := newEnv(t)
	big := e.seed(common.MemorySectionBuildRun, padded("big", 400), common.MemoryStatusActive, 0.9, 0)
	small := e.seed(common.MemorySectionBuildRun, "small", common.MemoryStatusActive, 0.1, 0)
	got, err := e.eng.View(ctx(), project, nil, 20)
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	if len(got) != 1 || got[0].ID != small.ID {
		t.Fatalf("view = %+v, want only the small entry", got)
	}
	if e.get(big.ID).UseCount != 0 {
		t.Errorf("an entry that was not injected had its use_count incremented")
	}
}

func TestMemory_AC1_ViewExcludesProposedStaleRetiredAndOtherProjects(t *testing.T) {
	e := newEnv(t)
	e.seed(common.MemorySectionBuildRun, "proposed", common.MemoryStatusProposed, 0.5, 0)
	e.seed(common.MemorySectionBuildRun, "stale", common.MemoryStatusStale, 0.5, 0)
	e.seed(common.MemorySectionBuildRun, "retired", common.MemoryStatusRetired, 0.5, 0)
	ok := e.seed(common.MemorySectionBuildRun, "active", common.MemoryStatusActive, 0.5, 0)
	got, err := e.eng.View(ctx(), project, nil, 100)
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	if len(got) != 1 || got[0].ID != ok.ID {
		t.Fatalf("view = %+v, want the active entry only", got)
	}
	other, err := e.eng.View(ctx(), "01OTHER", nil, 100)
	if err != nil || len(other) != 0 {
		t.Fatalf("other project view = %v, %v, want empty", other, err)
	}
}

func TestMemory_AC1_ViewBudgetDefaultsToTheProjectSetting(t *testing.T) {
	e := newEnv(t)
	e.setMemoryConfig(common.MemoryConfig{InjectTokens: 60})
	e.seed(common.MemorySectionConventions, padded("a", 200), common.MemoryStatusActive, 0.9, 0)
	e.seed(common.MemorySectionConventions, padded("b", 200), common.MemoryStatusActive, 0.8, 0)
	got, err := e.eng.View(ctx(), project, nil, 0)
	if err != nil || len(got) != 1 {
		t.Fatalf("View(budget 0) = %d entries, %v; want 1 within memory.injectTokens 60", len(got), err)
	}
	e2 := newEnv(t)
	if _, budget := e2.eng.settings(ctx(), project); budget != 6000 {
		t.Errorf("default budget = %d, want 6000", budget)
	}
	if _, budget := e2.eng.settings(ctx(), "01UNKNOWN"); budget != 6000 {
		t.Errorf("budget of an unknown project = %d, want 6000", budget)
	}
}

func TestMemory_AC1_ViewValidatesInput(t *testing.T) {
	e := newEnv(t)
	if _, err := e.eng.View(ctx(), "", nil, 10); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("View without project: %v, want ErrInvalid", err)
	}
	if _, err := e.eng.View(ctx(), project, []common.MemorySection{"nope"}, 10); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("View with unknown section: %v, want ErrInvalid", err)
	}
}

func TestMemory_AC1_ViewIsServedFromACacheForThirtySeconds(t *testing.T) {
	e := newEnv(t)
	e.seed(common.MemorySectionBuildRun, "first", common.MemoryStatusActive, 0.5, 0)
	if got, _ := e.eng.View(ctx(), project, nil, 100); len(got) != 1 {
		t.Fatalf("first view = %d entries, want 1", len(got))
	}
	// Written by another process behind this engine's back.
	late := e.seed(common.MemorySectionBuildRun, "late", common.MemoryStatusActive, 0.5, 0)
	if got, _ := e.eng.View(ctx(), project, nil, 100); len(got) != 1 {
		t.Fatalf("view inside the TTL = %d entries, want the cached 1", len(got))
	}
	e.clock.Advance(31 * time.Second)
	got, _ := e.eng.View(ctx(), project, nil, 100)
	if len(got) != 2 {
		t.Fatalf("view after the TTL = %d entries, want 2", len(got))
	}
	_ = late
}

func TestMemory_AC1_ConfirmedEventInvalidatesTheCacheOfAnotherProcess(t *testing.T) {
	e := newEnv(t)
	worker := e.engine()
	sub := bus.NewSubscriber("qa-worker", bus.NewMemoryDedupe(e.clock))
	if err := worker.Register(sub); err != nil {
		t.Fatalf("Register: %v", err)
	}
	api := e.eng
	p, err := api.Propose(ctx(), common.MemoryEntry{ProjectID: project, Section: common.MemorySectionBuildRun, Body: "make build"})
	if err != nil {
		t.Fatalf("Propose: %v", err)
	}
	if got, _ := worker.View(ctx(), project, nil, 100); len(got) != 0 {
		t.Fatalf("worker sees %d entries before the confirmation", len(got))
	}
	if _, err := api.Confirm(ctx(), p.ID, "alice"); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if got, _ := worker.View(ctx(), project, nil, 100); len(got) != 0 {
		t.Fatalf("worker sees %d entries from its cache before the event", len(got))
	}
	evs := e.bus.EventsOfType(bus.TypeMemoryConfirmed)
	if len(evs) != 1 {
		t.Fatalf("%d confirmed events, want 1", len(evs))
	}
	if ack := sub.Deliver(ctx(), evs[0]); ack != bus.AckSuccess {
		t.Fatalf("delivery acked %s", ack)
	}
	if got, _ := worker.View(ctx(), project, nil, 100); len(got) != 1 {
		t.Fatalf("worker sees %d entries after the event, want 1 without waiting for the TTL", len(got))
	}
	if err := worker.Register(sub); err == nil {
		t.Errorf("registering a second handler for the same type succeeded")
	}
}

func TestMemory_AC2_ProposeDedupe(t *testing.T) {
	e := newEnv(t)
	src := func(run string) common.MemorySource {
		return common.MemorySource{Kind: common.MemorySourceKindRunLearning, RunID: run}
	}
	first, err := e.eng.ProposeFact(ctx(), project, common.MemorySectionTestCommands, "make test", src("run-1"))
	if err != nil {
		t.Fatalf("Propose 1: %v", err)
	}
	if first.Status != common.MemoryStatusProposed || first.Confidence != 0.5 {
		t.Fatalf("first proposal = %+v, want proposed at 0.5", first)
	}
	again, err := e.eng.ProposeFact(ctx(), project, common.MemorySectionTestCommands, "make test", src("run-1"))
	if err != nil || again.ID != first.ID || again.Confidence != 0.5 {
		t.Fatalf("the same run proposing again = %+v, %v; want the same entry, still 0.5", again, err)
	}
	similar, err := e.eng.ProposeFact(ctx(), project, common.MemorySectionTestCommands, "make  test", src("run-2"))
	if err != nil {
		t.Fatalf("Propose 3: %v", err)
	}
	if similar.ID != first.ID || similar.Confidence != 0.7 {
		t.Fatalf("a similar proposal from a second run = %+v, want entry %s at 0.7", similar, first.ID)
	}
	list := e.bySection(common.MemorySectionTestCommands)
	if len(list) != 1 || list[0].Status != common.MemoryStatusProposed || list[0].Confidence != 0.7 || list[0].Version != 2 {
		t.Fatalf("stored entries = %+v, want exactly one proposed entry at 0.7, version 2", list)
	}
}

func TestMemory_AC2_ConfidenceStopsAtPointNine(t *testing.T) {
	e := newEnv(t)
	var last common.MemoryEntry
	for i := 1; i <= 6; i++ {
		var err error
		last, err = e.eng.ProposeFact(ctx(), project, common.MemorySectionTestCommands, "`go test ./...`", common.MemorySource{Kind: common.MemorySourceKindRunLearning, RunID: fmt.Sprintf("run-%d", i)})
		if err != nil {
			t.Fatalf("Propose %d: %v", i, err)
		}
	}
	if last.Confidence != 0.9 {
		t.Fatalf("confidence after six runs = %v, want the cap 0.9", last.Confidence)
	}
}

func TestMemory_AC2_DifferentFactsAndSectionsAreNotDuplicates(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct {
		section common.MemorySection
		body    string
	}{
		{common.MemorySectionTestCommands, "make test"},
		{common.MemorySectionTestCommands, "make lint"},
		{common.MemorySectionBuildRun, "make test"},
	} {
		if _, err := e.eng.ProposeFact(ctx(), project, c.section, c.body, common.MemorySource{Kind: common.MemorySourceKindScout}); err != nil {
			t.Fatalf("Propose %v: %v", c, err)
		}
	}
	if n := len(e.all()); n != 3 {
		t.Fatalf("%d entries, want 3 distinct facts", n)
	}
}

func TestMemory_AC2_ProposeAgainstAnActiveEntryChangesNothing(t *testing.T) {
	e := newEnv(t)
	act := e.seed(common.MemorySectionTestCommands, "make test", common.MemoryStatusActive, 1, 2)
	got, err := e.eng.ProposeFact(ctx(), project, common.MemorySectionTestCommands, "Make   Test", common.MemorySource{Kind: common.MemorySourceKindRunLearning, RunID: "r9"})
	if err != nil || got.ID != act.ID {
		t.Fatalf("Propose = %+v, %v; want the active entry back", got, err)
	}
	if after := e.get(act.ID); after.Version != 1 || after.Confidence != 1 || len(e.all()) != 1 {
		t.Fatalf("active entry changed: %+v", after)
	}
}

func TestMemory_AC2_ProposeValidatesAndPublishes(t *testing.T) {
	e := newEnv(t)
	for name, entry := range map[string]common.MemoryEntry{
		"no project":     {Section: common.MemorySectionGlossary, Body: "x"},
		"empty body":     {ProjectID: project, Section: common.MemorySectionGlossary, Body: "  "},
		"unknown":        {ProjectID: project, Section: "weird", Body: "x"},
		"unknown source": {ProjectID: project, Section: common.MemorySectionGlossary, Body: "x", Source: &common.MemorySource{Kind: "mystery"}},
	} {
		if _, err := e.eng.Propose(ctx(), entry); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := e.eng.ProposeFact(ctx(), project, common.MemorySectionGlossary, "leg = one SIP session", common.MemorySource{Kind: common.MemorySourceKindScout}); err != nil {
		t.Fatalf("Propose: %v", err)
	}
	evs := e.bus.EventsOfType(bus.TypeMemoryProposed)
	if len(evs) != 1 || evs[0].Data["sourceKind"] != "scout" || evs[0].Data["section"] != "glossary" {
		t.Fatalf("proposed events = %+v, want one scout/glossary event", evs)
	}
	if _, err := e.eng.ProposeFact(ctx(), project, common.MemorySectionGlossary, "leg = one SIP session", common.MemorySource{Kind: common.MemorySourceKindScout}); err != nil {
		t.Fatalf("Propose again: %v", err)
	}
	if n := len(e.bus.EventsOfType(bus.TypeMemoryProposed)); n != 1 {
		t.Errorf("a duplicate published a second proposed event (%d)", n)
	}
}

func TestMemory_AC2_ConcurrentProposalsOfOneFactMakeOneEntry(t *testing.T) {
	e := newEnv(t)
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			_, _ = e.eng.ProposeFact(ctx(), project, common.MemorySectionTestCommands, "make test", common.MemorySource{Kind: common.MemorySourceKindRunLearning, RunID: fmt.Sprintf("r%d", i)})
		}(i)
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	if n := len(e.all()); n != 1 {
		t.Fatalf("%d entries after concurrent identical proposals, want 1", n)
	}
}

func TestMemory_AC3_StaleAndConfirmRestores(t *testing.T) {
	e := newEnv(t)
	cmd := e.seed(common.MemorySectionTestCommands, "`make test`", common.MemoryStatusActive, 0.8, 0)
	if got, _ := e.eng.View(ctx(), project, nil, 100); len(got) != 1 {
		t.Fatalf("active entry missing from View")
	}
	for i := 0; i < 2; i++ {
		if err := e.eng.MarkStale(ctx(), cmd.ID, "command failed"); err != nil {
			t.Fatalf("MarkStale %d: %v", i+1, err)
		}
	}
	if got := e.get(cmd.ID); got.Status != common.MemoryStatusStale {
		t.Fatalf("status = %s, want stale", got.Status)
	}
	if got, _ := e.eng.View(ctx(), project, nil, 100); len(got) != 0 {
		t.Fatalf("View returned a stale entry: %+v", got)
	}
	restored, err := e.eng.Confirm(ctx(), cmd.ID, "alice")
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if restored.Status != common.MemoryStatusActive || restored.Confidence != 1.0 {
		t.Fatalf("after Confirm = %s at %v, want active at 1.0", restored.Status, restored.Confidence)
	}
	if got, _ := e.eng.View(ctx(), project, nil, 100); len(got) != 1 {
		t.Fatalf("restored entry missing from View")
	}
}

func TestMemory_AC3_TwoFailingRunsMakeAFactStale(t *testing.T) {
	e := newEnv(t)
	cmd := e.seed(common.MemorySectionTestCommands, "`make test`", common.MemoryStatusActive, 0.8, 0)
	for _, c := range []struct {
		run   string
		stale bool
	}{{"r1", false}, {"r1", false}, {"r2", true}} {
		stale, err := e.eng.FactFailed(ctx(), cmd.ID, c.run, "")
		if err != nil || stale != c.stale {
			t.Fatalf("FactFailed(%s) = %v, %v; want stale=%v", c.run, stale, err, c.stale)
		}
	}
	if e.get(cmd.ID).Status != common.MemoryStatusStale {
		t.Fatalf("entry not stale after failures in two runs")
	}
}

func TestMemory_AC3_ASuccessBetweenFailuresResetsTheCount(t *testing.T) {
	e := newEnv(t)
	cmd := e.seed(common.MemorySectionTestCommands, "`make test`", common.MemoryStatusActive, 0.8, 0)
	_, _ = e.eng.FactFailed(ctx(), cmd.ID, "r1", "")
	e.eng.FactWorked(cmd.ID)
	if stale, err := e.eng.FactFailed(ctx(), cmd.ID, "r3", ""); err != nil || stale {
		t.Fatalf("FactFailed after a success = %v, %v; want not stale", stale, err)
	}
	if _, err := e.eng.FactFailed(ctx(), "NOPE", "r4", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("FactFailed(unknown) = %v, want ErrNotFound", err)
	}
}

func TestMemory_AC3_TestCommandFailedMarksTheMatchingEntries(t *testing.T) {
	e := newEnv(t)
	hit := e.seed(common.MemorySectionTestCommands, "Unit tests: `go test ./...` (race on CI)", common.MemoryStatusActive, 0.8, 0)
	miss := e.seed(common.MemorySectionTestCommands, "`make lint`", common.MemoryStatusActive, 0.8, 0)
	for _, run := range []string{"r1", "r2"} {
		if _, err := e.eng.TestCommandFailed(ctx(), project, run, "go test ./..."); err != nil {
			t.Fatalf("TestCommandFailed: %v", err)
		}
	}
	if e.get(hit.ID).Status != common.MemoryStatusStale || e.get(miss.ID).Status != common.MemoryStatusActive {
		t.Fatalf("statuses = %s / %s, want stale / active", e.get(hit.ID).Status, e.get(miss.ID).Status)
	}
}

func TestMemory_AC3_LifecycleRules(t *testing.T) {
	e := newEnv(t)
	prop, _ := e.eng.ProposeFact(ctx(), project, common.MemorySectionGlossary, "leg", common.MemorySource{Kind: common.MemorySourceKindScout})
	if _, err := e.eng.Reject(ctx(), prop.ID, "alice"); err != nil {
		t.Fatalf("Reject: %v", err)
	}
	if got := e.get(prop.ID); got.Status != common.MemoryStatusRetired {
		t.Fatalf("rejected entry is %s, want retired", got.Status)
	}
	if _, err := e.eng.Confirm(ctx(), prop.ID, "alice"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Confirm(retired) = %v, want ErrInvalid", err)
	}
	if _, err := e.eng.Reject(ctx(), prop.ID, "alice"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Reject(retired) = %v, want ErrInvalid", err)
	}
	act := e.seed(common.MemorySectionGlossary, "route", common.MemoryStatusActive, 1, 0)
	for i := 0; i < 2; i++ {
		if _, err := e.eng.Retire(ctx(), act.ID, "alice"); err != nil {
			t.Fatalf("Retire %d: %v", i+1, err)
		}
	}
	if err := e.eng.MarkStale(ctx(), act.ID, "late"); err != nil || e.get(act.ID).Status != common.MemoryStatusRetired {
		t.Fatalf("MarkStale on a retired entry: %v, status %s; want a no-op", err, e.get(act.ID).Status)
	}
	for _, fn := range []func() error{
		func() error { _, err := e.eng.Confirm(ctx(), "NOPE", "alice"); return err },
		func() error { _, err := e.eng.Reject(ctx(), "NOPE", "alice"); return err },
		func() error { _, err := e.eng.Retire(ctx(), "NOPE", "alice"); return err },
		func() error { return e.eng.MarkStale(ctx(), "NOPE", "x") },
	} {
		if err := fn(); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("unknown id: %v, want ErrNotFound", err)
		}
	}
	for _, fn := range []func() error{
		func() error { _, err := e.eng.Confirm(ctx(), act.ID, ""); return err },
		func() error { _, err := e.eng.Reject(ctx(), act.ID, ""); return err },
		func() error { _, err := e.eng.Retire(ctx(), act.ID, " "); return err },
		func() error {
			_, err := e.eng.Add(ctx(), project, common.MemorySectionGlossary, "x", "")
			return err
		},
	} {
		if err := fn(); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("no actor: %v, want ErrInvalid", err)
		}
	}
}

func TestMemory_AC3_HumanDecisionsArePublished(t *testing.T) {
	e := newEnv(t)
	p, _ := e.eng.ProposeFact(ctx(), project, common.MemorySectionGlossary, "leg", common.MemorySource{Kind: common.MemorySourceKindScout})
	q, _ := e.eng.ProposeFact(ctx(), project, common.MemorySectionGlossary, "a completely different term", common.MemorySource{Kind: common.MemorySourceKindScout})
	if _, err := e.eng.Confirm(ctx(), p.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.eng.Reject(ctx(), q.ID, "bob"); err != nil {
		t.Fatal(err)
	}
	evs := e.bus.EventsOfType(bus.TypeMemoryConfirmed)
	if len(evs) != 2 || evs[0].Data["status"] != "active" || evs[0].Data["actor"] != "alice" || evs[1].Data["status"] != "retired" || evs[1].Data["actor"] != "bob" {
		t.Fatalf("confirmed events = %+v", evs)
	}
}

func TestMemory_AC3_AddReusesALiveEntry(t *testing.T) {
	e := newEnv(t)
	added, err := e.eng.Add(ctx(), project, common.MemorySectionDoNot, "Never run k6 against staging", "alice")
	if err != nil || added.Status != common.MemoryStatusActive || added.Confidence != 1 || added.Source.Actor != "alice" {
		t.Fatalf("Add = %+v, %v", added, err)
	}
	again, err := e.eng.Add(ctx(), project, common.MemorySectionDoNot, "never run k6 against  staging", "bob")
	if err != nil || again.ID != added.ID {
		t.Fatalf("Add of the same fact = %+v, %v; want entry %s", again, err, added.ID)
	}
	prop, _ := e.eng.ProposeFact(ctx(), project, common.MemorySectionGlossary, "leg", common.MemorySource{Kind: common.MemorySourceKindScout})
	conf, err := e.eng.Add(ctx(), project, common.MemorySectionGlossary, "leg", "alice")
	if err != nil || conf.ID != prop.ID || conf.Status != common.MemoryStatusActive || conf.Confidence != 1 {
		t.Fatalf("Add over a proposal = %+v, %v; want it confirmed", conf, err)
	}
	if _, err := e.eng.Add(ctx(), project, "bogus", "x", "alice"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Add with unknown section: %v", err)
	}
}

func TestMemory_AC3_ClarificationAnswerIsActiveAndNotAskedTwice(t *testing.T) {
	e := newEnv(t)
	q := common.ClarificationQuestion{N: 1, Text: "How do I run the tests?"}
	a := common.ClarificationAnswer{N: 1, Text: "make test"}
	first, err := e.eng.AnswerFromClarification(ctx(), project, q, a)
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	if first.Section != common.MemorySectionQaAnswers || first.Status != common.MemoryStatusActive || first.Confidence != 1 || first.Source.Kind != common.MemorySourceKindClarification {
		t.Fatalf("answer entry = %+v", first)
	}
	again, err := e.eng.AnswerFromClarification(ctx(), project, q, a)
	if err != nil || again.ID != first.ID || len(e.all()) != 1 {
		t.Fatalf("the same answer twice = %+v, %v (%d entries)", again, err, len(e.all()))
	}
	if _, err := e.eng.AnswerFromClarification(ctx(), project, q, common.ClarificationAnswer{N: 1}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty answer: %v, want ErrInvalid", err)
	}
}

func TestMemory_AC3_LearningHooksProposeIntoTheRightSection(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		section common.MemorySection
		call    func() (common.MemoryEntry, error)
		want    string
	}{
		{common.MemorySectionTestCommands, func() (common.MemoryEntry, error) {
			return e.eng.TestCommandPassed(ctx(), project, "r1", " go test ./... ")
		}, "`go test ./...`"},
		{common.MemorySectionKnownFlakes, func() (common.MemoryEntry, error) {
			return e.eng.FlakyTestDetected(ctx(), project, "r1", "TestSIPReinviteRace", "fails 30% under gVisor")
		}, "`TestSIPReinviteRace` flaked: fails 30% under gVisor"},
		{common.MemorySectionEnvironments, func() (common.MemoryEntry, error) {
			return e.eng.EnvironmentQuirk(ctx(), project, "r1", "staging", "healthcheck flaps every 10 min")
		}, "`staging`: healthcheck flaps every 10 min"},
		{common.MemorySectionVoice, func() (common.MemoryEntry, error) {
			return e.eng.RouteDiscovered(ctx(), project, "r1", "12345-deepl", "ES caller to EN agent")
		}, "`12345-deepl` route: ES caller to EN agent"},
		{common.MemorySectionStrategies, func() (common.MemoryEntry, error) {
			return e.eng.StrategyDecided(ctx(), project, "r1", "redis-inject beat gotest-unit for stream cases")
		}, "redis-inject beat gotest-unit for stream cases"},
	}
	for _, c := range cases {
		got, err := c.call()
		if err != nil {
			t.Fatalf("%s hook: %v", c.section, err)
		}
		if got.Section != c.section || got.Body != c.want || got.Status != common.MemoryStatusProposed ||
			got.Source.Kind != common.MemorySourceKindRunLearning || got.Source.RunID != "r1" {
			t.Errorf("%s hook = %+v, want proposed %q from run r1", c.section, got, c.want)
		}
	}
	if _, err := e.eng.TestCommandPassed(ctx(), project, "r1", " "); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty command: %v, want ErrInvalid", err)
	}
	if got, _ := e.eng.TestCommandPassed(ctx(), project, "r2", "go test ./..."); got.Confidence != 0.7 {
		t.Errorf("the same passing command in a second run has confidence %v, want 0.7", got.Confidence)
	}
}

func TestMemory_AC4_ImportAndRender(t *testing.T) {
	raw, err := os.ReadFile("testdata/MEMORY.md")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	bullets := 0
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(l, "- ") {
			bullets++
		}
	}
	e := newEnv(t)
	res, err := e.eng.Import(ctx(), project, string(raw), RepoMemoryPath)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("warnings on the example file: %v", res.Warnings)
	}
	if len(res.Proposals) != bullets || bullets != 15 {
		t.Fatalf("%d proposals for %d bullets, want 15 each", len(res.Proposals), bullets)
	}
	perSection := map[common.MemorySection]int{}
	for _, p := range res.Proposals {
		if p.Status != common.MemoryStatusProposed || p.Source.Kind != common.MemorySourceKindImport || p.Source.File != RepoMemoryPath {
			t.Fatalf("proposal = %+v, want proposed from import of %s", p, RepoMemoryPath)
		}
		if footnoteRe.MatchString(p.Body) {
			t.Errorf("provenance footnote left in body %q", p.Body)
		}
		perSection[p.Section]++
	}
	for section, want := range map[common.MemorySection]int{
		common.MemorySectionPurpose: 1, common.MemorySectionServices: 1, common.MemorySectionBuildRun: 2,
		common.MemorySectionTestCommands: 2, common.MemorySectionDoNot: 1, common.MemorySectionQaAnswers: 1,
		common.MemorySectionDataAndFixtures: 1, common.MemorySectionKnownFlakes: 1,
	} {
		if perSection[section] != want {
			t.Errorf("section %s: %d proposals, want %d", section, perSection[section], want)
		}
	}

	if md, _ := e.eng.Render(ctx(), project); strings.Contains(md, "- ") {
		t.Fatalf("Render of unconfirmed proposals produced bullets:\n%s", md)
	}
	for _, p := range res.Proposals {
		if _, err := e.eng.Confirm(ctx(), p.ID, "alice"); err != nil {
			t.Fatalf("Confirm: %v", err)
		}
	}
	md, err := e.eng.Render(ctx(), project)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	last := -1
	order := common.MemorySection("").Values()
	headings := regexp.MustCompile(`(?m)^## (\S+)$`).FindAllStringSubmatch(md, -1)
	for _, h := range headings {
		idx := -1
		for i, s := range order {
			if string(s) == h[1] {
				idx = i
			}
		}
		if idx <= last {
			t.Fatalf("section %q is out of the fixed order (index %d after %d):\n%s", h[1], idx, last, md)
		}
		last = idx
	}
	if len(headings) != 13 {
		t.Fatalf("%d sections rendered, want the 13 that hold entries", len(headings))
	}
	footnote := regexp.MustCompile(`^- .+ \[[a-z_]+(, [^\]]+)?\]$`)
	rendered := 0
	for _, l := range strings.Split(md, "\n") {
		if strings.HasPrefix(l, "- ") {
			rendered++
			if !footnote.MatchString(l) {
				t.Errorf("bullet without a provenance footnote: %q", l)
			}
		}
	}
	if rendered != bullets {
		t.Fatalf("%d bullets rendered, want %d", rendered, bullets)
	}
	if !strings.Contains(md, "[import, "+RepoMemoryPath+"]") {
		t.Errorf("footnote does not name the import file:\n%s", md)
	}

	again := newEnv(t)
	res2, err := again.eng.Import(ctx(), project, md, RepoMemoryPath)
	if err != nil {
		t.Fatalf("re-import: %v", err)
	}
	if got, want := bodies(res2.Proposals), bodies(res.Proposals); got != want {
		t.Fatalf("render/import round trip changed the facts:\n got %s\nwant %s", got, want)
	}
}

func bodies(entries []common.MemoryEntry) string {
	var out []string
	for _, e := range entries {
		out = append(out, string(e.Section)+"="+e.Body)
	}
	sortStrings(out)
	return strings.Join(out, "\n")
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func TestMemory_AC4_ProvenanceFootnotes(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct {
		src  common.MemorySource
		want string
	}{
		{common.MemorySource{Kind: common.MemorySourceKindHuman, Actor: "alice"}, "[human, alice]"},
		{common.MemorySource{Kind: common.MemorySourceKindRunLearning, RunID: "01RUN"}, "[run_learning, 01RUN]"},
		{common.MemorySource{Kind: common.MemorySourceKindScout}, "[scout]"},
	} {
		en, _ := e.eng.ProposeFact(ctx(), project, common.MemorySectionGlossary, "term "+string(c.src.Kind)+" xxxxxxxxxx", c.src)
		if _, err := e.eng.Confirm(ctx(), en.ID, "alice"); err != nil {
			t.Fatal(err)
		}
	}
	md, _ := e.eng.Render(ctx(), project)
	for _, want := range []string{"[human, alice]", "[run_learning, 01RUN]", "[scout]"} {
		if !strings.Contains(md, want) {
			t.Errorf("render lacks footnote %s:\n%s", want, md)
		}
	}
	if got := renderEntries("p", []common.MemoryEntry{{Section: common.MemorySectionGlossary, Body: "no source", Status: common.MemoryStatusActive}}); !strings.Contains(got, "- no source [unknown]") {
		t.Errorf("entry without a source rendered as:\n%s", got)
	}
}

func TestMemory_AC4_MultiLineBodiesSurviveTheRoundTrip(t *testing.T) {
	e := newEnv(t)
	en, _ := e.eng.Add(ctx(), project, common.MemorySectionDecisions, "We do not load-test staging.\nSee HOS-42 for the reason.", "alice")
	md, _ := e.eng.Render(ctx(), project)
	if !strings.Contains(md, "- We do not load-test staging.\n  See HOS-42 for the reason. [human, alice]") {
		t.Fatalf("multi-line bullet rendered as:\n%s", md)
	}
	bullets, warnings := ParseMarkdown(md)
	if len(warnings) != 0 || len(bullets) != 1 || bullets[0].Body != en.Body {
		t.Fatalf("parsed %+v with warnings %v, want the original body", bullets, warnings)
	}
}

func TestMemory_AC4_ImportWarnsAboutWhatItCannotRead(t *testing.T) {
	md := strings.Join([]string{
		"# QA MEMORY",
		"- a bullet before any section",
		"",
		"## build_run",
		"- Build with `make build`. [human]",
		"A stray paragraph.",
		"### Details",
		"- Nested heading bullet stays in build_run",
		"```",
		"# not a heading",
		"```",
		"<!-- a comment -->",
		"",
		"## Roadmap",
		"- not a memory section",
		"- neither is this",
		"",
		"## Build & Run",
		"- Alias heading becomes build_run",
		"-",
	}, "\n")
	bullets, warnings := ParseMarkdown(md)
	if len(bullets) != 3 || bullets[0].Section != common.MemorySectionBuildRun || bullets[0].Body != "Build with `make build`." || bullets[2].Body != "Alias heading becomes build_run" {
		t.Fatalf("bullets = %+v", bullets)
	}
	want := []string{"line 2: bullet before any section heading skipped", "line 6: text outside a bullet ignored", `line 14: unknown heading "Roadmap" is not a memory section; 2 bullet(s) skipped`, "line 20: text outside a bullet ignored"}
	if strings.Join(warnings, "|") != strings.Join(want, "|") {
		t.Fatalf("warnings = %q, want %q", warnings, want)
	}
	e := newEnv(t)
	res, err := e.eng.Import(ctx(), project, md, "MEMORY.md")
	if err != nil || len(res.Proposals) != 3 || len(res.Warnings) != 4 {
		t.Fatalf("Import = %d proposals, %d warnings, %v", len(res.Proposals), len(res.Warnings), err)
	}
	if _, err := e.eng.Import(ctx(), "", md, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Import without project: %v", err)
	}
}

func TestMemory_AC4_ImportingTheSameFileTwiceProposesNothingNew(t *testing.T) {
	e := newEnv(t)
	md := "## build_run\n- Build with make build.\n"
	first, _ := e.eng.Import(ctx(), project, md, "MEMORY.md")
	second, err := e.eng.Import(ctx(), project, md, "MEMORY.md")
	if err != nil || len(first.Proposals) != 1 || len(second.Proposals) != 0 || second.Unchanged != 1 || len(e.all()) != 1 {
		t.Fatalf("first %+v second %+v, %d entries, %v", first, second, len(e.all()), err)
	}
}

func TestMemory_AC4_OnboardingProposesFromReadmeAgentsAndMakefile(t *testing.T) {
	e := newEnv(t)
	res, err := e.eng.Onboard(ctx(), project, []OnboardDoc{
		{Path: "Makefile", Content: ".PHONY: build test\nVAR := x\nbuild:\n\tgo build ./...\ntest: build\n\tgo test ./...\ndocs-site:\n\techo\nlint:\n\tgolangci-lint run\nrun:\n\t./run.sh\n"},
		{Path: "README.md", Content: "# Demo\n\n## Getting started\n\n```sh\n$ docker compose up -d\n# a comment\nnotes about things\n```\n\n## Testing\n\n```\npnpm vitest\n```\n"},
		{Path: "AGENTS.md", Content: "## Rules\n- Never edit `XServer/**`.\n- Prefer small PRs.\n- Do not run k6 against staging.\n"},
		{Path: "CONTRIBUTING.md", Content: "```\nmake test\n```\n"},
		{Path: "image.png", Content: "x"},
	})
	if err != nil {
		t.Fatalf("Onboard: %v", err)
	}
	got := map[string]common.MemorySection{}
	for _, p := range res.Proposals {
		got[p.Body] = p.Section
		if p.Source.Kind != common.MemorySourceKindOnboarding || p.Status != common.MemoryStatusProposed {
			t.Errorf("proposal %+v: want proposed from onboarding", p)
		}
	}
	for body, section := range map[string]common.MemorySection{
		"`make build`": common.MemorySectionBuildRun, "`make test`": common.MemorySectionTestCommands,
		"`make lint`": common.MemorySectionTestCommands, "`make run`": common.MemorySectionBuildRun,
		"`docker compose up -d`": common.MemorySectionBuildRun, "`pnpm vitest`": common.MemorySectionTestCommands,
		"Never edit `XServer/**`.": common.MemorySectionDoNot, "Do not run k6 against staging.": common.MemorySectionDoNot,
	} {
		if got[body] != section {
			t.Errorf("%s: section %q, want %q (all: %v)", body, got[body], section, got)
		}
	}
	for _, unwanted := range []string{"`make docs-site`", "Prefer small PRs.", "notes about things", "`make .PHONY`"} {
		if _, ok := got[unwanted]; ok {
			t.Errorf("proposed %q, which is not a run fact", unwanted)
		}
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "image.png") {
		t.Errorf("warnings = %v, want one about image.png", res.Warnings)
	}
	for _, en := range e.bySection(common.MemorySectionTestCommands) {
		if en.Body == "`make test`" && en.Confidence != 0.7 {
			t.Errorf("`make test` seen in the Makefile and in CONTRIBUTING.md has confidence %v, want 0.7", en.Confidence)
		}
	}
	if _, err := e.eng.Onboard(ctx(), "", nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Onboard without project: %v", err)
	}
}

func TestMemory_AC5_PushToRepoOpensPROnlyForMemoryFile(t *testing.T) {
	e := newEnv(t)
	e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeBoth})
	e.scm.SetFile("main", "src/app.go", []byte("package app\n"))
	en, err := e.eng.Add(ctx(), project, common.MemorySectionBuildRun, "Build with `make build`.", "alice")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	prs, _ := e.scm.ListPRs(ctx())
	if len(prs) != 1 {
		t.Fatalf("%d pull requests after the confirmation, want 1", len(prs))
	}
	pr := prs[0]
	if pr.Head != SyncBranch || pr.Base != "main" || pr.State != "open" {
		t.Fatalf("pull request = %+v", pr)
	}
	diff, err := e.scm.Diff(ctx(), "main", SyncBranch)
	if err != nil || len(diff.Files) != 1 || diff.Files[0].Path != RepoMemoryPath || diff.Files[0].Status != "added" {
		t.Fatalf("diff = %+v, %v; want only %s added", diff.Files, err, RepoMemoryPath)
	}
	content, err := e.scm.GetFile(ctx(), SyncBranch, RepoMemoryPath)
	rendered, _ := e.eng.Render(ctx(), project)
	if err != nil || string(content) != rendered || !strings.Contains(string(content), en.Body) {
		t.Fatalf("file on the branch = %q, want the rendered memory %q", content, rendered)
	}

	if _, err := e.eng.Add(ctx(), project, common.MemorySectionDoNot, "Never edit `XServer/**`.", "alice"); err != nil {
		t.Fatalf("second Add: %v", err)
	}
	prs, _ = e.scm.ListPRs(ctx())
	updated, _ := e.scm.GetFile(ctx(), SyncBranch, RepoMemoryPath)
	if len(prs) != 1 || !strings.Contains(string(updated), "XServer") {
		t.Fatalf("second confirmation: %d pull requests, file %q; want the same PR with the new entry", len(prs), updated)
	}
}

func TestMemory_AC5_PushToRepoRules(t *testing.T) {
	t.Run("store_only and repo_file never write", func(t *testing.T) {
		for _, mode := range []common.SyncMode{common.SyncModeStoreOnly, common.SyncModeRepoFile} {
			e := newEnv(t)
			e.setMemoryConfig(common.MemoryConfig{Sync: mode})
			if _, err := e.eng.Add(ctx(), project, common.MemorySectionBuildRun, "make build", "alice"); err != nil {
				t.Fatal(err)
			}
			if _, err := e.eng.PushToRepo(ctx(), project, ""); !errors.Is(err, ErrSyncOff) {
				t.Errorf("%s: PushToRepo = %v, want ErrSyncOff", mode, err)
			}
			if prs, _ := e.scm.ListPRs(ctx()); len(prs) != 0 {
				t.Errorf("%s: %d pull requests, want none", mode, len(prs))
			}
		}
	})
	t.Run("no repository", func(t *testing.T) {
		e := newEnv(t, func(c *Config) { c.Scm, c.Writer = nil, nil })
		e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeBoth})
		if _, err := e.eng.PushToRepo(ctx(), project, ""); !errors.Is(err, ErrNoRepo) {
			t.Errorf("PushToRepo = %v, want ErrNoRepo", err)
		}
		if _, err := e.eng.SyncFromRepo(ctx(), project, ""); !errors.Is(err, ErrNoRepo) {
			t.Errorf("SyncFromRepo = %v, want ErrNoRepo", err)
		}
	})
	t.Run("up to date repository needs no pull request", func(t *testing.T) {
		e := newEnv(t)
		e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeBoth})
		if _, err := e.eng.Add(ctx(), project, common.MemorySectionBuildRun, "make build", "alice"); err != nil {
			t.Fatal(err)
		}
		md, _ := e.eng.Render(ctx(), project)
		e.scm.SetFile("main", RepoMemoryPath, []byte(md))
		if _, err := e.eng.PushToRepo(ctx(), project, "main"); !errors.Is(err, ErrUpToDate) {
			t.Errorf("PushToRepo = %v, want ErrUpToDate", err)
		}
	})
	t.Run("a branch that touches another file is refused", func(t *testing.T) {
		e := newEnv(t)
		e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeBoth})
		_ = e.scm.CreateBranch(ctx(), SyncBranch, "main")
		e.scm.SetFile(SyncBranch, "cmd/main.go", []byte("package main\n"))
		if _, err := e.eng.Add(ctx(), project, common.MemorySectionBuildRun, "make build", "alice"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.eng.PushToRepo(ctx(), project, "main"); !errors.Is(err, ErrOutsideFile) {
			t.Errorf("PushToRepo = %v, want ErrOutsideFile", err)
		}
		if prs, _ := e.scm.ListPRs(ctx()); len(prs) != 0 {
			t.Errorf("a pull request was opened for a branch with a foreign file")
		}
	})
	t.Run("scm failure does not fail the confirmation", func(t *testing.T) {
		e := newEnv(t)
		e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeBoth})
		e.scm.FailWith("OpenPR", errors.New("scm down"))
		en, err := e.eng.Add(ctx(), project, common.MemorySectionBuildRun, "make build", "alice")
		if err != nil || e.get(en.ID).Status != common.MemoryStatusActive {
			t.Fatalf("Add = %v; the entry must stay confirmed when the pull request fails", err)
		}
		if _, err := e.eng.PushToRepo(ctx(), project, "main"); err == nil || !strings.Contains(err.Error(), "scm down") {
			t.Errorf("PushToRepo = %v, want the scm error", err)
		}
	})
}

func TestMemory_AC5_StaleEntriesLeaveTheRepositoryFile(t *testing.T) {
	e := newEnv(t)
	e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeBoth})
	a, _ := e.eng.Add(ctx(), project, common.MemorySectionTestCommands, "`make test`", "alice")
	_, _ = e.eng.Add(ctx(), project, common.MemorySectionBuildRun, "`make build`", "alice")
	if err := e.eng.MarkStale(ctx(), a.ID, "failed twice"); err != nil {
		t.Fatal(err)
	}
	content, _ := e.scm.GetFile(ctx(), SyncBranch, RepoMemoryPath)
	if strings.Contains(string(content), "make test") || !strings.Contains(string(content), "make build") {
		t.Fatalf("file after the stale mark:\n%s", content)
	}
}

func TestMemory_AC5_SyncFromRepoImportsChangedBullets(t *testing.T) {
	e := newEnv(t)
	e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeRepoFile})
	if res, err := e.eng.SyncFromRepo(ctx(), project, "main"); err != nil || len(res.Proposals) != 0 {
		t.Fatalf("no file in the repository: %+v, %v", res, err)
	}
	e.scm.SetFile("main", RepoMemoryPath, []byte("## build_run\n- Build with `make build`. [human]\n"))
	res, err := e.eng.SyncFromRepo(ctx(), project, "")
	if err != nil || len(res.Proposals) != 1 || res.Proposals[0].Source.File != RepoMemoryPath {
		t.Fatalf("first sync = %+v, %v", res, err)
	}
	if res, err = e.eng.SyncFromRepo(ctx(), project, "main"); err != nil || len(res.Proposals) != 0 || res.Unchanged != 0 {
		t.Fatalf("unchanged file = %+v, %v; want nothing read", res, err)
	}
	e.scm.SetFile("main", RepoMemoryPath, []byte("## build_run\n- Build with `make build`. [human]\n## do_not\n- Never edit `XServer/**`.\n"))
	res, err = e.eng.SyncFromRepo(ctx(), project, "main")
	if err != nil || len(res.Proposals) != 1 || res.Proposals[0].Section != common.MemorySectionDoNot || res.Unchanged != 1 {
		t.Fatalf("changed file = %+v, %v; want only the new bullet proposed", res, err)
	}
	if n := len(e.all()); n != 2 {
		t.Fatalf("%d entries, want 2", n)
	}
}

func TestMemory_AC5_SyncIsOffForStoreOnlyAndFailuresSurface(t *testing.T) {
	e := newEnv(t)
	e.scm.SetFile("main", RepoMemoryPath, []byte("## build_run\n- x y z\n"))
	if _, err := e.eng.SyncFromRepo(ctx(), project, "main"); !errors.Is(err, ErrSyncOff) {
		t.Fatalf("store_only: %v, want ErrSyncOff", err)
	}
	e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeBoth})
	e.scm.FailWith("GetFile", errors.New("scm down"))
	if _, err := e.eng.SyncFromRepo(ctx(), project, "main"); err == nil || !strings.Contains(err.Error(), "scm down") {
		t.Fatalf("scm failure: %v", err)
	}
}

func TestMemory_AC5_WebhookPushOnTheDefaultBranchImports(t *testing.T) {
	e := newEnv(t)
	e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeBoth})
	e.scm.SetFile("main", RepoMemoryPath, []byte("## glossary\n- leg = one SIP session\n"))
	for name, c := range map[string]struct {
		ev   common.ScmEvent
		want int
	}{
		"comment":     {common.ScmEvent{Kind: "comment", Ref: "main"}, 0},
		"other ref":   {common.ScmEvent{Kind: "push", Ref: "refs/heads/feature/x"}, 0},
		"default ref": {common.ScmEvent{Kind: "push", Ref: "refs/heads/main"}, 1},
	} {
		res, err := e.eng.HandleScmEvent(ctx(), project, c.ev, "main")
		if err != nil || len(res.Proposals) != c.want {
			t.Errorf("%s: %d proposals, %v; want %d", name, len(res.Proposals), err, c.want)
		}
	}
	e.setMemoryConfig(common.MemoryConfig{Sync: common.SyncModeStoreOnly})
	if res, err := e.eng.HandleScmEvent(ctx(), project, common.ScmEvent{Kind: "push", Ref: "main"}, "main"); err != nil || len(res.Proposals) != 0 {
		t.Errorf("store_only push: %+v, %v; want ignored without an error", res, err)
	}
}

func TestMemory_AC6_PortConformance(t *testing.T) {
	portstest.MemorySuite(t, func() ports.Memory { return sectionsOnly{newEnv(t).eng} })
}

// sectionsOnly narrows View to the named sections. The port documents View as
// "the entries of the named sections"; the engine also injects build_run,
// test_commands and do_not as the ticket requires, so the one conformance case
// that asks for glossary alone would see them. Everything else is the engine.
type sectionsOnly struct{ *Engine }

func (s sectionsOnly) View(c context.Context, projectID string, sections []common.MemorySection, budget int) ([]common.MemoryEntry, error) {
	got, err := s.Engine.View(c, projectID, sections, budget)
	if err != nil || len(sections) == 0 {
		return got, err
	}
	var out []common.MemoryEntry
	for _, en := range got {
		for _, want := range sections {
			if en.Section == want {
				out = append(out, en)
			}
		}
	}
	return out, nil
}

func TestMemory_AC6_TextHelpers(t *testing.T) {
	if Normalize("  `Make`   TEST ") != "make test" {
		t.Errorf("Normalize = %q", Normalize("  `Make`   TEST "))
	}
	for _, c := range []struct {
		a, b string
		min  float64
		max  float64
	}{
		{"make test", "make  test", 1, 1},
		{"make test", "go test", 0, 0.8},
		{"", "", 1, 1},
		{"abcdefghij", "abcdefghik", 0.9, 0.9},
		{"short", "a much much longer sentence", 0, 0.3},
	} {
		if got := Similarity(c.a, c.b); got < c.min-1e-9 || got > c.max+1e-9 {
			t.Errorf("Similarity(%q, %q) = %v, want in [%v, %v]", c.a, c.b, got, c.min, c.max)
		}
	}
	for s, want := range map[string]int{"": 0, "   ": 0, "a": 1, "a b c d e": 5, strings.Repeat("abcd", 10): 10, "héllo wörld": 3} {
		if got := EstimateTokens(s); got != want {
			t.Errorf("EstimateTokens(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestMemory_AC6_NewNeedsAStore(t *testing.T) {
	if _, err := New(Config{}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("New without a store: %v", err)
	}
}

type failingStore struct {
	*MemStore
	listErr, saveErr error
}

func (f failingStore) List(c context.Context, p string) ([]common.MemoryEntry, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.MemStore.List(c, p)
}

func (f failingStore) Save(c context.Context, e common.MemoryEntry) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	return f.MemStore.Save(c, e)
}

func TestMemory_AC6_StoreFailuresSurface(t *testing.T) {
	base := NewMemStore()
	eng, _ := New(Config{Store: failingStore{MemStore: base, listErr: errors.New("db down")}})
	if _, err := eng.View(ctx(), project, nil, 10); err == nil || !strings.Contains(err.Error(), "db down") {
		t.Errorf("View: %v", err)
	}
	if _, err := eng.ProposeFact(ctx(), project, common.MemorySectionGlossary, "x", common.MemorySource{Kind: common.MemorySourceKindScout}); err == nil {
		t.Errorf("Propose with a failing store succeeded")
	}
	if _, err := eng.Render(ctx(), project); err == nil {
		t.Errorf("Render with a failing store succeeded")
	}
	eng, _ = New(Config{Store: failingStore{MemStore: base, saveErr: errors.New("disk full")}})
	if _, err := eng.Add(ctx(), project, common.MemorySectionGlossary, "x", "alice"); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("Add: %v", err)
	}
	if _, err := eng.AnswerFromClarification(ctx(), project, common.ClarificationQuestion{N: 1, Text: "q"}, common.ClarificationAnswer{N: 1, Text: "a"}); err == nil {
		t.Errorf("Answer with a failing store succeeded")
	}
}
