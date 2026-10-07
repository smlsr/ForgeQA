package connectors_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestConnectors_AC1_ForProjectResolvesSecretsOncePerCall(t *testing.T) {
	e := newEnv(t,
		row("c-trk", connectors.KindMockTracker, "store:trk", map[string]any{}),
		row("c-scm", connectors.KindMockScm, "store:scm", map[string]any{}),
	)
	e.vault.Set("store:trk", "trk-secret-value").Set("store:scm", "scm-secret-value")

	res, err := e.reg.ForProject(e.ctx, projectHOS)
	if err != nil {
		t.Fatalf("ForProject: %v", err)
	}
	if res.Tracker != ports.Tracker(e.tracker) {
		t.Errorf("Tracker = %T, want the mock tracker row", res.Tracker)
	}
	if res.Scm != ports.Scm(e.scm) {
		t.Errorf("Scm = %T, want the mock scm row", res.Scm)
	}
	if len(res.Skipped) != 0 {
		t.Errorf("Skipped = %+v, want none", res.Skipped)
	}
	resolves := e.vault.CallsTo("Resolve")
	if len(resolves) != 2 {
		t.Fatalf("Resolve calls = %d, want 2 (one per secret ref)", len(resolves))
	}
	seen := map[string]int{}
	for _, c := range resolves {
		seen[c.Args[0]]++
	}
	if seen["store:trk"] != 1 || seen["store:scm"] != 1 {
		t.Errorf("Resolve per ref = %v, want each once", seen)
	}

	if _, err := e.reg.ForProject(e.ctx, projectHOS); err != nil {
		t.Fatalf("second ForProject: %v", err)
	}
	if n := len(e.vault.CallsTo("Resolve")); n != 4 {
		t.Errorf("Resolve calls after a second ForProject = %d, want 4: a plaintext cache would keep it at 2", n)
	}
}

func TestConnectors_AC1_FactoryGetsTheSecretAndItNeverPrints(t *testing.T) {
	e := newEnv(t, row("c-1", "capture", "store:k", map[string]any{"x": 1}))
	e.vault.Set("store:k", "plain-value-9876")
	var got connectors.Spec
	e.reg.Register(connectors.Registration{Kind: "capture", Tracker: func(_ context.Context, s connectors.Spec) (connectors.TrackerAdapter, error) {
		got = s
		return e.tracker, nil
	}})
	if _, err := e.reg.ForProject(e.ctx, projectHOS); err != nil {
		t.Fatal(err)
	}
	if got.Secret.Reveal() != "plain-value-9876" {
		t.Errorf("factory secret = %q, want the resolved value", got.Secret.Reveal())
	}
	for _, shown := range []string{fmt.Sprint(got.Secret), fmt.Sprintf("%+v", got), fmt.Sprintf("%#v", got.Secret)} {
		if strings.Contains(shown, "plain-value-9876") {
			t.Errorf("secret leaked through formatting: %s", shown)
		}
	}
	if got.ID != "c-1" || got.ProjectID != projectHOS || got.Kind != "capture" || got.HTTP == nil {
		t.Errorf("spec = %+v", got)
	}
	if strings.Contains(e.logLines(), "plain-value-9876") {
		t.Error("log carries the secret")
	}
}

