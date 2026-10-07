package driver

import (
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
)

func TestJUnit_AC6_parsesFailuresErrorsAndSkips(t *testing.T) {
	got, err := parseJUnit([]byte(`<testsuites><testsuite>
<testcase name="a" time="1.5"></testcase>
<testcase name="b" time="0"><failure message="Failed">Have: x
 y Expected: = 3
</failure></testcase>
<testcase name="c"><error message="boom">panic: Bearer abc123def456ghi789</error></testcase>
<testcase name="d"><skipped message="not run"></skipped></testcase>
<testcase name="e"><failure message="only a message"></failure></testcase>
</testsuite></testsuites>`))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name   string
		status common.TestStatus
		msg    string
	}{
		{"a", common.TestStatusPass, ""},
		{"b", common.TestStatusFail, "Have: x y Expected: = 3"},
		{"c", common.TestStatusError, ""},
		{"d", common.TestStatusSkipped, "not run"},
		{"e", common.TestStatusFail, "only a message"},
	}
	if len(got) != len(want) {
		t.Fatalf("parsed %d cases", len(got))
	}
	for i, w := range want {
		if got[i].Name != w.name || got[i].Status != w.status || (w.msg != "" && got[i].Attempts[0].Error != w.msg) {
			t.Errorf("case %d = %+v, want %+v", i, got[i], w)
		}
	}
	if got[0].DurationMs != 1500 {
		t.Errorf("duration = %d, want 1500", got[0].DurationMs)
	}
	if strings.Contains(got[2].Attempts[0].Error, "abc123def456ghi789") {
		t.Errorf("a bearer token survived: %q", got[2].Attempts[0].Error)
	}
	if _, err := parseJUnit([]byte("<testsuites>")); err == nil {
		t.Error("truncated XML parsed")
	}
}

func TestCallIDs_AC1_readsThePrintedIds(t *testing.T) {
	tid, server, client := callIDs("noise\nTransactionID: CA1\nServerCID: s-1\n{\"Output\":\"ClientCID: c-1\"}\n")
	if tid != "CA1" || server != "s-1" || client != "c-1" {
		t.Errorf("ids = %q %q %q", tid, server, client)
	}
	if tid, _, _ := callIDs("nothing here"); tid != "" {
		t.Errorf("tid = %q from text without ids", tid)
	}
}

func TestRelTo_AC6(t *testing.T) {
	for _, tc := range []struct{ cwd, p, want string }{
		{"", ".qa-voice/r/in.wav", ".qa-voice/r/in.wav"},
		{".", "a/b", "a/b"},
		{"AutomatedSIP/twoway", ".qa-voice/r/in.wav", "../../.qa-voice/r/in.wav"},
		{"work", "work/r/in.wav", "r/in.wav"},
		{"one", "two/x", "../two/x"},
	} {
		if got := relTo(tc.cwd, tc.p); got != tc.want {
			t.Errorf("relTo(%q, %q) = %q, want %q", tc.cwd, tc.p, got, tc.want)
		}
	}
}

func TestConfigDest_AC6_headersBecomeURIHeaders(t *testing.T) {
	c := Config{}.withDefaults()
	for _, tc := range []struct {
		r    Route
		want string
	}{
		{Route{Dest: "12345"}, "sip:12345@127.0.0.1:5060"},
		{Route{Dest: "sip:12345@10.0.0.1:5060"}, "sip:12345@10.0.0.1:5060"},
		{Route{Dest: "sips:a@h", Headers: map[string]string{"X-B": "2 3", "X-A": "1"}}, "sips:a@h?X-A=1&X-B=2%203"},
		{Route{Dest: "sip:a@h?x=1", Headers: map[string]string{"X-A": "1"}}, "sip:a@h?x=1&X-A=1"},
	} {
		if got := c.dest(tc.r); got != tc.want {
			t.Errorf("dest(%+v) = %q, want %q", tc.r, got, tc.want)
		}
	}
}

func TestSafeName_AC6(t *testing.T) {
	for in, want := range map[string]string{"greeting": "greeting", "a/b c": "a_b_c", "..": "template", "": "template", "x.json": "x.json"} {
		if got := safeName(in, "template"); got != want {
			t.Errorf("safeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMarkUnprovable_AC2_addsATestTheJUnitFileLacks(t *testing.T) {
	tpl := compile.Template{Tests: []compile.Test{{Name: "S1", Source: "SCORE"}, {Name: "T1", Source: "TRANSCRIPT"}}}
	got := markUnprovable([]common.TestResult{{Name: "T1", Status: common.TestStatusPass}}, tpl, []string{"SCORE"})
	if len(got) != 2 || got[0].Status != common.TestStatusPass || got[1].Name != "S1" || got[1].Status != common.TestStatusError {
		t.Errorf("results = %+v", got)
	}
	failed := []common.TestResult{{Name: "S1", Status: common.TestStatusFail}}
	if out := markUnprovable(failed, tpl, []string{"SCORE"}); out[0].Status != common.TestStatusFail {
		t.Errorf("a failing SCORE test was rewritten: %+v", out)
	}
}
