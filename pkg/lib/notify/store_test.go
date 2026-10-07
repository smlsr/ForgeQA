package notify

import (
	"context"
	"errors"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestNotify_MemoryStoreFiltersByProjectEventAndEnabled(t *testing.T) {
	s := NewMemoryStore()
	s.Add(Subscription{ID: "b", ProjectID: "p1", Channel: ChannelSlack, Event: "com.forgeqa.run.finished"})
	s.Add(Subscription{ID: "a", ProjectID: "p1", Channel: ChannelTeams, Event: "run.finished"})
	s.Add(Subscription{ID: "c", ProjectID: "p2", Channel: ChannelSlack, Event: "run.finished"})
	s.AddDisabled(Subscription{ID: "d", ProjectID: "p1", Channel: ChannelSlack, Event: "run.finished"})
	got, err := s.Subscriptions(context.Background(), "p1", EventRunFinished)
	if err != nil || len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("Subscriptions = %v, %v; want a, b (enabled, p1, id order, bus prefix normalised)", got, err)
	}
	if row, err := s.Get(context.Background(), "p1", "d"); err != nil || row.ID != "d" {
		t.Errorf("Get(disabled) = %v, %v", row, err)
	}
	if _, err := s.Get(context.Background(), "p2", "a"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Get(other project) = %v, want ErrNotFound", err)
	}
}

// scoper runs fn against a gorm handle that builds SQL without a database.
type scoper struct {
	g       *gorm.DB
	project string
	sql     []string
}

func (s *scoper) WithSystem(_ context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	s.project = projectID
	return fn(s.g)
}

type statement struct {
	sql  string
	vars []any
}

// newDryRunScoper returns a Scoper whose queries are built but never run; the
// statements are collected in *got.
func newDryRunScoper(t *testing.T, got *[]statement) *scoper {
	t.Helper()
	g, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x", WithoutReturning: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true, Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	capture := func(tx *gorm.DB) {
		*got = append(*got, statement{sql: tx.Statement.SQL.String(), vars: tx.Statement.Vars})
	}
	if err := g.Callback().Query().After("gorm:query").Register("notify:capture", capture); err != nil {
		t.Fatal(err)
	}
	return &scoper{g: g}
}

func TestNotify_DBStoreReadsEnabledRowsOfTheProjectInsideTheTenantScope(t *testing.T) {
	var stmts []statement
	sc := newDryRunScoper(t, &stmts)
	store := NewDBStore(sc)
	if _, err := store.Subscriptions(context.Background(), "p-hos", EventRunFinished); err != nil {
		t.Fatal(err)
	}
	if sc.project != "p-hos" {
		t.Errorf("WithSystem project = %q, want p-hos", sc.project)
	}
	if len(stmts) != 1 {
		t.Fatalf("statements = %d, want 1", len(stmts))
	}
	q := stmts[0].sql
	for _, want := range []string{"qa_notifications", "project_id = $1", "enabled = $2", "event IN ($3,$4)", "ORDER BY id"} {
		if !strings.Contains(q, want) {
			t.Errorf("SQL lacks %q:\n%s", want, q)
		}
	}
	vars := stmts[0].vars
	if len(vars) != 4 || vars[0] != "p-hos" || vars[1] != true {
		t.Fatalf("vars = %v", vars)
	}
	if ev, _ := vars[2].(string); ev != EventRunFinished {
		t.Errorf("event var = %v", vars[2])
	}
	if ev, _ := vars[3].(string); ev != "com.forgeqa.run.finished" {
		t.Errorf("bus type var = %v", vars[3])
	}
}

func TestNotify_DBStoreGetIsScopedToTheProject(t *testing.T) {
	var stmts []statement
	store := NewDBStore(newDryRunScoper(t, &stmts))
	if _, err := store.Get(context.Background(), "p-hos", "01N"); err != nil {
		t.Fatal(err)
	}
	if len(stmts) != 1 || !strings.Contains(stmts[0].sql, "project_id = $1 AND id = $2") {
		t.Errorf("statements = %+v", stmts)
	}
	if _, err := NewDBStore(failingScoper{gorm.ErrRecordNotFound}).Get(context.Background(), "p-hos", "01N"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing row = %v, want ErrNotFound", err)
	}
}

type failingScoper struct{ err error }

func (f failingScoper) WithSystem(context.Context, string, func(*gorm.DB) error) error { return f.err }

func TestNotify_DBStoreWrapsDatabaseErrors(t *testing.T) {
	boom := errors.New("connection refused")
	store := NewDBStore(failingScoper{boom})
	if _, err := store.Subscriptions(context.Background(), "p", EventRunFinished); !errors.Is(err, boom) {
		t.Errorf("Subscriptions err = %v", err)
	}
	if _, err := store.Get(context.Background(), "p", "n"); !errors.Is(err, boom) {
		t.Errorf("Get err = %v", err)
	}
	h := newHarness(t)
	n, err := New(store, h.secrets, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Send(context.Background(), "p", EventRunFinished, nil); !errors.Is(err, boom) {
		t.Errorf("Send with a failing store = %v, want the store error", err)
	}
}

func TestNotify_FromModelNormalisesTheEvent(t *testing.T) {
	got := fromModel(models.Notification{ID: "1", ProjectID: "p", Channel: "slack", Event: "com.forgeqa.queue.enqueued", TargetRef: "store:x"})
	if got.Event != EventQueueEnqueued || got.ID != "1" || got.TargetRef != "store:x" {
		t.Errorf("fromModel = %+v", got)
	}
}

func TestNotify_AC5_NotifierPassesThePortConformanceSuite(t *testing.T) {
	portstest.NotifierSuite(t, func() ports.Notifier {
		n, err := New(NewMemoryStore(), fakes.NewSecretResolver(), Config{})
		if err != nil {
			t.Fatal(err)
		}
		return n
	})
	portstest.NotifierSuite(t, func() ports.Notifier { return NewFake() })
}

func TestNotify_FakeRecordsTheAllowListedRedactedPayload(t *testing.T) {
	withPII(t, true)
	f := NewFake()
	payload := finishedPayload()
	payload["ticketRef"] = "FQA-1 jane.doe@example.com"
	if err := f.Send(context.Background(), testProject, "com.forgeqa.run.finished", payload); err != nil {
		t.Fatal(err)
	}
	if err := f.Send(context.Background(), testProject, "custom.event", map[string]any{"detail": "Bearer abcdef0123456789"}); err != nil {
		t.Fatal(err)
	}
	if err := f.Send(context.Background(), testProject, "", nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty event = %v", err)
	}
	sent := f.Sent()
	if len(sent) != 2 || sent[0].Event != EventRunFinished || len(sent[0].Payload) != 4 {
		t.Fatalf("sent = %+v", sent)
	}
	if strings.Contains(sent[0].Payload["ticketRef"].(string), "jane.doe@example.com") {
		t.Error("Fake recorded an unredacted email")
	}
	if sent[1].Payload["detail"] != "Bearer ***" {
		t.Errorf("unknown event payload = %v", sent[1].Payload)
	}
}