func TestConnectors_AC2_NoTrackerGivesLoggingNoopThatRecordsUpsertComment(t *testing.T) {
	e := newEnv(t, row("c-scm", connectors.KindMockScm, "", map[string]any{}))
	res, err := e.reg.ForProject(e.ctx, projectHOS)
	if err != nil {
		t.Fatal(err)
	}
	noop, ok := res.Tracker.(*connectors.LoggingNoopTracker)
	if !ok {
		t.Fatalf("Tracker = %T, want *LoggingNoopTracker", res.Tracker)
	}
	id, err := noop.UpsertComment(e.ctx, "FQA-1", "qa:gate", "the body")
	if err != nil || id == "" {
		t.Fatalf("UpsertComment = %q, %v", id, err)
	}
	sum := sha256.Sum256([]byte("the body"))
	want := connectors.WouldWrite{Method: "UpsertComment", Key: "FQA-1", Marker: "qa:gate", BodySHA: hex.EncodeToString(sum[:])}
	sink, ok := e.reg.Sink().(*connectors.MemorySink)
	if !ok {
		t.Fatalf("Sink = %T", e.reg.Sink())
	}
	if got := sink.Entries(); len(got) != 1 || got[0] != want {
		t.Errorf("sink = %+v, want [%+v]", got, want)
	}
	if !strings.Contains(e.logLines(), "connector_noop_would_write") || strings.Contains(e.logLines(), "the body") {
		t.Errorf("log must announce the would-write and omit the body: %s", e.logLines())
	}
	if res.Scm != ports.Scm(e.scm) {
		t.Error("the scm row must still resolve")
	}
}

func TestConnectors_AC2_NoRowsAtAll(t *testing.T) {
	e := newEnv(t)
	res, err := e.reg.ForProject(e.ctx, projectHOS)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.Tracker.(*connectors.LoggingNoopTracker); !ok || res.Scm != nil || len(res.Others) != 0 {
		t.Errorf("res = %+v, want noop tracker, no scm, no others", res)
	}
}

func TestConnectors_AC3_InvalidConfigIsSkippedAndProbeReportsTheMessage(t *testing.T) {
	e := newEnv(t, row("c-bad", string(common.ConnectorJiraCloud), "store:jira", map[string]any{"email": "a@b.test"}))
	e.vault.Set("store:jira", "jira-token-xyz")
	called := false
	e.reg.Register(connectors.Registration{Kind: string(common.ConnectorJiraCloud), Tracker: func(context.Context, connectors.Spec) (connectors.TrackerAdapter, error) {
		called = true
		return e.tracker, nil
	}})

	res, err := e.reg.ForProject(e.ctx, projectHOS)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.Tracker.(*connectors.LoggingNoopTracker); !ok {
		t.Errorf("Tracker = %T, want the no-op when the only tracker row is invalid", res.Tracker)
	}
	if len(res.Skipped) != 1 || res.Skipped[0].ID != "c-bad" || !strings.Contains(res.Skipped[0].Reason, "baseUrl") {
		t.Fatalf("Skipped = %+v, want c-bad naming baseUrl", res.Skipped)
	}
	if called {
		t.Error("factory ran for an invalid config")
	}
	if n := len(e.vault.CallsTo("Resolve")); n != 0 {
		t.Errorf("an invalid config resolved %d secrets, want 0", n)
	}
	logs := e.logLines()
	if !strings.Contains(logs, `"level":"error"`) || !strings.Contains(logs, "connector_skipped") || !strings.Contains(logs, "baseUrl") {
		t.Errorf("want an error log naming baseUrl, got: %s", logs)
	}

	p, err := e.reg.Probe(e.ctx, projectHOS, "c-bad")
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if p.OK || !strings.Contains(p.Detail, "baseUrl") {
		t.Errorf("Probe = %+v, want ok=false with the validation message", p)
	}
	stored, err := e.store.Connector(e.ctx, projectHOS, "c-bad")
	if err != nil {
		t.Fatal(err)
	}
	if stored.LastProbeOK == nil || *stored.LastProbeOK || stored.LastProbeAt == nil || !stored.LastProbeAt.Equal(e.clock.Now()) {
		t.Errorf("stored probe = %v at %v, want false at the clock time", stored.LastProbeOK, stored.LastProbeAt)
	}
}

