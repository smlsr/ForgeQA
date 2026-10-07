package bitbucket_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func sign(body, secret string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func delivery(event, body, signature string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/hooks/bitbucket", strings.NewReader(body))
	r.Header.Set("X-Event-Key", event)
	if signature != "" {
		r.Header.Set("X-Hub-Signature", signature)
	}
	return r
}

func cloudAdapter(t *testing.T, mod ...func(*bitbucket.Config)) *bitbucket.Cloud {
	t.Helper()
	cfg := cloudConfig()
	for _, m := range mod {
		m(&cfg)
	}
	a, err := bitbucket.NewCloud(spec(t, bitbucket.KindCloud, cfg, connectors.NewHTTPClient(connectors.HTTPOptions{})), secrets())
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func dcAdapter(t *testing.T) *bitbucket.DC {
	t.Helper()
	a, err := bitbucket.NewDC(spec(t, bitbucket.KindDC, dcConfig(), connectors.NewHTTPClient(connectors.HTTPOptions{})), secrets())
	if err != nil {
		t.Fatal(err)
	}
	return a
}

const cloudPRUpdated = `{"actor":{"display_name":"Ada Lovelace"},"repository":{"full_name":"hos/demo"},
"pullrequest":{"id":12,"title":"Add login","description":"","source":{"branch":{"name":"feature/HOS-7-login"},"commit":{"hash":"` + sha3 + `"}},"destination":{"branch":{"name":"main"}}}}`

const dcPRUpdated = `{"eventKey":"pr:from_ref_updated","actor":{"displayName":"Ada Lovelace"},"repository":{"slug":"demo","project":{"key":"HOS"}},
"pullRequest":{"id":12,"title":"Add login","description":"","fromRef":{"displayId":"feature/HOS-7-login","latestCommit":"` + sha3 + `"},"toRef":{"displayId":"main"}}}`

func TestBitbucket_AC3_CloudBadSignatureIsRejectedBeforeParsing(t *testing.T) {
	a := cloudAdapter(t)
	cases := map[string]string{
		"wrong secret":  sign(cloudPRUpdated, "another-secret-entirely"),
		"tampered body": sign(cloudPRUpdated+" ", webhookSecret),
		"not hex":       "sha256=zz",
		"no prefix":     strings.TrimPrefix(sign(cloudPRUpdated, webhookSecret), "sha256="),
		"sha1 prefix":   "sha1=" + strings.TrimPrefix(sign(cloudPRUpdated, webhookSecret), "sha256="),
		"missing":       "",
	}
	for name, sig := range cases {
		ev, err := a.VerifyWebhook(ctx(), delivery("pullrequest:updated", cloudPRUpdated, sig))
		if !errors.Is(err, bitbucket.ErrBadSignature) {
			t.Errorf("%s: err = %v, want ErrBadSignature", name, err)
		}
		if ev != (bitbucket.Event{}) {
			t.Errorf("%s: event %+v was returned for a bad signature", name, ev)
		}
	}
	// A body that is not JSON must still report the signature: nothing is parsed first.
	_, err := a.VerifyWebhook(ctx(), delivery("pullrequest:updated", "{not json", "sha256=00"))
	if !errors.Is(err, bitbucket.ErrBadSignature) {
		t.Errorf("unparsable body with a bad signature = %v, want ErrBadSignature", err)
	}
	if _, err := a.WebhookVerify(ctx(), delivery("pullrequest:updated", cloudPRUpdated, "sha256=00")); !errors.Is(err, bitbucket.ErrBadSignature) {
		t.Errorf("port WebhookVerify = %v, want ErrBadSignature", err)
	}
}

func TestBitbucket_AC3_CloudValidSignatureReturnsThePRUpdatedEvent(t *testing.T) {
	a := cloudAdapter(t)
	ev, err := a.VerifyWebhook(ctx(), delivery("pullrequest:updated", cloudPRUpdated, sign(cloudPRUpdated, webhookSecret)))
	if err != nil {
		t.Fatal(err)
	}
	want := bitbucket.Event{
		Kind: "pr_updated", Repo: "hos/demo", PRID: "12", HeadSHA: sha3, Branch: featureBranch, Base: "main",
		Title: "Add login", TicketKey: "HOS-7", Actor: "Ada Lovelace",
	}
	if ev != want {
		t.Errorf("event = %+v, want %+v", ev, want)
	}
	port, err := a.WebhookVerify(ctx(), delivery("pullrequest:updated", cloudPRUpdated, sign(cloudPRUpdated, webhookSecret)))
	if err != nil || port != (common.ScmEvent{Kind: "pr_updated", Repo: "hos/demo", PRID: "12", Ref: featureBranch, SHA: sha3, Actor: "Ada Lovelace"}) {
		t.Errorf("port event = %+v, %v", port, err)
	}
}

func TestBitbucket_AC3_DCSignatureAndEvent(t *testing.T) {
	a := dcAdapter(t)
	if _, err := a.VerifyWebhook(ctx(), delivery("pr:from_ref_updated", dcPRUpdated, sign(dcPRUpdated, "another-secret-entirely"))); !errors.Is(err, bitbucket.ErrBadSignature) {
		t.Errorf("bad signature = %v, want ErrBadSignature", err)
	}
	ev, err := a.VerifyWebhook(ctx(), delivery("pr:from_ref_updated", dcPRUpdated, sign(dcPRUpdated, webhookSecret)))
	if err != nil {
		t.Fatal(err)
	}
	want := bitbucket.Event{
		Kind: "pr_updated", Repo: "HOS/demo", PRID: "12", HeadSHA: sha3, Branch: featureBranch, Base: "main",
		Title: "Add login", TicketKey: "HOS-7", Actor: "Ada Lovelace",
	}
	if ev != want {
		t.Errorf("event = %+v, want %+v", ev, want)
	}
	// The event key can come from the body when the header is absent.
	r := delivery("", dcPRUpdated, sign(dcPRUpdated, webhookSecret))
	if ev, err := a.VerifyWebhook(ctx(), r); err != nil || ev.Kind != "pr_updated" {
		t.Errorf("event key from body = %+v, %v", ev, err)
	}
}

func TestBitbucket_AC3_EventKindsAndCommands(t *testing.T) {
	cloud := cloudAdapter(t)
	dc := dcAdapter(t)
	prCloud := func(extra string) string {
		return `{"repository":{"full_name":"hos/demo"},"actor":{"nickname":"ada"},"pullrequest":{"id":12,"title":"HOS-7 login","source":{"branch":{"name":"b"},"commit":{"hash":"` + sha3 + `"}},"destination":{"branch":{"name":"main"}}}` + extra + `}`
	}
	prDC := func(key, extra string) string {
		return `{"eventKey":"` + key + `","actor":{"name":"ada"},"repository":{"slug":"demo","project":{"key":"HOS"}},"pullRequest":{"id":12,"title":"HOS-7 login","fromRef":{"displayId":"b","latestCommit":"` + sha3 + `"},"toRef":{"displayId":"main"}}` + extra + `}`
	}
	type tc struct {
		name, key, body string
		cloud           bool
		want            bitbucket.Event
		err             error
	}
	cases := []tc{
		{name: "cloud created", cloud: true, key: "pullrequest:created", body: prCloud(""), want: bitbucket.Event{Kind: "pr_opened", PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "hos/demo", Actor: "ada"}},
		{name: "cloud fulfilled", cloud: true, key: "pullrequest:fulfilled", body: prCloud(""), want: bitbucket.Event{Kind: "pr_closed", Merged: true, PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "hos/demo", Actor: "ada"}},
		{name: "cloud rejected", cloud: true, key: "pullrequest:rejected", body: prCloud(""), want: bitbucket.Event{Kind: "pr_closed", PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "hos/demo", Actor: "ada"}},
		{name: "cloud command", cloud: true, key: "pullrequest:comment_created", body: prCloud(`,"comment":{"content":{"raw":"/forge-qa rerun --pass 2"}}`), want: bitbucket.Event{Kind: "comment", Command: "rerun --pass 2", PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "hos/demo", Actor: "ada"}},
		{name: "cloud bare command", cloud: true, key: "pullrequest:comment_created", body: prCloud(`,"comment":{"content":{"raw":"  /forge-qa  "}}`), want: bitbucket.Event{Kind: "comment", PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "hos/demo", Actor: "ada"}},
		{name: "cloud chat is ignored", cloud: true, key: "pullrequest:comment_created", body: prCloud(`,"comment":{"content":{"raw":"looks good"}}`), err: bitbucket.ErrEventIgnored},
		{name: "cloud look-alike command is ignored", cloud: true, key: "pullrequest:comment_created", body: prCloud(`,"comment":{"content":{"raw":"/forge-qabert"}}`), err: bitbucket.ErrEventIgnored},
		{name: "cloud forge-qa own comment is ignored", cloud: true, key: "pullrequest:comment_created", body: prCloud(`,"comment":{"content":{"raw":"<!-- qa:verdict -->\nverdict"}}`), err: bitbucket.ErrEventIgnored},
		{name: "cloud push", cloud: true, key: "repo:push", body: `{"repository":{"full_name":"hos/demo"},"push":{"changes":[{"new":{"type":"tag","name":"v1","target":{"hash":"x"}}},{"new":{"type":"branch","name":"feature/HOS-9-x","target":{"hash":"` + sha2 + `"}}}]}}`, want: bitbucket.Event{Kind: "push", Repo: "hos/demo", Branch: "feature/HOS-9-x", HeadSHA: sha2, TicketKey: "HOS-9"}},
		{name: "cloud branch deleted", cloud: true, key: "repo:push", body: `{"push":{"changes":[{"new":null}]}}`, err: bitbucket.ErrEventIgnored},
		{name: "cloud other event", cloud: true, key: "repo:fork", body: `{}`, err: bitbucket.ErrEventIgnored},
		{name: "cloud pr event without pr", cloud: true, key: "pullrequest:created", body: `{}`, err: ports.ErrInvalid},
		{name: "cloud body is not json", cloud: true, key: "pullrequest:created", body: `{`, err: ports.ErrInvalid},
		{name: "dc opened", key: "pr:opened", body: prDC("pr:opened", ""), want: bitbucket.Event{Kind: "pr_opened", PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "HOS/demo", Actor: "ada"}},
		{name: "dc merged", key: "pr:merged", body: prDC("pr:merged", ""), want: bitbucket.Event{Kind: "pr_closed", Merged: true, PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "HOS/demo", Actor: "ada"}},
		{name: "dc declined", key: "pr:declined", body: prDC("pr:declined", ""), want: bitbucket.Event{Kind: "pr_closed", PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "HOS/demo", Actor: "ada"}},
		{name: "dc command", key: "pr:comment:added", body: prDC("pr:comment:added", `,"comment":{"text":"/forge-qa rerun"}`), want: bitbucket.Event{Kind: "comment", Command: "rerun", PRID: "12", Branch: "b", HeadSHA: sha3, Base: "main", Title: "HOS-7 login", TicketKey: "HOS-7", Repo: "HOS/demo", Actor: "ada"}},
		{name: "dc chat is ignored", key: "pr:comment:added", body: prDC("pr:comment:added", `,"comment":{"text":"thanks"}`), err: bitbucket.ErrEventIgnored},
		{name: "dc push", key: "repo:refs_changed", body: `{"repository":{"slug":"demo","project":{"key":"HOS"}},"changes":[{"type":"UPDATE","ref":{"displayId":"feature/HOS-9-x","type":"BRANCH"},"toHash":"` + sha2 + `"}]}`, want: bitbucket.Event{Kind: "push", Repo: "HOS/demo", Branch: "feature/HOS-9-x", HeadSHA: sha2, TicketKey: "HOS-9"}},
		{name: "dc branch deleted", key: "repo:refs_changed", body: `{"changes":[{"type":"DELETE","ref":{"displayId":"x","type":"BRANCH"}}]}`, err: bitbucket.ErrEventIgnored},
		{name: "dc other event", key: "repo:comment:added", body: `{}`, err: bitbucket.ErrEventIgnored},
	}
	for _, c := range cases {
		var a bitbucket.Adapter = dc
		if c.cloud {
			a = cloud
		}
		ev, err := a.VerifyWebhook(ctx(), delivery(c.key, c.body, sign(c.body, webhookSecret)))
		if c.err != nil {
			if !errors.Is(err, c.err) {
				t.Errorf("%s: err = %v, want %v", c.name, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if ev != c.want {
			t.Errorf("%s: event = %+v, want %+v", c.name, ev, c.want)
		}
	}
}

func TestBitbucket_AC3_WithoutAWebhookSecretNothingIsAccepted(t *testing.T) {
	a := cloudAdapter(t, func(c *bitbucket.Config) { c.WebhookSecretRef = "" })
	if _, err := a.VerifyWebhook(ctx(), delivery("pullrequest:updated", cloudPRUpdated, sign(cloudPRUpdated, ""))); !errors.Is(err, bitbucket.ErrWebhookNotConfigured) {
		t.Errorf("no secret ref = %v, want ErrWebhookNotConfigured", err)
	}
	unknown := cloudAdapter(t, func(c *bitbucket.Config) { c.WebhookSecretRef = "env:NOT_SET" })
	if _, err := unknown.VerifyWebhook(ctx(), delivery("pullrequest:updated", cloudPRUpdated, sign(cloudPRUpdated, ""))); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unresolvable ref = %v, want ErrNotFound", err)
	}
	empty := cloudAdapter(t)
	if _, err := empty.VerifyWebhook(ctx(), nil); !errors.Is(err, bitbucket.ErrBadSignature) {
		t.Errorf("nil request = %v, want ErrBadSignature", err)
	}
}
