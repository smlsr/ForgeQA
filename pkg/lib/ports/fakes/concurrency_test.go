package fakes_test

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// Fakes must be safe for concurrent use; run with -race.
func TestFakes_concurrentUse(t *testing.T) {
	ctx := context.Background()
	tracker := fakes.NewTracker()
	bundles := fakes.NewBundleWriter()
	memory := fakes.NewMemory()
	runs := fakes.NewRuns()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key, err := tracker.CreateIssue(ctx, map[string]any{"summary": "s"})
			if err != nil {
				t.Errorf("CreateIssue: %v", err)
				return
			}
			if _, err := tracker.UpsertComment(ctx, key, "qa:m", "body"); err != nil {
				t.Errorf("UpsertComment: %v", err)
			}
			name := fmt.Sprintf("f%d.txt", i)
			if _, err := bundles.PutFile(ctx, "01RUN", name, bytes.NewReader([]byte(name))); err != nil {
				t.Errorf("PutFile: %v", err)
			}
			if _, err := memory.Propose(ctx, common.MemoryEntry{ProjectID: "p", Section: common.MemorySectionGlossary, Body: "x"}); err != nil {
				t.Errorf("Propose: %v", err)
			}
			_, _ = runs.Start(ctx, "p", common.RunRequest{TicketRef: fmt.Sprintf("T-%d", i)})
		}()
	}
	wg.Wait()
	idx, err := bundles.Index(ctx, "01RUN")
	if err != nil || len(idx.Files) != 16 {
		t.Errorf("Index = %d files, err %v, want 16", len(idx.Files), err)
	}
	if got := len(tracker.CallsTo("CreateIssue")); got != 16 {
		t.Errorf("recorded %d CreateIssue calls, want 16", got)
	}
}

func TestFakes_deterministicIDs(t *testing.T) {
	ctx := context.Background()
	a, b := fakes.NewMemory(), fakes.NewMemory()
	e := common.MemoryEntry{ProjectID: "p", Section: common.MemorySectionGlossary, Body: "x"}
	x, _ := a.Propose(ctx, e)
	y, _ := b.Propose(ctx, e)
	if x.ID != y.ID || x.UpdatedAt.String() != y.UpdatedAt.String() {
		t.Errorf("two fresh fakes gave ids %q and %q", x.ID, y.ID)
	}
}
