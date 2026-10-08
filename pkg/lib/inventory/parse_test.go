package inventory_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
)

func parse(t *testing.T, file, src string) inventory.Parsed {
	t.Helper()
	p, err := inventory.NewParser().Parse(file, []byte(src))
	if err != nil {
		t.Fatalf("Parse(%s): %v", file, err)
	}
	return p
}

func names(p inventory.Parsed) []string {
	var out []string
	for _, t := range p.Tests {
		out = append(out, t.Name)
	}
	return out
}

func TestInventory_AC5_ParsesGo(t *testing.T) {
	p := parse(t, "a_test.go", `// Package header.
// @area core
package a

import (
	"testing"

	"example.com/x/orders"
	str "strings"
)

// TestOne does a thing.
// @ac AC-1
func TestOne(t *testing.T) {
	orders.Total(strings.ToUpper("}"))
	t.Run("inner", func(t *testing.T) {})
}

func notATest(t *testing.T) {}

func TestTwo(t *testing.T)
func FuzzThree(f *testing.F) {}
func BenchmarkFour(b *testing.B) { _ = "{" }
func ExampleFive() {}
`)
	if got := names(p); !reflect.DeepEqual(got, []string{"TestOne", "TestTwo", "FuzzThree", "BenchmarkFour"}) {
		t.Fatalf("tests = %v", got)
	}
	if !reflect.DeepEqual(p.Imports, []string{"testing", "example.com/x/orders", "strings"}) {
		t.Errorf("imports = %v", p.Imports)
	}
	if p.Tests[0].Line != 14 || !p.Tests[3].Benchmark || p.Tests[0].Benchmark {
		t.Errorf("lines/benchmark flags: %+v", p.Tests)
	}
	if len(p.Header) != 2 || p.Header[1] != "@area core" {
		t.Errorf("header = %q", p.Header)
	}
	if got := p.Tests[0].Body; got == "" || got[0] != '{' || got[len(got)-1] != '}' {
		t.Errorf("body = %q, want the braces of the function", got)
	}
}

func TestInventory_AC5_ParsesJavaScriptAndTypeScript(t *testing.T) {
	p := parse(t, "a.test.ts", "// @ticket FQA-3\nimport { describe, it, test } from 'vitest';\nconst x = require('./helper');\n"+`
describe('outer', () => {
  describe("inner [AC-2]", () => {
    it('works', async () => {
      const s = "}";
      expect(run(s)).toBe(1);
    });
    it.skip('skipped', () => {});
    test.each([[1], [2]])('row %i', (n) => {});
  });
  it('sibling', () => {}); // @ac AC-9
});
test('top level', () => {});
const notATest = obj.test('nope', () => {});
test.only(`+"`template ${name}`"+`, () => {});
`)
	want := []string{"outer > inner [AC-2] > works", "outer > inner [AC-2] > skipped", "outer > inner [AC-2] > row %i", "outer > sibling", "top level", "template ${name}"}
	if got := names(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("tests = %q\nwant %q", got, want)
	}
	if !reflect.DeepEqual(p.Imports, []string{"vitest", "./helper"}) {
		t.Errorf("imports = %v", p.Imports)
	}
	if len(p.Tests[3].Comments) != 1 || p.Tests[3].Comments[0] != "@ac AC-9" {
		t.Errorf("trailing comment not attached to its own test: %q", p.Tests[3].Comments)
	}
	if len(p.Tests[4].Comments) != 0 {
		t.Errorf("a trailing comment leaked into the next test: %q", p.Tests[4].Comments)
	}
	if len(p.Header) != 1 || p.Header[0] != "@ticket FQA-3" {
		t.Errorf("header = %q", p.Header)
	}

	tsx := parse(t, "view.spec.tsx", `import { test } from '@playwright/test';
test.describe.serial('flow', () => {
  test('step one', async ({ page }) => { await page.goto('/'); });
});
`)
	if got := names(tsx); !reflect.DeepEqual(got, []string{"flow > step one"}) {
		t.Errorf("playwright describe.serial: %q", got)
	}
}

func TestInventory_AC5_ParsesPython(t *testing.T) {
	p := parse(t, "tests/test_x.py", `# @area pricing
import os, pytest as pt
from app.pricing import price


def test_top():  # @ac AC-1
    assert price("a#b", 1)


# @ac AC-2
@pytest.mark.slow
@pytest.mark.parametrize("n", [1, 2])
def test_marked(n):
    """AC-3: docstring reference."""
    # @ac AC-4
    assert n


class TestGroup:
    def helper(self):
        pass

    async def test_method(self):
        assert True


def helper_after_class():
    def test_nested_helper():
        pass
`)
	if got := names(p); !reflect.DeepEqual(got, []string{"test_top", "test_marked", "TestGroup::test_method"}) {
		t.Fatalf("tests = %q", got)
	}
	if !reflect.DeepEqual(p.Imports, []string{"os", "pytest", "app.pricing"}) {
		t.Errorf("imports = %v", p.Imports)
	}
	if !reflect.DeepEqual(p.Tests[1].Tags, []string{"slow"}) {
		t.Errorf("marks = %v, want slow only (parametrize is not a tag)", p.Tests[1].Tags)
	}
	if len(p.Tests[1].Comments) != 3 {
		t.Errorf("comments of test_marked = %q, want the one above, the docstring and the body comment", p.Tests[1].Comments)
	}
	if len(p.Header) != 1 || p.Header[0] != "@area pricing" {
		t.Errorf("header = %q", p.Header)
	}
}

