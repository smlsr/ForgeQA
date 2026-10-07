package evidence

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var epoch = time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)

type sweepEnv struct {
	idx   *MemoryIndex
	store ports.ObjectStore
	svc   *Service
	now   time.Time
}

func newSweepEnv(t *testing.T) *sweepEnv {
	t.Helper()
	e := &sweepEnv{idx: newIndex(), store: fsStore(t), now: epoch}
	e.svc = New(e.store, e.idx)
	e.svc.Now = func() time.Time { return e.now }
	return e
}

// saveAt saves evidence as if it were written daysAgo days before epoch.
func (e *sweepEnv) saveAt(t *testing.T, run common.Run, name string, daysAgo int) common.ArtifactRef {
	t.Helper()
	e.now = epoch.Add(-time.Duration(daysAgo) * day)
	ref, err := e.svc.Save(bg, run, "log", name, strings.NewReader("evidence "+name))
	if err != nil {
		t.Fatal(err)
	}
	e.now = epoch
	return ref
}

func (e *sweepEnv) sweeper(defaultDays int, projects ...string) *Sweeper {
	return &Sweeper{
		Store: e.store, Index: e.idx, DefaultTTLDays: defaultDays, Now: func() time.Time { return epoch },
		Projects: func(context.Context) ([]string, error) { return projects, nil },
	}
}

func (e *sweepEnv) exists(ref common.ArtifactRef) (object, row bool) {
	_, err := e.store.Head(bg, ref.Key)
	_, rerr := e.idx.Get(bg, ref.ID)
	return err == nil, rerr == nil
}

