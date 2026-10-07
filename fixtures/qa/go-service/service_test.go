package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @ac AC-1
func TestService_AC1_OrderIsStored(t *testing.T) {
	st := newMemStore()
	svc := &Service{Store: st}
	if err := svc.Handle(context.Background(), map[string]string{"id": "o-1", "item": "pen", "cents": "100"}); err != nil {
		t.Fatal(err)
	}
	o, ok, _ := st.Get(context.Background(), "o-1")
	if !ok || o.Item != "pen" || o.Cents != 100 {
		t.Fatalf("stored order = %+v, found %v", o, ok)
	}
}

// @ac AC-2
func TestService_AC2_TotalIncludesTax(t *testing.T) {
	st := newMemStore()
	svc := &Service{Store: st}
	if err := svc.Handle(context.Background(), map[string]string{"id": "o-2", "item": "book", "cents": "1000"}); err != nil {
		t.Fatal(err)
	}
	o, _, _ := st.Get(context.Background(), "o-2")
	if o.TotalCents != 1080 {
		t.Fatalf("total = %d, want 1080 (1000 plus 8%% tax)", o.TotalCents)
	}
}

// @ac AC-3
func TestHTTP_AC3_HealthzAndLookup(t *testing.T) {
	st := newMemStore()
	_ = st.Save(context.Background(), Order{ID: "o-3", Item: "cup", Cents: 5, TotalCents: 5})
	srv := httptest.NewServer(router(st))
	defer srv.Close()
	for path, want := range map[string]int{"/healthz": 200, "/orders/o-3": 200, "/orders/nope": 404} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", path, res.StatusCode, want)
		}
	}
}

// @ac AC-4
func TestService_AC4_BadMessageIsRejected(t *testing.T) {
	svc := &Service{Store: newMemStore()}
	for _, f := range []map[string]string{{"id": "", "cents": "1"}, {"id": "x", "cents": "abc"}, {"id": "x", "cents": "-5"}} {
		if err := svc.Handle(context.Background(), f); err != ErrBadMessage {
			t.Errorf("Handle(%v) = %v, want ErrBadMessage", f, err)
		}
	}
}

type fakeStream struct {
	batches [][]Message
	acked   []string
	cancel  context.CancelFunc
}

func (f *fakeStream) Read(context.Context) ([]Message, error) {
	if len(f.batches) == 0 {
		f.cancel()
		return nil, nil
	}
	b := f.batches[0]
	f.batches = f.batches[1:]
	return b, nil
}

func (f *fakeStream) Ack(_ context.Context, id string) error {
	f.acked = append(f.acked, id)
	return nil
}

// @ac AC-5
func TestConsumer_AC5_AcknowledgesGoodAndBadMessages(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	st := newMemStore()
	fs := &fakeStream{cancel: cancel, batches: [][]Message{{
		{ID: "1-0", Fields: map[string]string{"id": "o-5", "item": "ink", "cents": "50"}},
		{ID: "2-0", Fields: map[string]string{"id": "", "cents": "x"}},
	}}}
	if err := Consume(ctx, fs, &Service{Store: st}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(fs.acked, ",") != "1-0,2-0" {
		t.Fatalf("acked %v", fs.acked)
	}
	if _, ok, _ := st.Get(context.Background(), "o-5"); !ok {
		t.Fatal("good message was not stored")
	}
}

// TestFlaky_ConsumerBatchOrder fails on its first attempt and passes on the retry when FIXTURE_FLAKY=1.
func TestFlaky_ConsumerBatchOrder(t *testing.T) {
	if os.Getenv("FIXTURE_FLAKY") != "1" {
		t.Skip("set FIXTURE_FLAKY=1 to enable the flaky test")
	}
	marker := filepath.Join(os.TempDir(), "go-service-flaky.marker")
	if _, err := os.Stat(marker); err != nil {
		if werr := os.WriteFile(marker, nil, 0o600); werr != nil {
			t.Fatal(werr)
		}
		t.Fatal("first attempt fails by design; the retry passes")
	}
	_ = os.Remove(marker)
}
