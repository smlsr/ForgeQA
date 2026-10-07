package driver

import (
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func TestJUnit_AC6_extractsHaveAndExpected(t *testing.T) {
	results, details, err := ParseJUnit([]byte(junitMixed))
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("results = %d", len(results))
	}
	if results[0].Status != common.TestStatusPass || results[2].Status != common.TestStatusFail || results[2].DurationMs != 3 {
		t.Errorf("results = %+v", results)
	}
	if got := results[2].Attempts[0].Error; !strings.Contains(got, "Have: N/A") {
		t.Errorf("attempt error = %q", got)
	}
	if len(details) != 1 || details[0] != (NativeDetail{Name: "AC4_event_refund_marker", Have: "N/A", Expected: "!= N/A"}) {
		t.Errorf("details = %+v", details)
	}
}

func TestJUnit_AC6_oneLineHaveExpectedAndOtherRoots(t *testing.T) {
	data := `<testsuite name="x"><testcase name="a"><failure message="m">Have: 75 Expected: Range 1,10</failure></testcase><testcase name="b"><error message="boom"></error></testcase><testcase name="c"><skipped message="s"></skipped></testcase></testsuite>`
	results, details, err := ParseJUnit([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	want := []common.TestStatus{common.TestStatusFail, common.TestStatusError, common.TestStatusSkipped}
	for i, r := range results {
		if r.Status != want[i] {
			t.Errorf("%s = %s, want %s", r.Name, r.Status, want[i])
		}
	}
	if len(details) != 1 || details[0].Have != "75" || details[0].Expected != "Range 1,10" {
		t.Errorf("details = %+v", details)
	}
}

func TestJUnit_AC6_nestedSuitesAndBadInput(t *testing.T) {
	results, _, err := ParseJUnit([]byte(`<testsuites><testsuite><testsuite><testcase name="deep"/></testsuite></testsuite><testcase name="top"/></testsuites>`))
	if err != nil || len(results) != 2 {
		t.Fatalf("results=%v err=%v", results, err)
	}
	for _, bad := range []string{"", "not xml", "<html></html>", "<testsuites><testsuite></testsuites>"} {
		if _, _, err := ParseJUnit([]byte(bad)); err == nil {
			t.Errorf("ParseJUnit(%q) succeeded", bad)
		}
	}
}

func TestJUnit_AC6_failureTextIsRedactedAndClipped(t *testing.T) {
	long := strings.Repeat("x", 900)
	results, details, err := ParseJUnit([]byte(`<testsuite><testcase name="a"><failure>Have: ` + long + ` Expected: y</failure></testcase></testsuite>`))
	must(t, err)
	if got := results[0].Attempts[0].Error; len(got) > maxMessageBytes+3 {
		t.Errorf("message is %d bytes", len(got))
	}
	if len(details) != 1 || len(details[0].Have) > maxMessageBytes+3 {
		t.Errorf("details = %+v", details)
	}
}
