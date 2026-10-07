package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

func TestNotify_AC1_SlackBlockKitCarriesOnlyAllowListedFields(t *testing.T) {
	h := newHarness(t)
	rx := newCapture(t, nil)
	h.subscribe(ChannelSlack, EventRunFinished, "n1", rx.URL)

	if err := h.Send(context.Background(), testProject, EventRunFinished, finishedPayload()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	reqs := rx.all()
	if len(reqs) != 1 {
		t.Fatalf("webhook got %d requests, want 1", len(reqs))
	}
	body := string(reqs[0].Body)
	doc := decode(t, reqs[0].Body)

	blocks, _ := doc["blocks"].([]any)
	if len(blocks) < 3 {
		t.Fatalf("Block Kit blocks = %d, want header, section, actions", len(blocks))
	}
	if first, _ := blocks[0].(map[string]any); first["type"] != "header" {
		t.Errorf("first block = %v, want a header", first["type"])
	}
	for _, want := range []string{"FQA-12", "RISK", "*Pass*\\n2", testConsole + "/qa/runs/01RUN"} {
		if !strings.Contains(body, want) {
			t.Errorf("message lacks %q:\n%s", want, body)
		}
	}
	for _, leak := range []string{"LEAK-", "refund", "QA agent", "projectId"} {
		if strings.Contains(body, leak) {
			t.Errorf("message carries %q, which is not on the allow-list:\n%s", leak, body)
		}
	}
	if h.counters.Value(MetricSent, "channel", ChannelSlack, "event", EventRunFinished) != 1 {
		t.Error("sent counter not incremented")
	}
}

func TestNotify_AC2_TeamsCardRedactsBearerAndEmail(t *testing.T) {
	withPII(t, true)
	h := newHarness(t)
	rx := newCapture(t, nil)
	h.subscribe(ChannelTeams, EventRunKickedBack, "n1", rx.URL)

	payload := map[string]any{
		"runId":     "01RUN",
		"ticketRef": "FQA-12",
		"reason":    "S01 failed: Authorization Bearer abcdef0123456789token for jane.doe@example.com",
		"missing":   []any{"AC list", "contact bob@example.org"},
	}
	if err := h.Send(context.Background(), testProject, EventRunKickedBack, payload); err != nil {
		t.Fatalf("Send: %v", err)
	}
	reqs := rx.all()
	if len(reqs) != 1 {
		t.Fatalf("webhook got %d requests, want 1", len(reqs))
	}
	body := string(reqs[0].Body)
	if !strings.Contains(body, "Bearer ***") {
		t.Errorf("card lacks 'Bearer ***':\n%s", body)
	}
	for _, leak := range []string{"jane.doe@example.com", "bob@example.org", "abcdef0123456789token"} {
		if strings.Contains(body, leak) {
			t.Errorf("card leaks %q:\n%s", leak, body)
		}
	}
	redact.Test_NoLeak(t, body, "jane.doe@example.com", "bob@example.org")
	doc := decode(t, reqs[0].Body)
	att, _ := doc["attachments"].([]any)
	if len(att) != 1 {
		t.Fatalf("attachments = %d, want 1 Adaptive Card", len(att))
	}
	if ct := att[0].(map[string]any)["contentType"]; ct != "application/vnd.microsoft.card.adaptive" {
		t.Errorf("contentType = %v", ct)
	}
}

func TestNotify_AC3_WebhookSignatureAndRetries(t *testing.T) {
	t.Run("signature verifies", func(t *testing.T) {
		h := newHarness(t)
		rx := newCapture(t, nil)
		h.subscribe(ChannelWebhook, EventRunFinished, "n1", rx.URL)
		if err := h.Send(context.Background(), testProject, EventRunFinished, finishedPayload()); err != nil {
			t.Fatal(err)
		}
		reqs := rx.all()
		if len(reqs) != 1 {
			t.Fatalf("requests = %d, want 1", len(reqs))
		}
		sig := reqs[0].Header.Get(SignatureHeader)
		if sig == "" || !VerifySignature(reqs[0].Body, testSecret, sig) {
			t.Fatalf("%s = %q does not verify against the body", SignatureHeader, sig)
		}
		if VerifySignature(append(reqs[0].Body, ' '), testSecret, sig) {
			t.Error("signature verifies a tampered body")
		}
		if got := reqs[0].Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		doc := decode(t, reqs[0].Body)
		if doc["event"] != EventRunFinished || doc["project"] != testProject {
			t.Errorf("envelope = %v", doc)
		}
		data := doc["data"].(map[string]any)
		if data["pass"] != float64(2) || data["ticketRef"] != "FQA-12" || len(data) != 3 {
			t.Errorf("data = %v, want ticketRef, overall, pass only", data)
		}
	})

	t.Run("a 500 is retried three times then logged as failed", func(t *testing.T) {
		h := newHarness(t)
		rx := newCapture(t, func(int) int { return http.StatusInternalServerError })
		h.subscribe(ChannelWebhook, EventRunFinished, "n1", rx.URL)

		if err := h.Send(context.Background(), testProject, EventRunFinished, finishedPayload()); err != nil {
			t.Fatalf("Send must not fail the caller on a delivery failure: %v", err)
		}
		if got := len(rx.all()); got != 4 {
			t.Fatalf("requests = %d, want 1 attempt + 3 retries", got)
		}
		if got := len(h.clock.Sleeps()); got != 3 {
			t.Errorf("backoff sleeps = %d, want 3", got)
		}
		if h.counters.Value(MetricFailed, "channel", ChannelWebhook, "event", EventRunFinished) != 1 {
			t.Error("failed counter not incremented")
		}
		if h.counters.Value(MetricSent, "channel", ChannelWebhook, "event", EventRunFinished) != 0 {
			t.Error("sent counter incremented for a failed delivery")
		}
		if !hasLog(h, "error", "notify_failed") {
			t.Errorf("no notify_failed log line:\n%s", h.logs)
		}
		if strings.Contains(h.logs.String(), rx.URL) {
			t.Error("the webhook URL leaked into the log")
		}
	})

	t.Run("a transient failure that recovers is delivered once", func(t *testing.T) {
		h := newHarness(t)
		rx := newCapture(t, func(n int) int {
			if n < 3 {
				return http.StatusBadGateway
			}
			return http.StatusOK
		})
		h.subscribe(ChannelWebhook, EventRunFinished, "n1", rx.URL)
		if err := h.Send(context.Background(), testProject, EventRunFinished, finishedPayload()); err != nil {
			t.Fatal(err)
		}
		if got := len(rx.all()); got != 3 {
			t.Errorf("requests = %d, want 3", got)
		}
		if h.counters.Value(MetricSent, "channel", ChannelWebhook, "event", EventRunFinished) != 1 ||
			h.counters.Value(MetricFailed, "channel", ChannelWebhook, "event", EventRunFinished) != 0 {
			t.Error("counters after recovery are wrong")
		}
	})

	t.Run("a 4xx is not retried", func(t *testing.T) {
		h := newHarness(t)
		rx := newCapture(t, func(int) int { return http.StatusNotFound })
		h.subscribe(ChannelSlack, EventRunFinished, "n1", rx.URL)
		_ = h.Send(context.Background(), testProject, EventRunFinished, finishedPayload())
		if got := len(rx.all()); got != 1 {
			t.Errorf("requests = %d, want 1", got)
		}
		if h.counters.Value(MetricFailed, "channel", ChannelSlack, "event", EventRunFinished) != 1 {
			t.Error("failed counter not incremented")
		}
	})
}

func TestNotify_AC4_RateLimitDropsThe61stAndSendsOneSummary(t *testing.T) {
	h := newHarness(t)
	rx := newCapture(t, nil)
	h.subscribe(ChannelSlack, EventRunFinished, "n1", rx.URL)
	ctx := context.Background()

	for i := 1; i <= 61; i++ {
		if err := h.Send(ctx, testProject, EventRunFinished, finishedPayload()); err != nil {
			t.Fatalf("Send %d: %v", i, err)
		}
		h.clock.Advance(500 * time.Millisecond) // 61 events in 30.5 s
	}
	if got := len(rx.all()); got != 60 {
		t.Fatalf("delivered = %d, want 60 (the 61st is dropped)", got)
	}
	if !hasLog(h, "warn", "notify_rate_limited") {
		t.Errorf("no notify_rate_limited warning:\n%s", h.logs)
	}
	if h.counters.Value(MetricRateLimited, "project_id", testProject) != 1 {
		t.Error("rate-limited counter not incremented")
	}

	h.clock.Advance(time.Minute)
	if err := h.Send(ctx, testProject, EventRunFinished, finishedPayload()); err != nil {
		t.Fatal(err)
	}
	reqs := rx.all()
	if len(reqs) != 62 {
		t.Fatalf("delivered = %d, want 60 + one summary + the new event", len(reqs))
	}
	summary := string(reqs[60].Body)
	if !strings.Contains(summary, "Notifications dropped") || !strings.Contains(summary, "*Dropped*\\n1") {
		t.Errorf("summary = %s", summary)
	}
	if strings.Contains(string(reqs[61].Body), "Notifications dropped") {
		t.Error("a second summary was sent")
	}

	h.clock.Advance(time.Minute)
	if err := h.Send(ctx, testProject, EventRunFinished, finishedPayload()); err != nil {
		t.Fatal(err)
	}
	if got := len(rx.all()); got != 63 {
		t.Errorf("delivered = %d after the summary, want 63: the summary is sent once", got)
	}
}

func TestNotify_RateLimitIsPerProjectAndFlushSendsTheSummary(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.RateLimit = 2 })
	rx := newCapture(t, nil)
	other := newCapture(t, nil)
	h.subscribe(ChannelSlack, EventRunFinished, "n1", rx.URL)
	h.secrets.Set("store:other", other.URL)
	h.store.Add(Subscription{ID: "n9", ProjectID: "p-loom", Channel: ChannelSlack, Event: EventRunFinished, TargetRef: "store:other"})
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		_ = h.Send(ctx, testProject, EventRunFinished, finishedPayload())
	}
	_ = h.Send(ctx, "p-loom", EventRunFinished, finishedPayload())
	if len(rx.all()) != 2 || len(other.all()) != 1 {
		t.Fatalf("delivered %d and %d; another project must not share the budget", len(rx.all()), len(other.all()))
	}

	h.Flush(ctx)
	if len(rx.all()) != 2 {
		t.Fatal("Flush sent a summary before the window ended")
	}
	h.clock.Advance(time.Minute)
	h.Flush(ctx)
	h.Flush(ctx)
	reqs := rx.all()
	if len(reqs) != 3 || !strings.Contains(string(reqs[2].Body), "*Dropped*\\n3") {
		t.Fatalf("Flush delivered %d requests, want one summary of 3 dropped", len(reqs))
	}
	if len(other.all()) != 1 {
		t.Error("the project that dropped nothing got a summary")
	}
}

