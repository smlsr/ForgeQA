package datasets

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }

func TestDatasets_AC5_generators(t *testing.T) {
	const rows = 300
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	cases := []struct {
		name    string
		col     Column
		locales []string
		check   func(t *testing.T, v any)
	}{
		{name: "uuid", col: Column{Name: "c", Generator: "uuid"}, check: matches(uuidRe)},
		{name: "name", col: Column{Name: "c", Generator: "name"}, check: matches(regexp.MustCompile(`^[A-Z][a-z]+ [A-Z][a-z]+$`))},
		{name: "email", col: Column{Name: "c", Generator: "email"}, check: matches(regexp.MustCompile(`^[a-z]+\.[a-z]+[0-9]{1,4}@example\.(com|org|net)$`))},
		{name: "phone en_US", col: Column{Name: "c", Generator: "phone"}, check: matches(regexp.MustCompile(`^\+1 [2-9][0-9]{2}-555-01[0-9]{2}$`))},
		{name: "phone es_ES", col: Column{Name: "c", Generator: "phone"}, locales: []string{"es_ES"}, check: matches(regexp.MustCompile(`^\+34 6[0-9]{2} [0-9]{3} [0-9]{3}$`))},
		{name: "phone de_DE", col: Column{Name: "c", Generator: "phone"}, locales: []string{"de_DE"}, check: matches(regexp.MustCompile(`^\+49 15[0-9]{2} [0-9]{7}$`))},
		{name: "phone en_GB", col: Column{Name: "c", Generator: "phone"}, locales: []string{"en_GB"}, check: matches(regexp.MustCompile(`^\+44 7[0-9]{3} [0-9]{6}$`))},
		{name: "address en_US", col: Column{Name: "c", Generator: "address"}, check: matches(regexp.MustCompile(`^[0-9]+ [A-Za-z ]+, [A-Za-z ]+, [A-Z]{2} [0-9]{5}$`))},
		{name: "address de_DE", col: Column{Name: "c", Generator: "address"}, locales: []string{"de_DE"}, check: matches(regexp.MustCompile(`^[A-Za-z]+ [0-9]+, [0-9]{5} [A-Za-z]+$`))},
		{name: "address en_GB", col: Column{Name: "c", Generator: "address"}, locales: []string{"en_GB"}, check: matches(regexp.MustCompile(`^[0-9]+ [A-Za-z ]+, [A-Za-z]+, [A-Z]{2}[0-9] [0-9][A-Z]{2}$`))},
		{name: "date default range", col: Column{Name: "c", Generator: "date"}, check: dateWithin("2020-01-01", "2025-12-31", "2006-01-02")},
		{name: "date custom range", col: Column{Name: "c", Generator: "date", From: "2024-02-01", To: "2024-02-03"}, check: dateWithin("2024-02-01", "2024-02-03", "2006-01-02")},
		{name: "datetime", col: Column{Name: "c", Generator: "datetime", From: "2024-01-01T00:00:00Z", To: "2024-01-02T00:00:00Z"}, check: dateWithin("2024-01-01T00:00:00Z", "2024-01-02T00:00:00Z", "2006-01-02T15:04:05Z")},
		{name: "int default", col: Column{Name: "c", Generator: "int"}, check: intWithin(0, 1_000_000)},
		{name: "int range", col: Column{Name: "c", Generator: "int", Min: f64(-5), Max: f64(5)}, check: intWithin(-5, 5)},
		{name: "float", col: Column{Name: "c", Generator: "float", Min: f64(1), Max: f64(2)}, check: func(t *testing.T, v any) {
			x, ok := v.(float64)
			if !ok || x < 1 || x > 2 {
				t.Fatalf("float value %v (%T) outside [1,2]", v, v)
			}
		}},
		{name: "bool", col: Column{Name: "c", Generator: "bool"}, check: func(t *testing.T, v any) {
			if _, ok := v.(bool); !ok {
				t.Fatalf("bool value %v (%T)", v, v)
			}
		}},
		{name: "enum", col: Column{Name: "c", Generator: "enum", Values: []any{"red", "green", "blue"}}, check: oneOf("red", "green", "blue")},
		{name: "text", col: Column{Name: "c", Generator: "text"}, check: matches(regexp.MustCompile(`^[A-Z][a-z]+( [a-z]+){2,7}\.$`))},
		{name: "money", col: Column{Name: "c", Generator: "money", Min: f64(5), Max: f64(2500)}, check: func(t *testing.T, v any) {
			x, ok := v.(float64)
			if !ok || x < 5 || x > 2500 || math.Abs(x*100-math.Round(x*100)) > 1e-6 {
				t.Fatalf("money value %v is not whole cents in [5,2500]", v)
			}
		}},
		{name: "lorem", col: Column{Name: "c", Generator: "lorem"}, check: matches(regexp.MustCompile(`^([A-Z][a-z ]+\.)( [A-Z][a-z ]+\.){0,2}$`))},
		{name: "weighted", col: Column{Name: "c", Generator: `weighted:[["a",1],["b",1]]`}, check: oneOf("a", "b")},
		{name: "template", col: Column{Name: "c", Generator: `template:'ord-{{row}}-{{digits:4}}-{{hex:6}}'`}, check: matches(regexp.MustCompile(`^ord-[0-9]+-[0-9]{4}-[0-9a-f]{6}$`))},
		{name: "template unquoted", col: Column{Name: "c", Generator: `template:id_{{uuid}}`}, check: matches(regexp.MustCompile(`^id_[0-9a-f-]{36}$`))},
		{name: "pattern", col: Column{Name: "c", Generator: "text", Pattern: `##-??-@@-%*-\#`}, check: matches(regexp.MustCompile(`^[0-9]{2}-[a-z]{2}-[A-Z]{2}-[2-9][a-z0-9]-#$`))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vals := oneColumn(t, tc.col, rows, 7, tc.locales...)
			if len(vals) != rows {
				t.Fatalf("got %d rows, want %d", len(vals), rows)
			}
			for _, v := range vals {
				tc.check(t, v)
			}
			again := oneColumn(t, tc.col, rows, 7, tc.locales...)
			if !reflect.DeepEqual(vals, again) {
				t.Errorf("the same seed gave different values")
			}
			other := oneColumn(t, tc.col, rows, 8, tc.locales...)
			if tc.col.Generator != "bool" && reflect.DeepEqual(vals, other) {
				t.Errorf("seeds 7 and 8 gave the same values")
			}
		})
	}
}

