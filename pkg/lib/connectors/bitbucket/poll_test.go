package bitbucket_test

import (
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
)

func checkPoll(t *testing.T, name string, poll func(time.Time) (bitbucket.PollResult, error)) {
	t.Helper()
	latest := time.Date(2026, 10, 7, 8, 0, 0, 0, time.UTC)

	first, err := poll(time.Time{})
	if err != nil {
		t.Fatalf("%s first poll: %v", name, err)
	}
	if len(first.Events) != 3 {
		t.Fatalf("%s first poll events = %+v, want the three open pull requests", name, first.Events)
	}
	for i, id := range []string{"12", "14", "15"} {
		if first.Events[i].PRID != id || first.Events[i].Kind != "pr_opened" {
			t.Errorf("%s first poll event %d = %+v, want pr_opened #%s", name, i, first.Events[i], id)
		}
	}
	if first.Events[0].TicketKey != "HOS-7" || first.Events[1].TicketKey != "" || first.Events[2].TicketKey != "HOS-9" {
		t.Errorf("%s ticket keys = %q %q %q", name, first.Events[0].TicketKey, first.Events[1].TicketKey, first.Events[2].TicketKey)
	}
	if first.Events[0].HeadSHA != sha3 || first.Events[0].Branch != featureBranch || first.Events[0].Base != "main" {
		t.Errorf("%s event 12 = %+v: the head sha is the branch tip", name, first.Events[0])
	}
	if first.Events[2].HeadSHA != sha1 {
		t.Errorf("%s event 15 head = %q, want the pull request's own sha when the branch lookup is 404", name, first.Events[2].HeadSHA)
	}
	if !first.Watermark.Equal(latest) {
		t.Errorf("%s watermark = %v, want the newest updated time %v", name, first.Watermark, latest)
	}

	again, err := poll(first.Watermark)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Events) != 0 || !again.Watermark.Equal(first.Watermark) {
		t.Errorf("%s repeat poll = %+v, want nothing and the same watermark", name, again)
	}

	since := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	partial, err := poll(since)
	if err != nil {
		t.Fatal(err)
	}
	if len(partial.Events) != 2 || partial.Events[0].PRID != "12" || partial.Events[0].Kind != "pr_updated" ||
		partial.Events[1].PRID != "15" || partial.Events[1].Kind != "pr_opened" {
		t.Errorf("%s partial poll = %+v, want #12 updated and #15 opened", name, partial.Events)
	}
	if !partial.Watermark.Equal(latest) {
		t.Errorf("%s partial watermark = %v", name, partial.Watermark)
	}
}

func TestBitbucket_AC5_CloudPollingWatermarks(t *testing.T) {
	a, _ := newCloud(t, "cloud-poll")
	checkPoll(t, "cloud", func(since time.Time) (bitbucket.PollResult, error) { return a.Poll(ctx(), since) })
}

func TestBitbucket_AC5_DCPollingWatermarks(t *testing.T) {
	a, _ := newDC(t, "dc-poll")
	checkPoll(t, "dc", func(since time.Time) (bitbucket.PollResult, error) { return a.Poll(ctx(), since) })
}
