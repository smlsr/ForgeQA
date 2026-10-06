package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func viewIDs(t T, m ports.Memory, project string, sections []common.MemorySection, budget int) []string {
	t.Helper()
	entries, err := m.View(ctx(), project, sections, budget)
	fatalIf(t, err, "View")
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.ID)
	}
	return ids
}

// MemorySuite runs the Memory conformance cases.
func MemorySuite(t T, newMemory func() ports.Memory) {
	t.Helper()
	const project = "01PROJ"
	entry := common.MemoryEntry{ProjectID: project, Section: common.MemorySectionTestCommands, Body: "run tests with make test"}
	run(t, "a_proposed_entry_is_not_injected_until_confirmed", func(t T) {
		m := newMemory()
		e, err := m.Propose(ctx(), entry)
		fatalIf(t, err, "Propose")
		if e.ID == "" || e.Status != common.MemoryStatusProposed {
			t.Fatalf("Propose = %+v, want an id and status proposed", e)
		}
		if contains(viewIDs(t, m, project, nil, 1000), e.ID) {
			t.Errorf("a proposed entry appears in View")
		}
		c, err := m.Confirm(ctx(), e.ID, "alice")
		fatalIf(t, err, "Confirm")
		if c.Status != common.MemoryStatusActive {
			t.Errorf("Confirm status = %q, want active", c.Status)
		}
		if !contains(viewIDs(t, m, project, nil, 1000), e.ID) {
			t.Errorf("a confirmed entry is missing from View")
		}
	})
	run(t, "a_stale_entry_leaves_the_view", func(t T) {
		m := newMemory()
		e, err := m.Propose(ctx(), entry)
		fatalIf(t, err, "Propose")
		_, err = m.Confirm(ctx(), e.ID, "alice")
		fatalIf(t, err, "Confirm")
		fatalIf(t, m.MarkStale(ctx(), e.ID, "command changed"), "MarkStale")
		if contains(viewIDs(t, m, project, nil, 1000), e.ID) {
			t.Errorf("a stale entry appears in View")
		}
	})
	run(t, "confirm_and_stale_on_an_unknown_id_are_not_found", func(t T) {
		m := newMemory()
		_, err := m.Confirm(ctx(), "01NONE", "alice")
		wantErr(t, err, ports.ErrNotFound, "Confirm(unknown)")
		wantErr(t, m.MarkStale(ctx(), "01NONE", "x"), ports.ErrNotFound, "MarkStale(unknown)")
	})
	run(t, "view_filters_by_section_and_project", func(t T) {
		m := newMemory()
		e, err := m.Propose(ctx(), entry)
		fatalIf(t, err, "Propose")
		_, err = m.Confirm(ctx(), e.ID, "alice")
		fatalIf(t, err, "Confirm")
		if contains(viewIDs(t, m, project, []common.MemorySection{common.MemorySectionGlossary}, 1000), e.ID) {
			t.Errorf("View(glossary) returned a test_commands entry")
		}
		if contains(viewIDs(t, m, "01OTHER", nil, 1000), e.ID) {
			t.Errorf("View of another project returned the entry")
		}
	})
	run(t, "view_stays_inside_the_token_budget", func(t T) {
		m := newMemory()
		long := entry
		long.Body = repeat("word ", 800)
		e, err := m.Propose(ctx(), long)
		fatalIf(t, err, "Propose")
		_, err = m.Confirm(ctx(), e.ID, "alice")
		fatalIf(t, err, "Confirm")
		if contains(viewIDs(t, m, project, nil, 10), e.ID) {
			t.Errorf("an 800-word entry fit in a 10-token budget")
		}
	})
	run(t, "a_clarification_answer_becomes_an_active_entry_with_full_confidence", func(t T) {
		m := newMemory()
		e, err := m.AnswerFromClarification(ctx(), project, common.ClarificationQuestion{N: 1, Text: "How do I run the tests?"}, common.ClarificationAnswer{N: 1, Text: "make test"})
		fatalIf(t, err, "AnswerFromClarification")
		if e.Section != common.MemorySectionQaAnswers || e.Status != common.MemoryStatusActive || e.Confidence != 1.0 {
			t.Errorf("answer entry = %+v, want qa_answers, active, confidence 1.0", e)
		}
		if !contains(viewIDs(t, m, project, []common.MemorySection{common.MemorySectionQaAnswers}, 1000), e.ID) {
			t.Errorf("the answer is missing from View")
		}
	})
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}