func TestNotify_SendValidatesAndIgnoresUnsubscribedEvents(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if err := h.Send(ctx, testProject, "", nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty event = %v, want ErrInvalid", err)
	}
	if err := h.Send(ctx, "", EventRunFinished, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty project = %v, want ErrInvalid", err)
	}
	if err := h.Send(ctx, testProject, EventRunFinished, finishedPayload()); err != nil {
		t.Errorf("no subscription = %v, want nil", err)
	}
	rx := newCapture(t, nil)
	h.store.AddDisabled(Subscription{ID: "off", ProjectID: testProject, Channel: ChannelSlack, Event: EventRunFinished, TargetRef: "store:x"})
	h.subscribe(ChannelSlack, EventQueueEnqueued, "other-event", rx.URL)
	if err := h.Send(ctx, testProject, EventRunFinished, finishedPayload()); err != nil || len(rx.all()) != 0 {
		t.Errorf("disabled or other-event rows were used: %v, %d requests", err, len(rx.all()))
	}
}

func TestNotify_BusTypeNameMatchesTheShortEvent(t *testing.T) {
	h := newHarness(t)
	rx := newCapture(t, nil)
	h.subscribe(ChannelSlack, EventRunFinished, "n1", rx.URL)
	if err := h.HandleBusEvent(context.Background(), "com.forgeqa.run.finished", finishedPayload()); err != nil {
		t.Fatal(err)
	}
	if len(rx.all()) != 1 {
		t.Fatalf("requests = %d, want 1", len(rx.all()))
	}
	if err := h.HandleBusEvent(context.Background(), "com.forgeqa.stage.completed", map[string]any{"runId": "x"}); err != nil {
		t.Errorf("a type that is not a notification = %v, want nil", err)
	}
	if err := h.HandleBusEvent(context.Background(), "com.forgeqa.run.finished", map[string]any{"runId": "x"}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("event without projectId = %v, want ErrInvalid", err)
	}
	if len(rx.all()) != 1 {
		t.Error("an ignored event was delivered")
	}
}

