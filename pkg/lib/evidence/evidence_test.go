package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/objstore"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

var bg = context.Background()

type patternReader struct{ left int64 }

func (p *patternReader) Read(b []byte) (int, error) {
	if p.left <= 0 {
		return 0, io.EOF
	}
	if int64(len(b)) > p.left {
		b = b[:p.left]
	}
	for i := range b {
		b[i] = byte((p.left + int64(i)) * 31)
	}
	p.left -= int64(len(b))
	return len(b), nil
}

func patternDigest(n int64) string {
	h := sha256.New()
	_, _ = io.Copy(h, &patternReader{left: n})
	return hex.EncodeToString(h.Sum(nil))
}

var hosRun = common.Run{ID: "run-1", ProjectID: "p-hos", TicketRef: "HOS-1", Pass: 1}

func newIndex() *MemoryIndex {
	idx := NewMemoryIndex()
	idx.AddProject("p-hos", "t1", 0)
	idx.AddProject("p-loom", "t1", 0)
	idx.AddProject("01PROJ", "t1", 0)
	return idx
}

func fsStore(t *testing.T) *objstore.FS {
	t.Helper()
	s, err := objstore.NewFS(objstore.FSConfig{Root: t.TempDir(), SignKey: []byte("0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEvidence_AC1_saveWritesTheKeyedObjectAndTheIndexRow(t *testing.T) {
	store, idx := fsStore(t), newIndex()
	svc := New(store, idx)
	const size = 2 << 20
	ref, err := svc.Save(bg, hosRun, "junit", "junit.xml", &patternReader{left: size})
	if err != nil {
		t.Fatal(err)
	}
	const key = "qa/t1/p-hos/HOS-1/pass1/junit.xml"
	want := patternDigest(size)
	if ref.Key != key || ref.Kind != "junit" || ref.SHA256 != want || ref.Bytes != size || ref.ID == "" {
		t.Fatalf("ref = %+v", ref)
	}
	info, err := store.Head(bg, key)
	if err != nil || info.Size != size || info.ContentType != "application/xml" {
		t.Errorf("object %s = %+v, %v", key, info, err)
	}
	row, err := idx.Get(bg, ref.ID)
	if err != nil {
		t.Fatalf("no qa_artifacts row: %v", err)
	}
	if row.SHA256 != want || row.Bytes != size || row.Key != key || row.RunID != "run-1" || row.ProjectID != "p-hos" || row.Kind != "junit" {
		t.Errorf("row = %+v", row)
	}
	rc, err := svc.Open(bg, ref)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	h := sha256.New()
	if n, _ := io.Copy(h, rc); n != size || hex.EncodeToString(h.Sum(nil)) != want {
		t.Errorf("Open returned %d bytes with digest %x", n, h.Sum(nil))
	}
}

func TestEvidence_AC1_keysFollowTheScheme(t *testing.T) {
	if got := Key("t1", "p-hos", "HOS-1", 3, "traces/run.zip"); got != "qa/t1/p-hos/HOS-1/pass3/traces/run.zip" {
		t.Errorf("Key = %q", got)
	}
	if got := ManualKey("t1", "p-hos", "HOS-1", 2, "rev1", "ev9", "shot.png"); got != "qa/t1/p-hos/HOS-1/pass2/manual/rev1/ev9/shot.png" {
		t.Errorf("ManualKey = %q", got)
	}
	svc := New(fsStore(t), newIndex())
	ref, err := svc.SaveManual(bg, hosRun, "rev1", "ev9", "shot.png", strings.NewReader("png"))
	if err != nil || ref.Key != "qa/t1/p-hos/HOS-1/pass1/manual/rev1/ev9/shot.png" || ref.Kind != ManualKind {
		t.Errorf("SaveManual = %+v, %v", ref, err)
	}
}

func TestEvidence_AC1_savingTheSameNameAgainReplacesTheObjectAndKeepsOneRow(t *testing.T) {
	store, idx := fsStore(t), newIndex()
	svc := New(store, idx)
	first, err := svc.Save(bg, hosRun, "log", "run.log", strings.NewReader("one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Save(bg, hosRun, "log", "run.log", strings.NewReader("second try"))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || idx.Len() != 1 {
		t.Errorf("second save id %s (first %s), %d rows, want one row", second.ID, first.ID, idx.Len())
	}
	row, _ := idx.Get(bg, first.ID)
	if row.Bytes != 10 || row.SHA256 != second.SHA256 {
		t.Errorf("row not refreshed: %+v", row)
	}
}

func TestEvidence_AC1_inputsAreValidated(t *testing.T) {
	svc := New(fsStore(t), newIndex())
	body := func() io.Reader { return strings.NewReader("x") }
	bad := map[string]func() error{
		"traversal name": func() error { _, err := svc.Save(bg, hosRun, "log", "../x", body()); return err },
		"empty name":     func() error { _, err := svc.Save(bg, hosRun, "log", "", body()); return err },
		"leading slash":  func() error { _, err := svc.Save(bg, hosRun, "log", "/etc/passwd", body()); return err },
		"empty kind":     func() error { _, err := svc.Save(bg, hosRun, " ", "a.log", body()); return err },
		"pass zero": func() error {
			r := hosRun
			r.Pass = 0
			_, err := svc.Save(bg, r, "log", "a.log", body())
			return err
		},
		"ticket with slash": func() error {
			r := hosRun
			r.TicketRef = "a/b"
			_, err := svc.Save(bg, r, "log", "a.log", body())
			return err
		},
		"no run id": func() error {
			r := hosRun
			r.ID = ""
			_, err := svc.Save(bg, r, "log", "a.log", body())
			return err
		},
		"manual filename slash": func() error { _, err := svc.SaveManual(bg, hosRun, "r", "e", "a/b.png", body()); return err },
		"manual review empty":   func() error { _, err := svc.SaveManual(bg, hosRun, "", "e", "a.png", body()); return err },
	}
	for name, call := range bad {
		if err := call(); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	other := hosRun
	other.ProjectID = "p-unknown"
	if _, err := svc.Save(bg, other, "log", "a.log", body()); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown project: err = %v, want ErrNotFound", err)
	}
	if _, err := svc.Open(bg, common.ArtifactRef{Key: "../../etc/passwd"}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Open outside the scheme = %v", err)
	}
	if _, err := svc.Open(bg, common.ArtifactRef{Key: "qa/t1/p-hos/HOS-1/pass1/none.xml"}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Open of a missing object = %v", err)
	}
}

type failingIndex struct {
	*MemoryIndex
	insertErr error
}

func (f failingIndex) Insert(context.Context, Artifact) (Artifact, error) {
	return Artifact{}, f.insertErr
}

func TestEvidence_AC1_aFailedIndexInsertDoesNotLeaveAnOrphanObject(t *testing.T) {
	store := fsStore(t)
	svc := New(store, failingIndex{MemoryIndex: newIndex(), insertErr: errors.New("db down")})
	if _, err := svc.Save(bg, hosRun, "log", "run.log", strings.NewReader("x")); err == nil {
		t.Fatal("Save succeeded without an index row")
	}
	if _, err := store.Head(bg, Key("t1", "p-hos", "HOS-1", 1, "run.log")); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("orphan object left behind: %v", err)
	}
}

type lyingStore struct{ ports.ObjectStore }

func (l lyingStore) Put(ctx context.Context, key string, r io.Reader, size int64, ct string) (common.ObjectInfo, error) {
	info, err := l.ObjectStore.Put(ctx, key, r, size, ct)
	info.SHA256 = strings.Repeat("0", 64)
	return info, err
}

func TestEvidence_AC1_aStoreDigestThatDiffersFromTheStreamIsRefused(t *testing.T) {
	store := fsStore(t)
	svc := New(lyingStore{store}, newIndex())
	if _, err := svc.Save(bg, hosRun, "log", "run.log", strings.NewReader("x")); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Errorf("Save = %v, want a digest error", err)
	}
	if _, err := store.Head(bg, Key("t1", "p-hos", "HOS-1", 1, "run.log")); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("object kept after a digest mismatch: %v", err)
	}
}

func TestEvidence_AC3_aSixtyMiBUploadStreamsInUnderSixteenMiB(t *testing.T) {
	const size = 60 << 20
	svc := New(fsStore(t), newIndex())

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	ref, err := svc.Save(bg, hosRun, "video", "flow.webm", &patternReader{left: size})
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 16<<20 {
		t.Errorf("Save of 60 MiB allocated %d MiB in total, want under 16 MiB", allocated>>20)
	}
	if ref.Bytes != size || ref.SHA256 != patternDigest(size) {
		t.Errorf("ref = %+v, want %d bytes and digest %s", ref, size, patternDigest(size))
	}
}

func TestEvidence_AC5_portsEvidenceConformance(t *testing.T) {
	portstest.EvidenceSuite(t, func() ports.Evidence { return New(fsStore(t), newIndex()) })
}

func TestEvidence_AC5_theFakeAndTheServiceAgreeOnTheKeyScheme(t *testing.T) {
	fake := fakes.NewEvidence()
	fakeRef, err := fake.Save(bg, hosRun, "junit", "junit.xml", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	idx := NewMemoryIndex()
	idx.AddProject("p-hos", fakes.DefaultTenant, 0)
	ref, err := New(fsStore(t), idx).Save(bg, hosRun, "junit", "junit.xml", strings.NewReader("x"))
	if err != nil || ref.Key != fakeRef.Key {
		t.Errorf("service key %q (%v), fake key %q", ref.Key, err, fakeRef.Key)
	}
}

func TestEvidence_AC5_ttlFromEnv(t *testing.T) {
	env := func(v string) func(string) string { return func(string) string { return v } }
	for raw, want := range map[string]int{"": 90, " 30 ": 30, "1": 1} {
		if got, err := TTLDaysFromEnv(env(raw)); err != nil || got != want {
			t.Errorf("TTLDaysFromEnv(%q) = %d, %v, want %d", raw, got, err, want)
		}
	}
	for _, raw := range []string{"0", "-3", "abc", "1.5"} {
		if _, err := TTLDaysFromEnv(env(raw)); err == nil {
			t.Errorf("TTLDaysFromEnv(%q) accepted", raw)
		}
	}
}

func TestEvidence_AC1_theRowCarriesTheInjectedClockAndId(t *testing.T) {
	idx := newIndex()
	svc := New(fsStore(t), idx)
	now := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
	svc.Now = func() time.Time { return now }
	svc.NewID = func() string { return "A1" }
	ref, err := svc.Save(bg, hosRun, "log", "run.log", strings.NewReader("body"))
	if err != nil || ref.ID != "A1" {
		t.Fatalf("Save = %+v, %v", ref, err)
	}
	if row, _ := idx.Get(bg, "A1"); !row.CreatedAt.Equal(now) {
		t.Errorf("CreatedAt = %v, want %v", row.CreatedAt, now)
	}
}
