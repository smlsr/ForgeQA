package skills

import (
	"context"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// ctxStore refuses writes made with a finished context, as a database driver does.
type ctxStore struct{ *MemStore }

func (s ctxStore) UpdateSelfTest(ctx context.Context, t SelfTest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.MemStore.UpdateSelfTest(ctx, t)
}

func TestSkills_AC5_canceledRunContextStillStoresTheTerminalStatus(t *testing.T) {
	mem := NewMemStore()
	rt := fakes.NewSkills()
	rt.OnExecute("redis-inject", common.SuiteResult{Status: common.TestStatusPass})
	hubs := newHub()
	svc := &Service{Store: ctxStore{mem}, Runtime: rt, hub: hubs}

	row := SelfTest{ID: "st-1", ProjectID: "p-hos", SkillKey: "redis-inject", Version: "1.2.0", Status: SelfTestRunning, CreatedAt: time.Now()}
	if err := mem.InsertSelfTest(context.Background(), row); err != nil {
		t.Fatal(err)
	}
	events, unsubscribe := hubs.subscribe(row.ProjectID, row.SkillKey)
	defer unsubscribe()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m := common.SkillManifest{Key: "redis-inject", Version: "1.2.0", SelfTest: &common.SkillSelfTest{Expect: "pass"}}
	svc.runSelfTest(ctx, row, m)

	got, err := mem.LatestSelfTest(context.Background(), row.ProjectID, row.SkillKey)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status == SelfTestRunning {
		t.Fatalf("stored row is still %q after a canceled run context", got.Status)
	}
	select {
	case ev := <-events:
		if ev.Name != EventCompleted || ev.Test.Status != got.Status {
			t.Errorf("event = %s/%s, stored = %s", ev.Name, ev.Test.Status, got.Status)
		}
	default:
		t.Error("no completed event published")
	}
}