func TestEvidence_AC4_anApprovedAssetKeepsItsEvidenceAndAnUnreferencedOneIsDeleted(t *testing.T) {
	e := newSweepEnv(t)
	kept := e.saveAt(t, hosRun, "approved-asset.wav", 120)
	gone := e.saveAt(t, hosRun, "unreferenced.log", 120)
	young := e.saveAt(t, hosRun, "recent.log", 10)
	e.idx.Reference(kept.Key)

	res, err := e.sweeper(90, "p-hos").Run(bg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 1 || res.Failed != 0 || res.Projects != 1 || res.Bytes != gone.Bytes {
		t.Errorf("result = %+v", res)
	}
	if o, r := e.exists(kept); !o || !r {
		t.Errorf("the referenced artifact was removed: object %v row %v", o, r)
	}
	if o, r := e.exists(gone); o || r {
		t.Errorf("the unreferenced artifact survived: object %v row %v", o, r)
	}
	if o, r := e.exists(young); !o || !r {
		t.Errorf("an artifact inside its TTL was removed: object %v row %v", o, r)
	}
}

func TestEvidence_AC4_theBoundaryIsExactlyTtlDays(t *testing.T) {
	e := newSweepEnv(t)
	inside := e.saveAt(t, hosRun, "d89.log", 89)
	e.now = epoch.Add(-90*day - time.Second)
	outside, err := e.svc.Save(bg, hosRun, "log", "d90.log", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	e.now = epoch
	if _, err := e.sweeper(90, "p-hos").Run(bg); err != nil {
		t.Fatal(err)
	}
	if o, _ := e.exists(inside); !o {
		t.Error("an 89 day old artifact was removed")
	}
	if o, _ := e.exists(outside); o {
		t.Error("an artifact older than 90 days survived")
	}
}

func TestEvidence_AC4_aProjectOverrideBeatsTheDefault(t *testing.T) {
	e := newSweepEnv(t)
	e.idx.AddProject("p-short", "t1", 7)
	short := common.Run{ID: "run-s", ProjectID: "p-short", TicketRef: "S-1", Pass: 1}
	loom := common.Run{ID: "run-l", ProjectID: "p-loom", TicketRef: "L-1", Pass: 1}
	shortOld := e.saveAt(t, short, "a.log", 10)
	loomSame := e.saveAt(t, loom, "a.log", 10)

	res, err := e.sweeper(90, "p-short", "p-loom").Run(bg)
	if err != nil || res.Deleted != 1 || res.Projects != 2 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if o, _ := e.exists(shortOld); o {
		t.Error("the 7 day project kept a 10 day old artifact")
	}
	if o, _ := e.exists(loomSame); !o {
		t.Error("the default 90 day project lost a 10 day old artifact")
	}
}

func TestEvidence_AC4_aSweepDoesNotCrossProjects(t *testing.T) {
	e := newSweepEnv(t)
	loom := common.Run{ID: "run-l", ProjectID: "p-loom", TicketRef: "L-1", Pass: 1}
	other := e.saveAt(t, loom, "a.log", 400)
	if _, err := e.sweeper(90, "p-hos").Run(bg); err != nil {
		t.Fatal(err)
	}
	if o, r := e.exists(other); !o || !r {
		t.Error("sweeping p-hos removed evidence of p-loom")
	}
}

type flakyStore struct {
	ports.ObjectStore
	failKey string
}

func (f flakyStore) Delete(ctx context.Context, key string) error {
	if key == f.failKey {
		return errors.New("store unavailable")
	}
	return f.ObjectStore.Delete(ctx, key)
}

func TestEvidence_AC4_aFailedObjectDeleteKeepsTheRowForTheNextRun(t *testing.T) {
	e := newSweepEnv(t)
	stuck := e.saveAt(t, hosRun, "stuck.log", 200)
	fine := e.saveAt(t, hosRun, "fine.log", 200)

	s := e.sweeper(90, "p-hos")
	s.Store = flakyStore{ObjectStore: e.store, failKey: stuck.Key}
	res, err := s.Run(bg)
	if err != nil || res.Deleted != 1 || res.Failed != 1 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if o, r := e.exists(stuck); !o || !r {
		t.Errorf("a failed delete must keep object and row: object %v row %v", o, r)
	}
	if o, r := e.exists(fine); o || r {
		t.Errorf("the other artifact was not deleted: object %v row %v", o, r)
	}

	res, err = e.sweeper(90, "p-hos").Run(bg)
	if err != nil || res.Deleted != 1 {
		t.Fatalf("second run = %+v, %v", res, err)
	}
	if o, r := e.exists(stuck); o || r {
		t.Errorf("the retry did not delete it: object %v row %v", o, r)
	}
}

func TestEvidence_AC4_manyBatchesAreSwept(t *testing.T) {
	e := newSweepEnv(t)
	var refs []common.ArtifactRef
	for i := 0; i < 7; i++ {
		refs = append(refs, e.saveAt(t, hosRun, "f"+string(rune('a'+i))+".log", 100))
	}
	e.idx.Reference(refs[3].Key)
	s := e.sweeper(90, "p-hos")
	s.BatchSize = 2
	res, err := s.Run(bg)
	if err != nil || res.Deleted != 6 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if e.idx.Len() != 1 {
		t.Errorf("%d rows left, want only the referenced one", e.idx.Len())
	}
}

func TestEvidence_AC4_listFailureAndCancellationAreReported(t *testing.T) {
	e := newSweepEnv(t)
	boom := errors.New("no projects")
	s := e.sweeper(90)
	s.Projects = func(context.Context) ([]string, error) { return nil, boom }
	if _, err := s.Run(bg); !errors.Is(err, boom) {
		t.Errorf("Run = %v, want the list error", err)
	}
	ctx, cancel := context.WithCancel(bg)
	cancel()
	s = e.sweeper(90, "p-hos")
	e.saveAt(t, hosRun, "a.log", 300)
	s.Store = canceledStore{e.store}
	if _, err := s.Run(ctx); err == nil {
		t.Error("Run on a canceled context succeeded")
	}
}

type canceledStore struct{ ports.ObjectStore }

func (canceledStore) Delete(context.Context, string) error { return context.Canceled }