func TestConnectors_AC5_ProbeStoresSuccessAndAdapterFailure(t *testing.T) {
	e := newEnv(t,
		row("c-trk", connectors.KindMockTracker, "store:trk", map[string]any{}),
		row("c-scm", connectors.KindMockScm, "", map[string]any{}),
	)
	e.vault.Set("store:trk", "trk-secret-value")

	p, err := e.reg.Probe(e.ctx, projectHOS, "c-trk")
	if err != nil || !p.OK {
		t.Fatalf("Probe = %+v, %v", p, err)
	}
	row1, _ := e.store.Connector(e.ctx, projectHOS, "c-trk")
	if row1.LastProbeOK == nil || !*row1.LastProbeOK || row1.LastProbeAt == nil {
		t.Errorf("stored = %v %v, want true with a time", row1.LastProbeOK, row1.LastProbeAt)
	}

	e.scm.FailWith("Probe", errors.New("401 for Bearer abcdef1234567890"))
	p, err = e.reg.Probe(e.ctx, projectHOS, "c-scm")
	if err != nil || p.OK || strings.Contains(p.Detail, "abcdef1234567890") {
		t.Errorf("Probe = %+v, %v: want ok=false and a masked detail", p, err)
	}
	row2, _ := e.store.Connector(e.ctx, projectHOS, "c-scm")
	if row2.LastProbeOK == nil || *row2.LastProbeOK {
		t.Errorf("stored = %v, want false", row2.LastProbeOK)
	}
}

func TestConnectors_AC5_ProbeFailures(t *testing.T) {
	e := newEnv(t,
		row("c-nosecret", connectors.KindMockTracker, "store:missing", map[string]any{}),
		row("c-unreg", "jira_dc", "", map[string]any{"baseUrl": "https://jira.test"}),
		row("c-err", "failing", "", map[string]any{}),
	)
	e.reg.Register(connectors.Registration{Kind: "failing", Scm: func(context.Context, connectors.Spec) (connectors.ScmAdapter, error) {
		return nil, errors.New("boom")
	}})
	for id, want := range map[string]string{
		"c-nosecret": "resolve secret",
		"c-unreg":    "no implementation registered",
		"c-err":      "boom",
	} {
		p, err := e.reg.Probe(e.ctx, projectHOS, id)
		if err != nil || p.OK || !strings.Contains(p.Detail, want) {
			t.Errorf("Probe(%s) = %+v, %v; want ok=false containing %q", id, p, err, want)
		}
	}
	if _, err := e.reg.Probe(e.ctx, projectHOS, "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Probe(unknown) err = %v, want ErrNotFound", err)
	}
	if _, err := e.reg.Probe(e.ctx, "p-other", "c-err"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Probe(other project) err = %v, want ErrNotFound", err)
	}
}

type otherProber struct{ ok bool }

func (o otherProber) Probe(context.Context) (common.ConnectorProbe, error) {
	if !o.ok {
		return common.ConnectorProbe{}, errors.New("slack down")
	}
	return common.ConnectorProbe{OK: true, Detail: "slack ok"}, nil
}

func TestConnectors_AC5_OthersAreConfigOnlyAndProbedByTheirOwner(t *testing.T) {
	e := newEnv(t, row("c-slack", string(common.ConnectorSlack), "store:slack", map[string]any{"channel": "#qa"}))
	e.vault.Set("store:slack", "xoxb-secret")
	ok := true
	e.reg.Register(connectors.Registration{Kind: string(common.ConnectorSlack), Other: func(context.Context, connectors.Spec) (connectors.Prober, error) {
		return otherProber{ok: ok}, nil
	}})
	res, err := e.reg.ForProject(e.ctx, projectHOS)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Others) != 1 || res.Others[0].Kind != "slack" || res.Others[0].Prober == nil {
		t.Fatalf("Others = %+v", res.Others)
	}
	if p, err := e.reg.Probe(e.ctx, projectHOS, "c-slack"); err != nil || !p.OK || p.Detail != "slack ok" {
		t.Errorf("Probe = %+v, %v", p, err)
	}
	ok = false
	if p, err := e.reg.Probe(e.ctx, projectHOS, "c-slack"); err != nil || p.OK || !strings.Contains(p.Detail, "slack down") {
		t.Errorf("failing Probe = %+v, %v", p, err)
	}
}

