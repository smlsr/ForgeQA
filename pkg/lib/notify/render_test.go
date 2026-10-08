package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestNotify_DisplayFormatsValuesForPeople(t *testing.T) {
	long := strings.Repeat("x", 400)
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"nil", nil, "-"},
		{"empty", "", "-"},
		{"string", "RISK", "RISK"},
		{"whole float", float64(3), "3"},
		{"fraction", 2.5, "2.5"},
		{"int", 7, "7"},
		{"json number", json.Number("12"), "12"},
		{"list", []any{"a", "", "b"}, "a, b"},
		{"string list", []string{"a", "b"}, "a, b"},
		{"line breaks", "one\n\ntwo\tthree", "one two three"},
		{"long text is cut", long, strings.Repeat("x", 300) + "…"},
	}
	for _, c := range cases {
		if got := display(c.in); got != c.want {
			t.Errorf("%s: display = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestNotify_USDFormatsMicros(t *testing.T) {
	cases := map[string]struct {
		in   any
		want string
	}{
		"int":     {25000000, "$25.00"},
		"int64":   {int64(1500000), "$1.50"},
		"float":   {float64(250000), "$0.25"},
		"number":  {json.Number("3000000"), "$3.00"},
		"string":  {"4000000", "$4.00"},
		"bad":     {"many", "-"},
		"badnum":  {json.Number("x"), "-"},
		"missing": {nil, "-"},
	}
	for name, c := range cases {
		if got := usd(c.in); got != c.want {
			t.Errorf("%s: usd = %q, want %q", name, got, c.want)
		}
	}
}

func TestNotify_SlackEscapeAndJSONValue(t *testing.T) {
	if got := slackEscape("<!channel> & <@U1>"); got != "&lt;!channel&gt; &amp; &lt;@U1&gt;" {
		t.Errorf("slackEscape = %q", got)
	}
	got, err := jsonValue("a<b>&\"c\"\n")
	if err != nil || got != `"a<b>&\"c\"\n"` {
		t.Errorf("jsonValue = %s, %v", got, err)
	}
	if _, err := jsonValue(make(chan int)); err == nil {
		t.Error("jsonValue accepted a channel")
	}
}

func TestNotify_SlackMentionsInPayloadAreDefused(t *testing.T) {
	h := newHarness(t)
	rx := newCapture(t, nil)
	h.subscribe(ChannelSlack, EventRunKickedBack, "n1", rx.URL)
	payload := map[string]any{"runId": "r", "ticketRef": "<!channel> FQA-1", "reason": "x", "missing": []any{}}
	if err := h.Send(context.Background(), testProject, EventRunKickedBack, payload); err != nil {
		t.Fatal(err)
	}
	body := string(rx.all()[0].Body)
	if strings.Contains(body, "<!channel>") || !strings.Contains(body, "&lt;!channel&gt;") {
		t.Errorf("mention not escaped:\n%s", body)
	}
}

func TestNotify_RedactionAppliesToEveryChannel(t *testing.T) {
	withPII(t, true)
	h := newHarness(t)
	payload := map[string]any{
		"runId": "r", "ticketRef": "FQA-1 jane.doe@example.com",
		"reason":  "Bearer abcdef0123456789xyz and card 4111 1111 1111 1111",
		"missing": []any{"token=secret-value-123", "bob@example.org"},
		"token":   "fake-token-value-not-allowed",
	}
	data := h.render.prepare(EventRunKickedBack, testProject, payload, "")
	for _, ch := range []string{ChannelSlack, ChannelTeams, ChannelWebhook, tmplEmailHTML, tmplEmailText} {
		body, err := h.render.render(EventRunKickedBack, ch, data)
		if err != nil {
			t.Fatalf("%s: %v", ch, err)
		}
		s := string(body)
		for _, leak := range []string{"jane.doe@example.com", "bob@example.org", "abcdef0123456789xyz", "4111 1111 1111 1111", "fake-token-value-not-allowed"} {
			if strings.Contains(s, leak) {
				t.Errorf("%s leaks %q:\n%s", ch, leak, s)
			}
		}
	}
}

func TestNotify_RenderReportsAnUnknownTemplateAndInvalidJSON(t *testing.T) {
	h := newHarness(t)
	if _, err := h.render.render("run.completed", ChannelSlack, nil); err == nil {
		t.Error("render of an unknown event succeeded")
	}
	r, err := newRenderer(fakeFS(completeTemplates(`{"a":`)), testConsole)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.render(EventRunFinished, ChannelSlack, map[string]any{}); err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Errorf("invalid JSON template = %v", err)
	}
	r, err = newRenderer(fakeFS(completeTemplates(`{{.prRef}}`)), testConsole)
	if err != nil {
		t.Fatal(err)
	}
	data := r.prepare(EventRunFinished, testProject, finishedPayload(), "")
	if _, err := r.render(EventRunFinished, ChannelSlack, data); err == nil {
		t.Error("a template that names a key outside the allow-list rendered")
	}
}

// completeTemplates returns a template set where every file is body.
func completeTemplates(body string) map[string]string {
	files := map[string]string{}
	for ev := range allowed {
		for _, ch := range []string{ChannelSlack, ChannelTeams, ChannelWebhook, tmplEmailHTML, tmplEmailText} {
			files[ev+"."+ch+".tmpl"] = body
		}
	}
	return files
}

func TestNotify_LinksPointAtTheConsole(t *testing.T) {
	h := newHarness(t)
	cases := map[string]string{
		EventRunFinished:            testConsole + "/qa/runs/01RUN",
		EventBudgetStop:             testConsole + "/qa/runs/01RUN",
		EventQueueSLABreached:       testConsole + "/qa/queue/manual",
		EventClarificationRequested: testConsole + "/qa/clarifications",
		EventApprovalRequested:      testConsole + "/qa/approvals",
		EventStrategyProposed:       testConsole + "/qa/strategies",
		EventScoutFinished:          testConsole + "/qa/scout",
		eventRateLimited:            testConsole + "/qa/config",
	}
	for ev, want := range cases {
		data := h.render.prepare(ev, testProject, map[string]any{"runId": "01RUN"}, "")
		if data["link"] != want {
			t.Errorf("%s link = %v, want %s", ev, data["link"], want)
		}
	}
	if data := h.render.prepare(EventRunFinished, testProject, map[string]any{}, ""); data["link"] != testConsole+"/qa/queue" {
		t.Errorf("run event without runId links to %v", data["link"])
	}
	if data := h.render.prepare(EventRunFinished, testProject, map[string]any{"runId": "a/b c"}, ""); data["link"] != testConsole+"/qa/runs/a%2Fb%20c" {
		t.Errorf("run id not escaped: %v", data["link"])
	}
}
