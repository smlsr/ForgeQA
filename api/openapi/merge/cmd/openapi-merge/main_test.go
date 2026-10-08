package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const empty = "openapi: 3.1.0\ninfo: { title: t, version: \"1\" }\npaths: {}\n"

func core(fields string) string {
	return `openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /v1/items:
    get:
      operationId: listItems
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                type: object
                required: [items]
                properties:
                  items:
                    type: array
                    items:
                      type: object
                      properties:
` + fields
}

const (
	fieldID   = "                        id: { type: string }\n"
	fieldName = "                        name: { type: string }\n"
	fieldNew  = "                        color: { type: string }\n"
)

func tree(t *testing.T, coreYAML string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "api", "openapi")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "cmd", "qa-api", "openapi"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"forge-qa.yaml": coreYAML, "forge-qa-console.yaml": empty, "forge-qa-manual.yaml": empty, "forge-qa-ext.yaml": empty,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func runCLI(args ...string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = run(args, &o, &e)
	return code, o.String(), e.String()
}

func TestOpenAPI_AC4_CheckFailsOnARemovedFieldAndNamesPathAndField(t *testing.T) {
	base := tree(t, core(fieldID+fieldName))
	next := tree(t, core(fieldID))
	if code, _, errOut := runCLI("-root", next); code != 0 {
		t.Fatalf("generate: %d %s", code, errOut)
	}
	code, _, errOut := runCLI("-root", next, "-check", "-base-root", base)
	if code == 0 {
		t.Fatal("make openapi-check must fail when a response field is removed")
	}
	if !strings.Contains(errOut, "GET /v1/items: response 200: field items[].name removed") {
		t.Errorf("stderr does not name the path and field:\n%s", errOut)
	}
}

func TestOpenAPI_AC4_CheckPassesOnAnAdditiveField(t *testing.T) {
	base := tree(t, core(fieldID+fieldName))
	next := tree(t, core(fieldID+fieldName+fieldNew))
	if code, _, errOut := runCLI("-root", next); code != 0 {
		t.Fatalf("generate: %d %s", code, errOut)
	}
	code, out, errOut := runCLI("-root", next, "-check", "-base-root", base)
	if code != 0 {
		t.Fatalf("an additive field must pass: %d\n%s", code, errOut)
	}
	if !strings.Contains(out, "openapi-check: ok") {
		t.Errorf("stdout = %q", out)
	}
}

func TestOpenAPI_AC4_CheckFailsWhenTheEmbeddedFileIsStale(t *testing.T) {
	root := tree(t, core(fieldID))
	if code, _, errOut := runCLI("-root", root); code != 0 {
		t.Fatalf("generate: %d %s", code, errOut)
	}
	if code, _, _ := runCLI("-root", root, "-check"); code != 0 {
		t.Fatal("a fresh generated file must pass")
	}
	if err := os.WriteFile(filepath.Join(root, "api", "openapi", "forge-qa.yaml"), []byte(core(fieldID+fieldName)), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runCLI("-root", root, "-check")
	if code == 0 || !strings.Contains(errOut, "differs from the merged api/openapi files") {
		t.Errorf("a changed YAML without regeneration must fail: %d %s", code, errOut)
	}
}

func TestOpenAPI_AC4_UnknownBaseRefSkipsTheBreakingCheck(t *testing.T) {
	root := tree(t, core(fieldID))
	if code, _, errOut := runCLI("-root", root); code != 0 {
		t.Fatalf("generate: %d %s", code, errOut)
	}
	code, out, errOut := runCLI("-root", root, "-check", "-base", "origin/NoSuchBranch")
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	if !strings.Contains(out, "breaking-change check skipped") {
		t.Errorf("stdout = %q", out)
	}
}