func TestNotify_DefaultRefsAndBrokenRows(t *testing.T) {
	h := newHarness(t)
	rx := newCapture(t, nil)
	h.secrets.Set("store:slack", rx.URL)
	h.store.Add(Subscription{ID: "a", ProjectID: testProject, Channel: ChannelSlack, Event: EventRunFinished})
	h.store.Add(Subscription{ID: "b", ProjectID: testProject, Channel: ChannelWebhook, Event: EventRunFinished})
	h.store.Add(Subscription{ID: "c", ProjectID: testProject, Channel: "pager", Event: EventRunFinished, TargetRef: "store:x"})
	h.store.Add(Subscription{ID: "d", ProjectID: testProject, Channel: ChannelTeams, Event: EventRunFinished, TargetRef: "store:missing"})
	if err := h.Send(context.Background(), testProject, EventRunFinished, finishedPayload()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(rx.all()) != 1 {
		t.Errorf("row without target_ref did not use store:slack: %d requests", len(rx.all()))
	}
	failed := h.counters.Value(MetricFailed, "channel", ChannelWebhook, "event", EventRunFinished) +
		h.counters.Value(MetricFailed, "channel", ChannelTeams, "event", EventRunFinished)
	if failed != 2 {
		t.Errorf("failed deliveries = %d, want 2 (no target_ref; unknown secret)", failed)
	}
	if !hasLog(h, "error", "notify_failed") {
		t.Error("broken rows were not logged")
	}
}

func TestNotify_UnsupportedEventWithASubscriptionIsSkipped(t *testing.T) {
	h := newHarness(t)
	h.store.Add(Subscription{ID: "a", ProjectID: testProject, Channel: ChannelSlack, Event: "run.completed", TargetRef: "store:x"})
	if err := h.Send(context.Background(), testProject, "run.completed", map[string]any{"ticket": "ABC-1"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !hasLog(h, "warn", "notify_unknown_event") {
		t.Error("no notify_unknown_event warning")
	}
}

func TestNotify_TestSendsASampleAndReturnsTheDeliveryError(t *testing.T) {
	h := newHarness(t)
	rx := newCapture(t, nil)
	h.subscribe(ChannelSlack, EventApprovalRequested, "n1", rx.URL)
	if err := h.Test(context.Background(), testProject, "n1"); err != nil {
		t.Fatalf("Test: %v", err)
	}
	reqs := rx.all()
	if len(reqs) != 1 || !strings.Contains(string(reqs[0].Body), "[Test] Approval requested") || !strings.Contains(string(reqs[0].Body), "Sample plan") {
		t.Fatalf("sample message = %v", reqs)
	}

	bad := newCapture(t, func(int) int { return http.StatusForbidden })
	h.subscribe(ChannelTeams, EventRunFinished, "n2", bad.URL)
	if err := h.Test(context.Background(), testProject, "n2"); err == nil {
		t.Error("Test hid a failed delivery")
	}
	if err := h.Test(context.Background(), testProject, "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown id = %v, want ErrNotFound", err)
	}
	if err := h.Test(context.Background(), "p-other", "n1"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("another project's row = %v, want ErrNotFound", err)
	}
	h.store.Add(Subscription{ID: "n3", ProjectID: testProject, Channel: ChannelSlack, Event: "run.completed", TargetRef: "store:x"})
	if err := h.Test(context.Background(), testProject, "n3"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unsupported event = %v, want ErrInvalid", err)
	}
}

func TestNotify_RetryHonoursRetryAfter(t *testing.T) {
	h := newHarness(t)
	rx := newCapture(t, func(n int) int {
		if n == 1 {
			return http.StatusTooManyRequests
		}
		return http.StatusOK
	})
	rx.retryAfter = "7"
	h.subscribe(ChannelSlack, EventRunFinished, "n1", rx.URL)
	if err := h.Send(context.Background(), testProject, EventRunFinished, finishedPayload()); err != nil {
		t.Fatal(err)
	}
	sleeps := h.clock.Sleeps()
	if len(rx.all()) != 2 || len(sleeps) != 1 || sleeps[0] < 7*time.Second {
		t.Errorf("requests = %d, sleeps = %v; want one retry after at least 7s", len(rx.all()), sleeps)
	}
}

func TestNotify_NewRejectsMissingDependenciesAndBrokenTemplates(t *testing.T) {
	if _, err := New(nil, nil, Config{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("New(nil) = %v, want ErrInvalid", err)
	}
	h := newHarness(t)
	_, err := New(h.store, h.secrets, Config{Templates: fakeFS(map[string]string{"run.finished.slack.tmpl": "{{.nope"})})
	if err == nil || !strings.Contains(err.Error(), "parse template") {
		t.Errorf("broken template = %v", err)
	}
	_, err = New(h.store, h.secrets, Config{Templates: fakeFS(map[string]string{"run.finished.slack.tmpl": "{}"})})
	if err == nil || !strings.Contains(err.Error(), "missing template") {
		t.Errorf("incomplete template set = %v", err)
	}
	_, err = New(h.store, h.secrets, Config{Templates: fakeFS(map[string]string{"notatemplate.tmpl": "{}"})})
	if err == nil || !strings.Contains(err.Error(), "is not named") {
		t.Errorf("badly named template = %v", err)
	}
}

func TestNotify_ConfigFromEnv(t *testing.T) {
	env := map[string]string{
		EnvSMTPHost: "smtp.example.test", EnvSMTPPort: "2525", EnvSMTPUserRef: "store:smtp-user",
		EnvSMTPPassRef: "store:smtp-pass", EnvSMTPFrom: "qa@example.test", EnvConsoleBaseURL: "https://qa.example.test",
		EnvSlackWebhookRef: "store:s", EnvTeamsWebhookRef: "store:t", EnvWebhookSecretRef: "store:w",
	}
	c, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if c.SMTPHost != "smtp.example.test" || c.SMTPPort != 2525 || c.SMTPUserRef != "store:smtp-user" ||
		c.SMTPPassRef != "store:smtp-pass" || c.SMTPFrom != "qa@example.test" || c.ConsoleBaseURL != "https://qa.example.test" ||
		c.SlackWebhookRef != "store:s" || c.TeamsWebhookRef != "store:t" || c.WebhookSecretRef != "store:w" {
		t.Errorf("config = %+v", c)
	}
	d := Config{}.withDefaults()
	if d.SMTPPort != 587 || d.SlackWebhookRef != "store:slack" || d.TeamsWebhookRef != "store:teams" ||
		d.MaxRetries != 3 || d.RateLimit != 60 || d.RateWindow != time.Minute || d.ConsoleBaseURL == "" {
		t.Errorf("defaults = %+v", d)
	}
	for _, bad := range []string{"abc", "0", "70000"} {
		if _, err := ConfigFromEnv(func(k string) string {
			if k == EnvSMTPPort {
				return bad
			}
			return ""
		}); err == nil {
			t.Errorf("QA_SMTP_PORT=%q accepted", bad)
		}
	}
}

func TestNotify_SignKnownVector(t *testing.T) {
	// RFC 4231 test case 2.
	got := Sign([]byte("what do ya want for nothing?"), "Jefe")
	if want := "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"; got != want {
		t.Errorf("Sign = %s, want %s", got, want)
	}
}

func TestNotify_ErrorsNeverCarryTheWebhookURL(t *testing.T) {
	h := newHarness(t)
	h.secrets.Set("store:dead", "http://127.0.0.1:1/hooks/secret-path-token")
	h.store.Add(Subscription{ID: "n1", ProjectID: testProject, Channel: ChannelSlack, Event: EventRunFinished, TargetRef: "store:dead"})
	_ = h.Send(context.Background(), testProject, EventRunFinished, finishedPayload())
	if strings.Contains(h.logs.String(), "secret-path-token") || strings.Contains(h.logs.String(), "127.0.0.1:1/hooks") {
		t.Errorf("log leaks the webhook URL:\n%s", h.logs)
	}
	if !hasLog(h, "error", "notify_failed") {
		t.Error("connection failure was not logged")
	}
	if got := fmt.Sprint(len(h.clock.Sleeps())); got != "3" {
		t.Errorf("network error retries = %s, want 3", got)
	}
}
