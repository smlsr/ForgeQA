package notify

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	notifytemplates "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/notify"
)

var update = flag.Bool("update", false, "rewrite testdata/golden")

// goldenPayload holds every allowed key of every event plus keys that must
// never appear in a message.
func goldenPayload() map[string]any {
	return map[string]any{
		"runId": "01RUN", "ticketRef": "FQA-12", "overall": "RISK", "pass": float64(2),
		"reason": "missing acceptance criteria", "missing": []any{"AC list", "owner"},
		"queueId": "01QUEUE", "slaDueAt": "2026-03-02T09:00:00Z", "state": "accepted", "actor": "user-7",
		"clarificationId": "01CLAR", "questionCount": float64(3),
		"approvalId": "01APPR", "kind": "plan", "subject": "Plan for FQA-12",
		"proposalId": "01PROP", "scoutRunId": "01SCOUT", "proposalCount": float64(4),
		"spentUsdMicros": float64(25000000), "budgetUsdMicros": float64(25000000),
		"dropped": 3, "windowStart": "2026-03-01T09:00:00Z",
		"ticketBody": "LEAK-body", "prompt": "LEAK-prompt", "prRef": "LEAK-pr", "projectId": "LEAK-project",
	}
}

func TestNotify_AC5_GoldenForEveryEventAndChannel(t *testing.T) {
	h := newHarness(t)
	events := append(Events(), eventRateLimited)
	channels := []string{ChannelSlack, ChannelTeams, ChannelWebhook, tmplEmailHTML, tmplEmailText}
	for _, ev := range events {
		for _, ch := range channels {
			t.Run(ev+"."+ch, func(t *testing.T) {
				data := h.render.prepare(ev, testProject, goldenPayload(), "")
				body, err := h.render.render(ev, ch, data)
				if err != nil {
					t.Fatal(err)
				}
				got := body
				if ch == ChannelSlack || ch == ChannelTeams || ch == ChannelWebhook {
					var buf bytes.Buffer
					if err := json.Indent(&buf, body, "", "  "); err != nil {
						t.Fatalf("invalid JSON: %v\n%s", err, body)
					}
					buf.WriteByte('\n')
					got = buf.Bytes()
				}
				if strings.Contains(string(got), "LEAK-") {
					t.Fatalf("a key outside the allow-list reached the message:\n%s", got)
				}
				path := filepath.Join("testdata", "golden", ev+"."+ch+".golden")
				if *update {
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, got, 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("missing golden (run go test ./pkg/lib/notify -run Golden -update): %v", err)
				}
				if !bytes.Equal(want, got) {
					t.Errorf("%s differs from golden\n--- want\n%s\n--- got\n%s", path, want, got)
				}
			})
		}
	}
}

var keyRef = regexp.MustCompile(`\.([A-Za-z][A-Za-z0-9]*)`)

func TestNotify_AC5_TemplatesUseOnlyAllowListedKeys(t *testing.T) {
	meta := map[string]bool{"event": true, "title": true, "project": true, "link": true}
	files, err := notifytemplates.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".tmpl") {
			continue
		}
		event, _, ok := splitTemplateName(f.Name())
		if !ok {
			t.Errorf("template %s is not named <event>.<channel>.tmpl", f.Name())
			continue
		}
		src, err := notifytemplates.FS.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		allow := map[string]bool{}
		for _, k := range allowed[event] {
			allow[k] = true
		}
		for _, action := range regexp.MustCompile(`\{\{[^}]*\}\}`).FindAllString(string(src), -1) {
			for _, m := range keyRef.FindAllStringSubmatch(action, -1) {
				if !meta[m[1]] && !allow[m[1]] {
					t.Errorf("%s uses .%s, which is not on the allow-list of %s", f.Name(), m[1], event)
				}
			}
		}
		seen++
	}
	if want := (len(Events()) + 1) * 5; seen != want {
		t.Errorf("templates = %d, want %d (every event x slack, teams, webhook, email, email-text)", seen, want)
	}
}

func TestNotify_AllowedKeysPerEvent(t *testing.T) {
	for _, ev := range Events() {
		if len(AllowedKeys(busTypePrefix+ev)) == 0 {
			t.Errorf("%s has no allow-list", ev)
		}
	}
	if AllowedKeys("run.completed") != nil || AllowedKeys(eventRateLimited) != nil {
		t.Error("unknown or internal events must have no allow-list")
	}
}