func TestConnectors_AC5_DisabledRowsAndSecondOfARoleAreSkipped(t *testing.T) {
	off := row("a-off", connectors.KindMockTracker, "", map[string]any{})
	off.Enabled = false
	e := newEnv(t, off,
		row("b-trk", connectors.KindMockTracker, "", map[string]any{}),
		row("c-trk2", connectors.KindMockTracker, "", map[string]any{}),
		row("d-scm", connectors.KindMockScm, "", map[string]any{}),
		row("e-scm2", connectors.KindMockScm, "", map[string]any{}),
		row("f-other-project", connectors.KindMockScm, "", map[string]any{}),
	)
	other := row("g", connectors.KindMockScm, "", map[string]any{})
	other.ProjectID = "p-loom"
	e.store.Put(other)

	res, err := e.reg.ForProject(e.ctx, projectHOS)
	if err != nil {
		t.Fatal(err)
	}
	if res.Tracker != ports.Tracker(e.tracker) || res.Scm != ports.Scm(e.scm) {
		t.Error("the first enabled row of each role must win")
	}
	ids := map[string]bool{}
	for _, s := range res.Skipped {
		ids[s.ID] = true
	}
	if !ids["c-trk2"] || !ids["e-scm2"] || !ids["f-other-project"] || ids["a-off"] || ids["g"] || len(ids) != 3 {
		t.Errorf("Skipped ids = %v, want the second tracker and the two extra scm rows only", ids)
	}
}

func TestConnectors_AC5_SecretResolveFailureSkipsTheRow(t *testing.T) {
	e := newEnv(t, row("c-trk", connectors.KindMockTracker, "store:gone", map[string]any{}))
	res, err := e.reg.ForProject(e.ctx, projectHOS)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Reason, "store:gone") {
		t.Errorf("Skipped = %+v", res.Skipped)
	}
	if _, ok := res.Tracker.(*connectors.LoggingNoopTracker); !ok {
		t.Errorf("Tracker = %T, want no-op", res.Tracker)
	}
}

func TestConnectors_AC5_RegisterPanicsOnMisuse(t *testing.T) {
	e := newEnv(t)
	tf := func(context.Context, connectors.Spec) (connectors.TrackerAdapter, error) { return nil, nil }
	sf := func(context.Context, connectors.Spec) (connectors.ScmAdapter, error) { return nil, nil }
	cases := map[string]connectors.Registration{
		"empty kind":    {Tracker: tf},
		"no factory":    {Kind: "x"},
		"two factories": {Kind: "y", Tracker: tf, Scm: sf},
		"duplicate":     {Kind: connectors.KindMockTracker, Tracker: tf},
	}
	for name, reg := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("Register did not panic")
				}
			}()
			e.reg.Register(reg)
		})
	}
	if got := strings.Join(e.reg.Kinds(), ","); got != "mock_scm,mock_tracker" {
		t.Errorf("Kinds = %s", got)
	}
}

func TestConnectors_AC5_RoleOf(t *testing.T) {
	want := map[string]connectors.Role{
		"jira_cloud": connectors.RoleTracker, "jira_dc": connectors.RoleTracker, "jira_rovo_mcp": connectors.RoleTracker,
		"bitbucket": connectors.RoleScm, "bitbucket_dc": connectors.RoleScm, "github": connectors.RoleScm, "gitlab": connectors.RoleScm, "local_fs": connectors.RoleScm,
		"object_store": connectors.RoleOther, "model_router": connectors.RoleOther, "otel": connectors.RoleOther, "slack": connectors.RoleOther, "teams": connectors.RoleOther,
		connectors.KindMockTracker: connectors.RoleTracker, connectors.KindMockScm: connectors.RoleScm, "unknown": connectors.RoleOther,
	}
	for kind, role := range want {
		if got := connectors.RoleOf(kind); got != role {
			t.Errorf("RoleOf(%s) = %s, want %s", kind, got, role)
		}
	}
	for _, k := range (common.ConnectorKind("")).Values() {
		if _, ok := want[string(k)]; !ok {
			t.Errorf("kind %s has no role in this test: classify it", k)
		}
	}
}
