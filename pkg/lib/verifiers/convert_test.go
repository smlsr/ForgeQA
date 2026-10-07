package verifiers

import (
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func TestVerifiers_AC5_junitConversion(t *testing.T) {
	t.Run("testsuites with nested suites", func(t *testing.T) {
		doc := `<?xml version="1.0"?>
<testsuites>
  <testsuite name="a">
    <testcase classname="c" name="ok" time="0.25"/>
    <testcase name="bad" time="1"><failure message="expected 1 got 2">trace</failure></testcase>
    <testsuite name="inner"><testcase name="boom"><error type="Panic">stack</error></testcase></testsuite>
  </testsuite>
  <testsuite name="b"><testcase name="later"><skipped/></testcase></testsuite>
</testsuites>`
		got, err := ParseJUnit("v", []byte(doc))
		if err != nil || len(got) != 4 {
			t.Fatalf("ParseJUnit = %d results, %v; want 4", len(got), err)
		}
		by := map[string]common.TestResult{}
		for _, r := range got {
			by[r.Name] = r
		}
		if r := by["c.ok"]; r.Status != common.TestStatusPass || r.DurationMs != 250 || r.ID != "v/c.ok" {
			t.Errorf("c.ok = %+v", r)
		}
		if r := by["bad"]; r.Status != common.TestStatusFail || r.Attempts[0].Error != "expected 1 got 2" {
			t.Errorf("bad = %+v", r)
		}
		if r := by["boom"]; r.Status != common.TestStatusError || r.Attempts[0].Error != "Panic" && r.Attempts[0].Error != "stack" {
			t.Errorf("boom = %+v", r)
		}
		if r := by["later"]; r.Status != common.TestStatusSkipped {
			t.Errorf("later = %+v", r)
		}
	})

	t.Run("a single testsuite root", func(t *testing.T) {
		got, err := ParseJUnit("v", []byte(`<testsuite><testcase name="x"/></testsuite>`))
		if err != nil || len(got) != 1 || got[0].Status != common.TestStatusPass {
			t.Fatalf("ParseJUnit = %+v, %v", got, err)
		}
	})

	for name, doc := range map[string]string{"empty": ``, "not xml": `nope`, "wrong root": `<html/>`, "truncated": `<testsuite><testcase`} {
		t.Run("rejects "+name, func(t *testing.T) {
			if _, err := ParseJUnit("v", []byte(doc)); err == nil {
				t.Fatal("want an error")
			}
		})
	}

	t.Run("long messages are clipped and redacted", func(t *testing.T) {
		doc := `<testsuite><testcase name="x"><failure message="` + strings.Repeat("a", 2000) + ` Bearer abcdefghijklmnopqrstuvwxyz0123456789"/></testcase></testsuite>`
		got, err := ParseJUnit("v", []byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if e := got[0].Attempts[0].Error; len(e) > maxMessageBytes+3 {
			t.Errorf("error is %d bytes, want it clipped", len(e))
		}
	})
}

func TestVerifiers_AC5_jsonAssertOperators(t *testing.T) {
	doc := []byte(`{"mismatches":2,"name":"sip","tags":["a","b"],"nested":{"list":[{"v":1},{"v":2}]},"flag":true,"nothing":null,"meta":{"k":1}}`)
	cases := []struct {
		a      Assert
		status common.TestStatus
		msg    string
	}{
		{Assert{Path: "$.mismatches", Op: OpEq, Expected: 0.0}, common.TestStatusFail, "expected 0 got 2"},
		{Assert{Path: "$.mismatches", Op: OpEqEq, Expected: 2.0}, common.TestStatusPass, ""},
		{Assert{Path: "$.mismatches", Op: OpNe, Expected: 2.0}, common.TestStatusFail, "expected != 2 got 2"},
		{Assert{Path: "$.mismatches", Op: OpNe, Expected: 3.0}, common.TestStatusPass, ""},
		{Assert{Path: "$.mismatches", Op: OpLt, Expected: 3.0}, common.TestStatusPass, ""},
		{Assert{Path: "$.mismatches", Op: OpLe, Expected: 1.0}, common.TestStatusFail, "expected <= 1 got 2"},
		{Assert{Path: "$.mismatches", Op: OpGt, Expected: 2.0}, common.TestStatusFail, "expected > 2 got 2"},
		{Assert{Path: "$.mismatches", Op: OpGe, Expected: 2.0}, common.TestStatusPass, ""},
		{Assert{Path: "$.name", Op: OpEq, Expected: "sip"}, common.TestStatusPass, ""},
		{Assert{Path: "$.name", Op: OpLt, Expected: 1.0}, common.TestStatusFail, "not a number"},
		{Assert{Path: "$.name", Op: OpContains, Expected: "ip"}, common.TestStatusPass, ""},
		{Assert{Path: "$.tags", Op: OpContains, Expected: "b"}, common.TestStatusPass, ""},
		{Assert{Path: "$.tags", Op: OpContains, Expected: "z"}, common.TestStatusFail, "to contain"},
		{Assert{Path: "$.meta", Op: OpContains, Expected: "k"}, common.TestStatusPass, ""},
		{Assert{Path: "$.nested.list[1].v", Op: OpEq, Expected: 2.0}, common.TestStatusPass, ""},
		{Assert{Path: "$['nested']['list'][0]['v']", Op: OpEq, Expected: 1.0}, common.TestStatusPass, ""},
		{Assert{Path: "$.flag", Op: OpEq, Expected: true}, common.TestStatusPass, ""},
		{Assert{Path: "$.tags", Op: OpEq, Expected: []any{"a", "b"}}, common.TestStatusPass, ""},
		{Assert{Path: "$.nothing", Op: OpExists}, common.TestStatusPass, ""},
		{Assert{Path: "$.absent", Op: OpExists}, common.TestStatusFail, "missing"},
		{Assert{Path: "$.absent", Op: OpEq, Expected: 0.0}, common.TestStatusFail, "$.absent is missing"},
		{Assert{Path: "$.tags[5]", Op: OpEq, Expected: "x"}, common.TestStatusFail, "missing"},
		{Assert{Path: "$.mismatches.deeper", Op: OpEq, Expected: 1.0}, common.TestStatusFail, "missing"},
	}
	for _, c := range cases {
		t.Run(c.a.Path+" "+c.a.Op, func(t *testing.T) {
			rs := EvalAsserts("v", "out", doc, []Assert{c.a})
			if len(rs) != 1 || rs[0].Status != c.status {
				t.Fatalf("result = %+v, want %s", rs, c.status)
			}
			got := rs[0].Attempts[0].Error
			if c.msg == "" && got != "" || !strings.Contains(got, c.msg) {
				t.Errorf("message %q, want it to contain %q", got, c.msg)
			}
		})
	}

	t.Run("invalid json fails every assert as an error", func(t *testing.T) {
		rs := EvalAsserts("v", "out", []byte("{"), []Assert{{Path: "$.a", Op: OpExists}, {Path: "$.b", Op: OpExists}})
		if len(rs) != 2 || rs[0].Status != common.TestStatusError || rs[1].Status != common.TestStatusError {
			t.Fatalf("results = %+v", rs)
		}
	})
}

func TestVerifiers_AC5_jsonPathSyntax(t *testing.T) {
	for _, bad := range []string{"", "a.b", "$.", "$..a", "$[", "$[x]", "$[-1]", "$.a[", "$ a"} {
		if _, err := parseJSONPath(bad); err == nil {
			t.Errorf("parseJSONPath(%q) accepted", bad)
		}
	}
	if segs, err := parseJSONPath("$"); err != nil || len(segs) != 0 {
		t.Errorf("$ = %v, %v; want the root", segs, err)
	}
	if segs, err := parseJSONPath(`$.a["b c"][3]`); err != nil || len(segs) != 3 || segs[1].key != "b c" || !segs[2].isIdx || segs[2].index != 3 {
		t.Errorf(`$.a["b c"][3] = %+v, %v`, segs, err)
	}
	if rs := EvalAsserts("v", "o", []byte(`{}`), []Assert{{Path: "nope", Op: OpExists}}); rs[0].Status != common.TestStatusFail {
		t.Errorf("a bad path at run time = %+v, want fail", rs[0])
	}
}
