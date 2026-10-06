package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const repoSchemas = "../../schemas"

// renamedTicket is Ticket after someone renamed a field and forgot to regenerate.
type renamedTicket struct {
	Title string `json:"title" desc:"One-line ticket title."`
}

func TestSchemagen_AC5_noDrift(t *testing.T) {
	drift, err := Drift(repoSchemas, common.Schemas())
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("schemas/ drifted from pkg/common; %s\n%s", regenerate, strings.Join(drift, "\n"))
	}
}

func TestSchemagen_AC5_renamedFieldFailsNamingFile(t *testing.T) {
	specs := common.Schemas()
	for i := range specs {
		if specs[i].File == "ticket.json" {
			specs[i].Type = reflect.TypeFor[renamedTicket]()
		}
	}
	drift, err := Drift(repoSchemas, specs)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 1 || drift[0] != "schemas/ticket.json: out of date" {
		t.Fatalf("want exactly schemas/ticket.json reported, got %v", drift)
	}
}

func TestSchemagen_AC5_checkFlagExitCodes(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-check", "-out", repoSchemas}, &out, &errOut); code != 0 {
		t.Fatalf("clean tree: exit %d: %s", code, errOut.String())
	}

	dir := copySchemas(t)
	ticket := filepath.Join(dir, "ticket.json")
	body, err := os.ReadFile(ticket)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ticket, bytes.Replace(body, []byte(`"summary"`), []byte(`"title"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "verdict.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "orphan.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	code := run([]string{"-check", "-out", dir}, &out, &errOut)
	if code != 1 {
		t.Fatalf("drifted tree: exit %d, want 1", code)
	}
	for _, want := range []string{"/ticket.json: out of date", "/verdict.json: missing", "/orphan.json: no Go type generates it", "go run ./tools/schemagen"} {
		if !strings.Contains(errOut.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut.String())
		}
	}
	if strings.Contains(errOut.String(), "bundle.json") {
		t.Errorf("an unchanged file was reported:\n%s", errOut.String())
	}
}

func TestSchemagen_writeRepairsDrift(t *testing.T) {
	dir := copySchemas(t)
	if err := os.WriteFile(filepath.Join(dir, "ticket.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"-out", dir}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if code := run([]string{"-check", "-out", dir}, &out, &errOut); code != 0 {
		t.Fatalf("still drifted after regeneration: %s", errOut.String())
	}
}

func TestSchemagen_outputIsDeterministic(t *testing.T) {
	for _, s := range common.Schemas() {
		a, err := Generate(s)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Generate(s)
		if !bytes.Equal(a, b) {
			t.Fatalf("%s: two generations differ", s.File)
		}
		if !bytes.HasSuffix(a, []byte("}\n")) {
			t.Fatalf("%s: no trailing newline", s.File)
		}
	}
}

func TestSchemagen_schemasAreDraft2020WithIDs(t *testing.T) {
	for _, s := range common.Schemas() {
		body, err := Generate(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`"$schema": "https://json-schema.org/draft/2020-12/schema"`, `"$id": "` + idPrefix + s.File + `"`} {
			if !bytes.Contains(body, []byte(want)) {
				t.Errorf("%s lacks %s", s.File, want)
			}
		}
	}
}

func TestSchemagen_missingDescriptionIsAnErrorNamingTheField(t *testing.T) {
	type noDesc struct {
		Name string `json:"name" desc:"has one"`
		Age  int    `json:"age"`
	}
	_, err := Generate(common.SchemaSpec{File: "x.json", Type: reflect.TypeFor[noDesc]()})
	if err == nil || !strings.Contains(err.Error(), "noDesc.Age") || !strings.Contains(err.Error(), "desc") {
		t.Fatalf("got %v", err)
	}
}

func TestSchemagen_unsupportedTypeIsAnError(t *testing.T) {
	type bad struct {
		Ch chan int `json:"ch" desc:"channels cannot be schemas"`
	}
	if _, err := Generate(common.SchemaSpec{File: "x.json", Type: reflect.TypeFor[bad]()}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestSchemagen_requiredFollowsOmitempty(t *testing.T) {
	type sample struct {
		A string   `json:"a" desc:"required"`
		B string   `json:"b,omitempty" desc:"optional"`
		C *string  `json:"c,omitempty" desc:"optional pointer"`
		D []string `json:"d" minItems:"1" desc:"required array"`
		E string   `json:"-" desc:"skipped"`
	}
	body, err := Generate(common.SchemaSpec{File: "x.json", Type: reflect.TypeFor[sample]()})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Required   []string                  `json:"required"`
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc.Required, []string{"a", "d"}) {
		t.Fatalf("required = %v, want [a d]", doc.Required)
	}
	if _, ok := doc.Properties["E"]; ok || len(doc.Properties) != 4 {
		t.Fatalf("properties = %v; json:\"-\" fields must be skipped", doc.Properties)
	}
	if doc.Properties["d"]["minItems"] != float64(1) || doc.Properties["c"]["type"] != "string" {
		t.Fatalf("constraints or pointer types lost: %v", doc.Properties)
	}
}

func TestSchemagen_fixturesNeverOverwrite(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "valid", "ticket.json")
	if err := os.MkdirAll(filepath.Dir(keep), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keep, []byte("hand written"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := WriteFixtures(dir, repoSchemas, common.Schemas())
	if err != nil {
		t.Fatal(err)
	}
	if want := 2*len(common.Schemas()) - 1; n != want {
		t.Fatalf("created %d fixtures, want %d", n, want)
	}
	if b, _ := os.ReadFile(keep); string(b) != "hand written" {
		t.Fatalf("existing fixture was overwritten: %s", b)
	}
	n, err = WriteFixtures(dir, repoSchemas, common.Schemas())
	if err != nil || n != 0 {
		t.Fatalf("second run created %d fixtures, err %v", n, err)
	}
}

func copySchemas(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(repoSchemas)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(repoSchemas, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