func TestDatasets_AC5_weightedFollowsItsWeights(t *testing.T) {
	vals := oneColumn(t, Column{Name: "c", Generator: `weighted:[["paid",6],["refunded",3],["disputed",1]]`}, 5000, 11)
	got := map[any]int{}
	for _, v := range vals {
		got[v]++
	}
	for status, want := range map[string]float64{"paid": 0.6, "refunded": 0.3, "disputed": 0.1} {
		if share := float64(got[status]) / 5000; math.Abs(share-want) > 0.03 {
			t.Errorf("%s share = %.3f, want %.1f +- 0.03", status, share, want)
		}
	}
}

func TestDatasets_AC5_typedEnumAndWeightedValues(t *testing.T) {
	ints := oneColumn(t, Column{Name: "c", Generator: "enum", Values: []any{1.0, 2.0, 3.0}}, 50, 1)
	for _, v := range ints {
		if _, ok := v.(int64); !ok {
			t.Fatalf("whole-number enum value %v is %T, want int64", v, v)
		}
	}
	floats := oneColumn(t, Column{Name: "c", Generator: `weighted:[[1.5,1],[2,1]]`}, 50, 1)
	for _, v := range floats {
		if _, ok := v.(float64); !ok {
			t.Fatalf("mixed numeric weighted value %v is %T, want float64", v, v)
		}
	}
}

func TestDatasets_AC5_localesMix(t *testing.T) {
	vals := oneColumn(t, Column{Name: "c", Generator: "phone"}, 400, 3, "en_US", "es_ES")
	var us, es int
	for _, v := range vals {
		switch {
		case strings.HasPrefix(v.(string), "+1 "):
			us++
		case strings.HasPrefix(v.(string), "+34 "):
			es++
		default:
			t.Fatalf("unexpected phone %v", v)
		}
	}
	if us < 100 || es < 100 {
		t.Errorf("locales not mixed: en_US %d, es_ES %d", us, es)
	}
}

func TestDatasets_AC5_uniqueAndNullable(t *testing.T) {
	emails := oneColumn(t, Column{Name: "c", Generator: "email", Unique: true}, 1000, 5)
	seen := map[any]bool{}
	for _, v := range emails {
		if seen[v] {
			t.Fatalf("duplicate in a unique column: %v", v)
		}
		seen[v] = true
	}
	vals := oneColumn(t, Column{Name: "c", Generator: "int", Nullable: true}, 2000, 5)
	nulls := 0
	for _, v := range vals {
		if v == nil {
			nulls++
		}
	}
	if share := float64(nulls) / 2000; share < 0.07 || share > 0.13 {
		t.Errorf("null share = %.3f, want about 0.10", share)
	}
}

func TestDatasets_AC5_uniqueExhaustionIsAnError(t *testing.T) {
	s := Schema{Name: "x", Tables: []Table{{Name: "t", Rows: 50, Columns: []Column{{Name: "c", Generator: "text", Pattern: "#", Unique: true}}}}}
	_, err := Build(s, 1)
	if !HasCode(err, CodeUniqueExhausted) {
		t.Fatalf("err = %v, want %s", err, CodeUniqueExhausted)
	}
}

func matches(re *regexp.Regexp) func(*testing.T, any) {
	return func(t *testing.T, v any) {
		t.Helper()
		s, ok := v.(string)
		if !ok || !re.MatchString(s) {
			t.Fatalf("value %q does not match %s", fmt.Sprint(v), re)
		}
	}
}

func oneOf(want ...string) func(*testing.T, any) {
	return func(t *testing.T, v any) {
		t.Helper()
		for _, w := range want {
			if v == w {
				return
			}
		}
		t.Fatalf("value %v is not one of %v", v, want)
	}
}

func intWithin(lo, hi int64) func(*testing.T, any) {
	return func(t *testing.T, v any) {
		t.Helper()
		n, ok := v.(int64)
		if !ok || n < lo || n > hi {
			t.Fatalf("int value %v (%T) outside [%d,%d]", v, v, lo, hi)
		}
	}
}

func dateWithin(from, to, layout string) func(*testing.T, any) {
	parse := func(s string) time.Time {
		for _, l := range []string{"2006-01-02", time.RFC3339} {
			if t, err := time.Parse(l, s); err == nil {
				return t
			}
		}
		panic("bad bound " + s)
	}
	lo, hi := parse(from), parse(to)
	return func(t *testing.T, v any) {
		t.Helper()
		s, _ := v.(string)
		got, err := time.Parse(layout, s)
		if err != nil || got.Before(lo) || got.After(hi) {
			t.Fatalf("value %q is not a %s in [%s, %s]", s, layout, from, to)
		}
	}
}