func TestInventory_AC5_ParsesJava(t *testing.T) {
	p := parse(t, "OrderTest.java", `package com.acme;

import static org.junit.jupiter.api.Assertions.assertEquals;
import org.junit.jupiter.api.Test;

class OrderTest {
    @Test
    @DisplayName("stores [AC-6]")
    @Tag("fast")
    public void storesOrder() throws Exception {
        assertEquals(1, new Order().id());
    }

    @ParameterizedTest
    void parameterised(int n) {}

    void helper() {}
}
`)
	if got := names(p); !reflect.DeepEqual(got, []string{"storesOrder", "parameterised"}) {
		t.Fatalf("tests = %q", got)
	}
	if !reflect.DeepEqual(p.Imports, []string{"org.junit.jupiter.api.Assertions.assertEquals", "org.junit.jupiter.api.Test"}) {
		t.Errorf("imports = %v", p.Imports)
	}
	if !reflect.DeepEqual(p.Tests[0].Tags, []string{"fast"}) || len(p.Tests[0].Comments) != 1 {
		t.Errorf("tags %v comments %q", p.Tests[0].Tags, p.Tests[0].Comments)
	}
}

func TestInventory_AC5_ParsesPromptfooYAML(t *testing.T) {
	p := parse(t, "promptfooconfig.yaml", `description: top level, not a test
prompts:
  - "p"
tests:
  # @ac AC-1
  - description: "first one" # trailing
    vars:
      - a
  - vars:
      x: 1
  - description: third [AC-3]
other:
  - description: not under tests
`)
	if got := names(p); !reflect.DeepEqual(got, []string{"first one", "test 2", "third [AC-3]"}) {
		t.Fatalf("tests = %q", got)
	}
	if len(p.Tests[0].Comments) < 1 || p.Tests[0].Comments[0] != "@ac AC-1" {
		t.Errorf("comments = %q", p.Tests[0].Comments)
	}
}

func TestInventory_AC5_ParserRefusesWhatItCannotRead(t *testing.T) {
	if _, err := inventory.NewParser().Parse("notes.md", []byte("# x")); !errors.Is(err, inventory.ErrUnsupported) {
		t.Errorf("markdown err = %v, want ErrUnsupported", err)
	}
	p := parse(t, "broken_test.go", "package x\nfunc TestBroken(t *testing.T) {\n\t\"unterminated")
	if got := names(p); !reflect.DeepEqual(got, []string{"TestBroken"}) {
		t.Errorf("a truncated file still yields its tests: %q", got)
	}
	empty := parse(t, "empty.test.js", "")
	if len(empty.Tests) != 0 {
		t.Errorf("empty file tests = %v", empty.Tests)
	}
}

func TestInventory_AC5_AnnotationForms(t *testing.T) {
	src := &mapSource{files: map[string]string{
		"a_test.go": `package a

// @ac AC-1, AC-2 AC-10
// [AC-3] and AC-4: and AC-12: but not ACME-5: or xAC-6: or AC-7
// @area  orders , billing
// @tags slow nightly
// @kind contract
// @ticket FQA-12
func TestForms(t *testing.T) {}

// @ac AC-8
// @kind nonsense
func TestUnknownKind(t *testing.T) {}
`,
	}}
	r := newRig(t, inventory.Config{Source: src})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	e := byName(t, res.Index, "a_test.go", "TestForms")
	if want := []string{"AC-1", "AC-10", "AC-12", "AC-2", "AC-3", "AC-4"}; !reflect.DeepEqual(e.ACRefs, want) {
		t.Errorf("acRefs = %v, want %v", e.ACRefs, want)
	}
	if !reflect.DeepEqual(e.Areas, []string{"billing", "orders"}) || !reflect.DeepEqual(e.Tags, []string{"nightly", "slow"}) {
		t.Errorf("areas %v tags %v", e.Areas, e.Tags)
	}
	if e.Kind != inventory.KindContract || e.Ticket != "FQA-12" {
		t.Errorf("kind %s ticket %s", e.Kind, e.Ticket)
	}
	if u := byName(t, res.Index, "a_test.go", "TestUnknownKind"); u.Kind != inventory.KindUnit {
		t.Errorf("an unknown @kind must fall back to the derived kind, got %s", u.Kind)
	}
}
