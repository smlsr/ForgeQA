package s03impact

import (
	"context"
	"testing"
)

const specHead = `openapi: 3.0.3
info: {title: t, version: "1"}
paths:
  /orders/{id}:
    get:
      tags: [orders]
      parameters:
        - {name: id, in: path, required: true, schema: {type: string}}
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                type: object
                required: [id, totalCents]
                properties:
                  id: {type: string}
                  note: {type: string}
                  totalCents: {type: integer}
        "404": {description: gone}
  /orders:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                item: {type: string}
      responses:
        "201": {description: created}
  /health:
    get:
      responses:
        "200": {description: ok}
`

type specCase struct {
	name   string
	edit   func(string) string
	method string
	path   string
	want   string
}

func replace(from, to string) func(string) string {
	return func(s string) string {
		if !contains2(s, from) {
			panic("spec does not contain " + from)
		}
		return replaceOnce(s, from, to)
	}
}

var specCases = []specCase{
	{"required response property removed", replace("                  totalCents: {type: integer}\n", ""), "GET", "/orders/{id}", ChangeBreaking},
	{"optional response property removed", replace("                  note: {type: string}\n", ""), "GET", "/orders/{id}", ChangeBreaking},
	{"response property retyped", replace("totalCents: {type: integer}", "totalCents: {type: string}"), "GET", "/orders/{id}", ChangeBreaking},
	{"response code removed", replace("        \"404\": {description: gone}\n", ""), "GET", "/orders/{id}", ChangeBreaking},
	{"new required parameter", replace("        - {name: id, in: path, required: true, schema: {type: string}}\n", "        - {name: id, in: path, required: true, schema: {type: string}}\n        - {name: tenant, in: query, required: true, schema: {type: string}}\n"), "GET", "/orders/{id}", ChangeBreaking},
	{"new optional parameter", replace("        - {name: id, in: path, required: true, schema: {type: string}}\n", "        - {name: id, in: path, required: true, schema: {type: string}}\n        - {name: tenant, in: query, schema: {type: string}}\n"), "GET", "/orders/{id}", ChangeChanged},
	{"request property became required", replace("              properties:\n                item", "              required: [item]\n              properties:\n                item"), "POST", "/orders", ChangeBreaking},
	{"request body became required", replace("      requestBody:\n", "      requestBody:\n        required: true\n"), "POST", "/orders", ChangeBreaking},
	{"response property added", replace("                  note: {type: string}\n", "                  note: {type: string}\n                  extra: {type: string}\n"), "GET", "/orders/{id}", ChangeChanged},
	{"tag edited", replace("tags: [orders]", "tags: [orders, v2]"), "GET", "/orders/{id}", ChangeChanged},
	{"operation removed", replace("  /health:\n    get:\n      responses:\n        \"200\": {description: ok}\n", ""), "GET", "/health", ChangeRemoved},
	{"operation added", func(s string) string {
		return s + "  /status:\n    get:\n      responses:\n        \"200\": {description: ok}\n"
	}, "GET", "/status", ChangeAdded},
}

func findOp(ops []OpChange, method, path string) (OpChange, bool) {
	for _, o := range ops {
		if o.Method == method && o.Path == path {
			return o, true
		}
	}
	return OpChange{}, false
}

func checkDiffer(t *testing.T, d APIDiffer) {
	t.Helper()
	for _, c := range specCases {
		ops, err := d.Diff(context.Background(), []byte(specHead), []byte(c.edit(specHead)))
		if err != nil {
			t.Fatalf("%s: %s: %v", d.Name(), c.name, err)
		}
		got, ok := findOp(ops, c.method, c.path)
		if !ok || got.Change != c.want {
			t.Errorf("%s: %s: %s %s = %q (found %v), want %q; all = %+v", d.Name(), c.name, c.method, c.path, got.Change, ok, c.want, ops)
		}
		if len(ops) != 1 {
			t.Errorf("%s: %s: %d operations differ, want 1: %+v", d.Name(), c.name, len(ops), ops)
		}
	}
	same, err := d.Diff(context.Background(), []byte(specHead), []byte(specHead))
	if err != nil || len(same) != 0 {
		t.Errorf("%s: identical specs differ: %v %v", d.Name(), same, err)
	}
}

