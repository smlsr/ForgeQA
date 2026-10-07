package compile_test

import (
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
)

func one(tc compile.Test) compile.Template {
	return compile.Template{Name: "t", AudioFilename: "t.wav", Tests: []compile.Test{tc}}
}

func lintOne(tc compile.Test, opts ...compile.Option) compile.LintReport {
	return compile.Lint(one(tc), compile.DefaultRegistry(), opts...)
}

func TestLint_AC2_numericNotEqualIsAnError(t *testing.T) {
	exp := compile.Expectation{Source: "STATS", Location: "legs", ValueType: "int", Operation: "!=", Expected: "3"}

	_, viaCompile := compile.Compile(compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{exp}}, common.WavMeta{}, compile.DefaultRegistry())
	direct := lintOne(compile.Test{Name: "Legs", Source: "STATS", Location: "legs", ValueType: "int", Operation: "!=", Expected: "3"})

	for name, report := range map[string]compile.LintReport{"Compile": viaCompile, "Lint": direct} {
		got := report.ErrorsFor(compile.CodeNoNumericNotEqual)
		if len(got) != 1 {
			t.Fatalf("%s: errors = %+v, want one %s", name, report.Errors, compile.CodeNoNumericNotEqual)
		}
		if !strings.Contains(got[0].Hint, `Range("min,max")`) || !strings.Contains(got[0].Hint, "two tests") {
			t.Errorf("%s: hint = %q, want the Range and two-tests rewrite", name, got[0].Hint)
		}
		if report.Has(compile.CodeOperationNotAllowed) {
			t.Errorf("%s: numeric != must not also raise operation_not_allowed", name)
		}
	}
}

func TestLint_AC2_asrEqualityIsAnError(t *testing.T) {
	exp := compile.Expectation{Source: "TRANSCRIPT", Location: "elements[].text", Operation: "=", Expected: "I want a refund"}

	_, viaCompile := compile.Compile(compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{exp}}, common.WavMeta{}, compile.DefaultRegistry())
	direct := lintOne(compile.Test{Name: "Said", Source: "TRANSCRIPT", Location: "elements[].text", ValueType: "string", Operation: "=", Expected: "I want a refund"})

	for name, report := range map[string]compile.LintReport{"Compile": viaCompile, "Lint": direct} {
		got := report.ErrorsFor(compile.CodeASREquality)
		if len(got) != 1 {
			t.Fatalf("%s: errors = %+v, want one %s", name, report.Errors, compile.CodeASREquality)
		}
		if !strings.Contains(got[0].Hint, "ContainsAnyI") || !strings.Contains(got[0].Hint, "I want a refund|") {
			t.Errorf("%s: hint = %q, want a ContainsAnyI suggestion with alternates", name, got[0].Hint)
		}
	}

	translated := lintOne(compile.Test{Name: "T", Source: "TRANSCRIPT", Location: "elements[].translated", ValueType: "string", Operation: "=", Expected: "Hola"})
	if translated.Has(compile.CodeASREquality) {
		t.Errorf("equality on translated text is not ASR-sensitive: %+v", translated.Errors)
	}
}

