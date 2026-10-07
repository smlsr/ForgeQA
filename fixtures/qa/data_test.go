package qafixtures

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

type sample struct {
	ID      string   `json:"id"`
	AC      string   `json:"ac"`
	Verdict string   `json:"verdict"`
	Reasons []string `json:"reasons"`
}

func TestFixtures_AC5_ACSamplesAreFifteenGoodAndFifteenBad(t *testing.T) {
	var doc struct{ Samples []sample }
	if err := json.Unmarshal([]byte(read(t, "fixtures/data/tickets/ac-samples.json")), &doc); err != nil {
		t.Fatal(err)
	}
	gwt := regexp.MustCompile(`(?i)^Given .+ when .+ then .+$`)
	counts := map[string]int{}
	for _, s := range doc.Samples {
		counts[s.Verdict]++
		if s.Verdict == "good" && !gwt.MatchString(s.AC) {
			t.Errorf("%s is marked good but is not Given/When/Then: %s", s.ID, s.AC)
		}
		if s.Verdict == "bad" && len(s.Reasons) == 0 {
			t.Errorf("%s is bad without a reason", s.ID)
		}
	}
	if len(doc.Samples) != 30 || counts["good"] != 15 || counts["bad"] != 15 {
		t.Errorf("samples = %d (%v), want 30 with 15 good and 15 bad", len(doc.Samples), counts)
	}
}

func TestFixtures_AC5_WebhookSignaturesMatchTheirValidity(t *testing.T) {
	for _, path := range glob(t, "fixtures/data/events/*.json") {
		var ev struct {
			Source         string            `json:"source"`
			SignatureValid bool              `json:"signatureValid"`
			SigningSecret  string            `json:"signingSecret"`
			Headers        map[string]string `json:"headers"`
			Payload        map[string]any    `json:"payload"`
		}
		raw := read(t, strings.TrimPrefix(path, root+"/"))
		if err := json.Unmarshal([]byte(raw), &ev); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		var ok bool
		if ev.Source == "gitlab" {
			ok = ev.Headers["X-Gitlab-Token"] == ev.SigningSecret
		} else {
			compact, err := json.Marshal(ev.Payload) // map keys marshal sorted, no spaces
			if err != nil {
				t.Fatal(err)
			}
			mac := hmac.New(sha256.New, []byte(ev.SigningSecret))
			mac.Write(compact)
			want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
			ok = ev.Headers["X-Hub-Signature"] == want || ev.Headers["X-Hub-Signature-256"] == want
		}
		if ok != ev.SignatureValid {
			t.Errorf("%s: signatureValid=%v but the signature check says %v", path, ev.SignatureValid, ok)
		}
	}
}

func TestFixtures_AC5_ProjectConfigsValidateAgainstTheirSchemas(t *testing.T) {
	toJSON := func(rel string) []byte {
		var v any
		if err := yaml.Unmarshal([]byte(read(t, rel)), &v); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		return raw
	}
	for _, name := range systems {
		dir := "fixtures/qa/" + name + "/.forge/qa/"
		if err := jsonschema.Validate("project-config", toJSON(dir+"qa.yaml")); err != nil {
			t.Errorf("%s qa.yaml: %v", name, err)
		}
		if err := jsonschema.Validate("thresholds", toJSON(dir+"thresholds.yaml")); err != nil {
			t.Errorf("%s thresholds.yaml: %v", name, err)
		}
		for _, f := range []string{"areas.yaml", "environments.yaml"} {
			toJSON(dir + f)
		}
	}
}

func TestFixtures_Q8_LoggerServiceSelectsNoBrowserOrVoiceSkill(t *testing.T) {
	var cfg struct {
		Skills struct{ BasePack []string }
	}
	if err := yaml.Unmarshal([]byte(read(t, "fixtures/qa/logger-service/.forge/qa/qa.yaml")), &cfg); err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"playwright-ui", "twoway-voice-e2e", "screen-recording", "axe-a11y"} {
		if contains(cfg.Skills.BasePack, banned) {
			t.Errorf("logger-service must not carry %s", banned)
		}
	}
	for _, f := range glob(t, "fixtures/qa/logger-service/*.go") {
		src := read(t, strings.TrimPrefix(f, root+"/"))
		if strings.Contains(src, "net/http") {
			t.Errorf("%s: the logger service has no HTTP surface", f)
		}
	}
}