func TestS03_AC5_removedResponsePropertyIsBreaking(t *testing.T) {
	checkDiffer(t, BuiltinDiffer{})
}

func TestS03_AC5_referencesAreExpandedBeforeComparing(t *testing.T) {
	base := `openapi: 3.0.3
paths:
  /a:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema: {$ref: "#/components/schemas/A"}
components:
  schemas:
    A:
      type: object
      properties:
        x: {type: string}
        y: {type: string}
`
	head := replace("        y: {type: string}\n", "")(base)
	ops, err := BuiltinDiffer{}.Diff(context.Background(), []byte(base), []byte(head))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := findOp(ops, "GET", "/a"); !ok || got.Change != ChangeBreaking {
		t.Errorf("a property removed from a shared schema must break the operation that uses it: %+v", ops)
	}
	if len(got(ops)) == 0 {
		t.Error("a breaking change must carry its reason")
	}
}

func got(ops []OpChange) []string {
	if len(ops) == 0 {
		return nil
	}
	return ops[0].Reasons
}

func TestS03_AC5_aDocumentThatIsNotOpenAPIIsAnError(t *testing.T) {
	if _, err := (BuiltinDiffer{}).Diff(context.Background(), []byte("name: x\n"), []byte(specHead)); err == nil {
		t.Error("a YAML file without openapi or swagger is not a spec")
	}
	if _, err := (BuiltinDiffer{}).Diff(context.Background(), []byte(": : :"), []byte(specHead)); err == nil {
		t.Error("broken YAML is an error")
	}
}

func TestS03_AC5_apiBreakingReachesTheOutputAndTheBundle(t *testing.T) {
	dir := apiChangeRepo(t, "")
	e := newEnv("bug/api-change")
	out, _ := e.stage(t, Options{Source: gitSource(dir), APIDiffer: BuiltinDiffer{}})
	if !out.APIBreaking {
		t.Fatal("apiBreaking must be true")
	}
	raw, ok := e.deps.BundleWriter.(interface {
		File(string, string) ([]byte, bool)
	})
	if !ok {
		t.Fatal("fake bundle writer has no File")
	}
	doc, found := raw.File(e.run.ID, ImpactBundleName)
	if !found || !contains2(string(doc), `"apiBreaking":true`) {
		t.Errorf("%s = %s", ImpactBundleName, doc)
	}
}

func TestS03_AC5_removedSpecFileRemovesItsOperations(t *testing.T) {
	repo := newRepo(t, "testdata/api-change/base", "chore/drop-spec", func(d string) { removeFile(t, d, "openapi.yaml") })
	e := newEnv("chore/drop-spec")
	out, _ := e.stage(t, Options{Source: gitSource(repo)})
	if c, ok := opOf(out, "GET", "/orders/{id}"); !ok || c != ChangeRemoved {
		t.Errorf("ops = %+v", out.Impact.APIOperations)
	}
	if !out.APIBreaking {
		t.Error("removing operations is breaking for consumers")
	}
}

func TestS03_AC5_aNewSpecFileAddsItsOperations(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/x\n\ngo 1.23\n")
	repo := newRepo(t, base, "feature/spec", func(d string) { writeFile(t, d, "api/openapi.yaml", specHead) })
	e := newEnv("feature/spec")
	out, _ := e.stage(t, Options{Source: gitSource(repo)})
	if c, ok := opOf(out, "POST", "/orders"); !ok || c != ChangeAdded {
		t.Errorf("ops = %+v", out.Impact.APIOperations)
	}
	if out.APIBreaking {
		t.Error("adding operations is not breaking")
	}
}