func TestLint_rules(t *testing.T) {
	base := compile.Test{Name: "n", Source: "STATS", Location: "legs", ValueType: "int", Operation: "=", Expected: "2"}
	with := func(f func(*compile.Test)) compile.Test { c := base; f(&c); return c }
	cases := []struct {
		name string
		test compile.Test
		code string
	}{
		{"valueType required", with(func(c *compile.Test) { c.ValueType = "" }), compile.CodeValueTypeRequired},
		{"invalid valueType", with(func(c *compile.Test) { c.ValueType = "float" }), compile.CodeInvalidValueType},
		{"unknown operation", with(func(c *compile.Test) { c.Operation = "~=" }), compile.CodeUnknownOperation},
		{"operation in the wrong case", with(func(c *compile.Test) { c.ValueType, c.Operation, c.Expected = "string", "containsi", "x" }), compile.CodeUnknownOperation},
		{"string op on an int", with(func(c *compile.Test) { c.Operation = "Contains" }), compile.CodeOperationNotAllowed},
		{"bool with <", with(func(c *compile.Test) { c.ValueType, c.Operation, c.Expected = "bool", "<", "true" }), compile.CodeOperationNotAllowed},
		{"bool with !=", with(func(c *compile.Test) { c.ValueType, c.Operation, c.Expected = "bool", "!=", "true" }), compile.CodeOperationNotAllowed},
		{"int expected not a number", with(func(c *compile.Test) { c.Expected = "two" }), compile.CodeExpectedNotNumeric},
		{"int32 expected out of range", with(func(c *compile.Test) { c.ValueType, c.Expected = "int32", "4294967296" }), compile.CodeExpectedNotNumeric},
		{"bool expected not a bool", with(func(c *compile.Test) { c.ValueType, c.Expected = "bool", "yes" }), compile.CodeExpectedNotBool},
		{"range needs two numbers", with(func(c *compile.Test) { c.Operation, c.Expected = "Range", "5" }), compile.CodeBadRange},
		{"range min above max", with(func(c *compile.Test) { c.Operation, c.Expected = "Range", "9,1" }), compile.CodeBadRange},
		{"bad regex", with(func(c *compile.Test) { c.ValueType, c.Operation, c.Expected = "string", "RegexMatch", "(" }), compile.CodeBadRegex},
		{"empty Contains", with(func(c *compile.Test) { c.ValueType, c.Operation, c.Expected = "string", "Contains", "" }), compile.CodeExpectedRequired},
		{"empty ContainsAnyI", with(func(c *compile.Test) { c.ValueType, c.Operation, c.Expected = "string", "ContainsAnyI", "|" }), compile.CodeExpectedRequired},
		{"unknown source", with(func(c *compile.Test) { c.Source = "EMPATHY" }), compile.CodeUnknownSource},
		{"unbalanced location", with(func(c *compile.Test) { c.Location = "sessions[x.y" }), compile.CodeBadLocation},
		{"unknown placeholder", with(func(c *compile.Test) { c.Location = "sessions[{APP.Nope}].asr_errors" }), compile.CodeBadLocation},
		{"empty segment", with(func(c *compile.Test) { c.Location = "a..b" }), compile.CodeBadLocation},
		{"empty name", with(func(c *compile.Test) { c.Name = "" }), compile.CodeTestNameRequired},
		{"number split by spaces", compile.Test{Name: "n", Source: "TRANSCRIPT", Location: "elements[].text", ValueType: "string", Operation: "Contains", Expected: "1 , 234 . 67"}, compile.CodeNumberNotContiguous},
		{"number split inside an alternative", compile.Test{Name: "n", Source: "TRANSCRIPT", Location: "elements[].text", ValueType: "string", Operation: "ContainsAnyI", Expected: "12:20|12 : 20"}, compile.CodeNumberNotContiguous},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := lintOne(tc.test); len(got.ErrorsFor(tc.code)) == 0 {
				t.Errorf("errors = %+v, want %s", got.Errors, tc.code)
			}
		})
	}
}

func TestLint_validTestsPass(t *testing.T) {
	valid := []compile.Test{
		{Name: "a", Source: "STATS", Location: "legs", ValueType: "int", Operation: "Range", Expected: "1,2"},
		{Name: "b", Source: "STATS", Location: "sessions[{APP.ClientCID}].telephony.bye_rx", ValueType: "bool", Operation: "=", Expected: "true"},
		{Name: "c", Source: "SCORE", Location: "call_id", ValueType: "string", Operation: "NOTNULL"},
		{Name: "d", Source: "QA", Location: "intent_secondary", Operation: "ISNULL"},
		{Name: "e", Source: "TRANSCRIPT", Location: "elements[].text", ValueType: "string", Operation: "Contains", Expected: "1,234.67"},
		{Name: "f", Source: "TRANSCRIPT", Location: "elements[0].text", ValueType: "string", Operation: "ContainsAnyI", Expected: "a|b"},
		{Name: "g", Source: "TRANSCRIPT", Location: "elements[].text", ValueType: "string", Operation: "Contains", Expected: "10, 20 apples"},
		{Name: "h", Source: "APP", Location: "TransactionID", ValueType: "string", Operation: "NOTNULL"},
		{Name: "i", Source: "STATS", Location: "sessions[abc.def@host].asr_errors", ValueType: "int32", Operation: "<", Expected: "-1"},
	}
	for _, tc := range valid {
		t.Run(tc.Name, func(t *testing.T) {
			if got := lintOne(tc); !got.OK() {
				t.Errorf("errors = %+v", got.Errors)
			}
		})
	}
}

func TestLint_duplicateNamesAndEmptyTemplates(t *testing.T) {
	tc := compile.Test{Name: "same", Source: "STATS", Location: "legs", ValueType: "int", Operation: "=", Expected: "2"}
	got := compile.Lint(compile.Template{Name: "t", Tests: []compile.Test{tc, tc}}, compile.DefaultRegistry())
	if len(got.ErrorsFor(compile.CodeDuplicateTestName)) != 1 {
		t.Errorf("errors = %+v", got.Errors)
	}
	if empty := compile.Lint(compile.Template{Name: "t"}, compile.DefaultRegistry()); !empty.Has(compile.CodeNoTests) {
		t.Errorf("errors = %+v", empty.Errors)
	}
}

func TestLint_locationsOutsideTheRegistryWarnUnlessASampleHasThem(t *testing.T) {
	tc := compile.Test{Name: "n", Source: "STATS", Location: "sessions[{APP.ClientCID}].vendor_extra", ValueType: "int", Operation: ">=", Expected: "1"}
	if got := lintOne(tc); !got.OK() || !got.Has(compile.CodeLocationUnknown) {
		t.Fatalf("report = %+v, want a location_unknown warning and no error", got)
	}
	sample := []byte(`{"sessions":{"abc":{"vendor_extra":3}}}`)
	if got := lintOne(tc, compile.WithSamples(map[string][]byte{"STATS": sample})); got.Has(compile.CodeLocationUnknown) {
		t.Errorf("a sample that has the path must silence the warning: %+v", got.Warnings)
	}
	missing := []byte(`{"sessions":{"abc":{"other":3}}}`)
	if got := lintOne(tc, compile.WithSamples(map[string][]byte{"STATS": missing})); !got.Has(compile.CodeLocationUnknown) {
		t.Errorf("a sample without the path must keep the warning")
	}
	if got := lintOne(tc, compile.WithSamples(map[string][]byte{"STATS": []byte("{")})); !got.Has(compile.CodeSampleInvalid) {
		t.Errorf("a broken sample must be reported: %+v", got.Warnings)
	}
}

func TestLint_routeScoring(t *testing.T) {
	tc := compile.Test{Name: "n", Source: "STATS", Location: "legs", ValueType: "int", Operation: "=", Expected: "2"}

	unknown := lintOne(tc)
	if !unknown.OK() || !unknown.Has(compile.CodeRouteScoringUnknown) {
		t.Errorf("unknown route: %+v", unknown)
	}

	enabled := lintOne(tc, compile.WithRoute("qa_scoring", "translation_scoring", "deepl"))
	if !enabled.OK() || enabled.Has(compile.CodeRouteScoringUnknown) {
		t.Errorf("enabled route: %+v", enabled)
	}

	disabled := lintOne(tc, compile.WithRoute("translation_scoring"))
	got := disabled.ErrorsFor(compile.CodeRouteScoringDisabled)
	if len(got) != 1 || !strings.Contains(got[0].Hint, "qa_scoring") {
		t.Errorf("route without qa_scoring: %+v", disabled.Errors)
	}
	none := lintOne(tc, compile.WithRoute())
	if len(none.ErrorsFor(compile.CodeRouteScoringDisabled)) != 2 {
		t.Errorf("route with no features: %+v", none.Errors)
	}
}

func TestLint_fractionalAudioLengthWarns(t *testing.T) {
	tpl := one(compile.Test{Name: "n", Source: "STATS", Location: "legs", ValueType: "int", Operation: "=", Expected: "2"})
	tpl.AudioLength = 12.5
	if got := compile.Lint(tpl, compile.DefaultRegistry()); !got.OK() || !got.Has(compile.CodeAudioLengthFraction) {
		t.Errorf("report = %+v", got)
	}
}

func TestRegistry_validate(t *testing.T) {
	reg := compile.Registry{
		{Source: "lower", ObjectSuffix: "_x.json"},
		{Source: "OK", ObjectSuffix: "_ok.json"},
		{Source: "OK", ObjectSuffix: "_ok.json"},
		{Source: "BAD_SUFFIX", ObjectSuffix: "_x.txt"},
	}
	if got := reg.Validate(); len(got) != 3 {
		t.Errorf("problems = %v, want 3", got)
	}
	report := compile.Lint(one(compile.Test{Name: "n", Source: "OK", Location: "x", ValueType: "int", Operation: "=", Expected: "1"}), reg)
	if len(report.ErrorsFor(compile.CodeRegistryInvalid)) != 3 {
		t.Errorf("Lint must surface registry problems: %+v", report.Errors)
	}
	if got := compile.DefaultRegistry().Validate(); len(got) != 0 {
		t.Errorf("seeded registry is invalid: %v", got)
	}
}

func TestRegistry_seedsFollowTheSpecification(t *testing.T) {
	reg := compile.DefaultRegistry()
	suffix := map[string]string{"TRANSCRIPT": ".json", "STATS": "_stats.json", "QA": "_qa.json", "SCORE": "_score.json"}
	for src, want := range suffix {
		a, ok := reg.Lookup(src)
		if !ok || a.ObjectSuffix != want || !a.Required {
			t.Errorf("%s = %+v, want required with suffix %q", src, a, want)
		}
	}
	for _, p := range []string{"sessions[x].telephony.rtp_rx", "sessions[x].tts_ttfa_ms", "sessions[x].e2e_latency_max_ms"} {
		a, _ := reg.Lookup("STATS")
		if got := lintOne(compile.Test{Name: "n", Source: "STATS", Location: p, ValueType: "int", Operation: ">=", Expected: "0"}); got.Has(compile.CodeLocationUnknown) {
			t.Errorf("%s is not well known: %+v", p, a.WellKnownPaths)
		}
	}
	rows := reg.Sources()
	if len(rows) != len(reg) || rows[0].Name != "TRANSCRIPT" || len(rows[0].WellKnownPaths) == 0 {
		t.Errorf("Sources() = %+v", rows)
	}
	if a := reg.With(compile.Artifact{Source: "QA", ObjectSuffix: "_qa2.json"}); len(a) != len(reg) {
		t.Errorf("With must replace a row of the same source")
	}
	if got, _ := compile.DefaultRegistry().Lookup("QA"); got.ObjectSuffix != "_qa.json" {
		t.Errorf("With must not change the original registry")
	}
}
