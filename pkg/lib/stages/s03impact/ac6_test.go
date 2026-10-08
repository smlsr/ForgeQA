package s03impact

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/code"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestS03_AC6_parsePatch(t *testing.T) {
	patch := `diff --git a/a.go b/a.go
index 111..222 100644
--- a/a.go
+++ b/a.go
@@ -3,0 +4,2 @@ func x()
+one
+two
@@ -10,2 +13 @@
-gone
-more
+kept
diff --git a/new.sql b/new.sql
new file mode 100644
--- /dev/null
+++ b/new.sql
@@ -0,0 +1,2 @@
+CREATE TABLE orders (id int);
+-- comment
diff --git a/old.txt b/old.txt
deleted file mode 100644
--- a/old.txt
+++ /dev/null
@@ -1 +0,0 @@
--- removed sql comment
diff --git a/x.go b/y.go
similarity index 90%
rename from x.go
rename to y.go
`
	files := ParsePatch(patch)
	byPath := map[string]*FilePatch{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	a := byPath["a.go"]
	if a == nil || a.Status != "M" || len(a.Ranges) != 2 || a.Ranges[0] != (LineRange{4, 5}) || a.Ranges[1] != (LineRange{13, 13}) {
		t.Errorf("a.go = %+v", a)
	}
	if len(a.Added) != 3 || len(a.Removed) != 2 {
		t.Errorf("a.go lines: +%d -%d", len(a.Added), len(a.Removed))
	}
	n := byPath["new.sql"]
	if n == nil || !n.Whole() || len(n.Added) != 2 {
		t.Errorf("new.sql = %+v", n)
	}
	o := byPath["old.txt"]
	if o == nil || o.Status != "D" || len(o.Removed) != 1 || o.Removed[0] != "-- removed sql comment" {
		t.Errorf("old.txt = %+v: a removed line that starts with dashes is content, not a header", o)
	}
	r := byPath["y.go"]
	if r == nil || r.Status != "R" || r.OldPath != "x.go" {
		t.Errorf("y.go = %+v", r)
	}
	if len(ParsePatch("")) != 0 {
		t.Error("an empty patch has no files")
	}
}

func TestS03_AC6_extractSeeds(t *testing.T) {
	s := ExtractSeeds("Fix `GetOrder` in internal/api/handler.go. POST /orders must write the orders table; see qa_runs and call Total() from `pkg.Service`. Uses order_total.")
	checks := map[string][]string{
		"files":     {"internal/api/handler.go"},
		"symbols":   {"GetOrder", "Total", "pkg.Service", "order_total"},
		"endpoints": {"POST /orders"},
		"tables":    {"orders", "qa_runs"},
	}
	got := map[string][]string{"files": s.Files, "symbols": s.Symbols, "endpoints": s.Endpoints, "tables": s.Tables}
	for k, want := range checks {
		if !contains(got[k], want...) {
			t.Errorf("%s = %v, want %v", k, got[k], want)
		}
	}
	if contains(s.Symbols, "internal/api/handler.go") {
		t.Errorf("a path is a file seed, not a symbol: %v", s.Symbols)
	}
	if contains(s.Tables, "the") {
		t.Errorf("stopwords are not tables: %v", s.Tables)
	}
	if n := ExtractSeeds("nothing to see").Count(); n != 0 {
		t.Errorf("plain prose has %d seeds", n)
	}
}

func TestS03_AC6_schemaEntitiesFromSQLProtoGraphQLAndORM(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/x\n\ngo 1.23\n")
	writeFile(t, base, "models/order.go", "package models\n\ntype Order struct {\n\tID string `gorm:\"primaryKey\"`\n}\n\nfunc (Order) TableName() string { return \"orders\" }\n\ntype Plain struct{ A string }\n")
	dir := newRepo(t, base, "feature/schema", func(d string) {
		writeFile(t, d, "db/migrations/007_add.sql", "ALTER TABLE public.invoices ADD COLUMN paid bool;\nCREATE UNIQUE INDEX idx_x ON ledger (id);\nCREATE TABLE IF NOT EXISTS refunds (id int);\n")
		writeFile(t, d, "api/orders.proto", "syntax = \"proto3\";\nmessage OrderRequest {}\nenum Status { A = 0; }\nservice Orders {}\n")
		writeFile(t, d, "schema/api.graphql", "type Invoice { id: ID }\ninput InvoiceInput { id: ID }\n")
		writeFile(t, d, "models/order.go", "package models\n\ntype Order struct {\n\tID string `gorm:\"primaryKey\"`\n\tTotal int\n}\n\nfunc (Order) TableName() string { return \"orders\" }\n\ntype Plain struct{ A string }\n")
	})
	e := newEnv("feature/schema")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	want := []string{"Invoice", "InvoiceInput", "Order", "OrderRequest", "Orders", "Status", "invoices", "ledger", "orders", "refunds"}
	if !equalStrings(out.Impact.SchemaEntities, want) {
		t.Errorf("schemaEntities = %v, want %v", out.Impact.SchemaEntities, want)
	}
	if contains(out.Impact.SchemaEntities, "Plain") {
		t.Errorf("a struct that was not touched is not an entity: %v", out.Impact.SchemaEntities)
	}
}

func TestS03_AC6_configKeysFromEnvHelmTerraformAndFlags(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/x\n\ngo 1.23\n")
	dir := newRepo(t, base, "feature/cfg", func(d string) {
		writeFile(t, d, ".env.example", "# comment\nDATABASE_URL=postgres://x\nREDIS_ADDR=localhost\n")
		writeFile(t, d, "deploy/helm/values.yaml", "replicas: 2\nresources:\n  limits:\n    memory: 1Gi\n")
		writeFile(t, d, "infra/main.tf", "variable \"region\" {\n  default = \"eu\"\n}\n")
		writeFile(t, d, "config/flags.json", "{\n  \"new_checkout\": true\n}\n")
		writeFile(t, d, "README.md", "KEY=not a config key\n")
	})
	e := newEnv("feature/cfg")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	for _, want := range []string{"DATABASE_URL", "REDIS_ADDR", "replicas", "memory", "region", "new_checkout"} {
		if !contains(out.Impact.ConfigKeys, want) {
			t.Errorf("configKeys %v lack %s", out.Impact.ConfigKeys, want)
		}
	}
	if contains(out.Impact.ConfigKeys, "KEY") {
		t.Errorf("a README is not a config file: %v", out.Impact.ConfigKeys)
	}
}

func TestS03_AC6_integrationsFromOutboundClients(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/x\n\ngo 1.23\n")
	dir := newRepo(t, base, "feature/int", func(d string) {
		writeFile(t, d, "svc/call.go", "package svc\n\nimport \"net/http\"\n\nfunc Call() { _, _ = http.Get(\"http://x\") }\n")
		writeFile(t, d, "svc/rpc.go", "package svc\n\nimport \"google.golang.org/grpc\"\n\nfunc Dial() { _, _ = grpc.NewClient(\"x\") }\n")
		writeFile(t, d, "svc/stream.go", "package svc\n\n// consumes the redis stream and publishes to kafka\nfunc Pump() {}\n")
		writeFile(t, d, "web/api.ts", "export async function load() { return fetch('/x'); }\n")
		writeFile(t, d, "svc/phone.py", "import pjsip\n\ndef ring():\n    pass\n")
		writeFile(t, d, "svc/speak.java", "class Speak { void say() { new TextToSpeechClient(); } }\n")
		writeFile(t, d, "svc/plain.go", "package svc\n\nfunc Add(a, b int) int { return a + b }\n")
	})
	e := newEnv("feature/int")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if want := []string{"grpc", "http", "kafka", "redis", "sip", "tts"}; !equalStrings(out.Impact.Integrations, want) {
		t.Errorf("integrations = %v, want %v", out.Impact.Integrations, want)
	}
}

func TestS03_AC6_sharedModuleGlobsAreConfigurable(t *testing.T) {
	if got := sharedModules([]string{"pkg/common/a.go", "pkg/lib/x/y.go", "cmd/a/main.go", "libs/core/z.go"}, DefaultSharedModuleGlobs); !equalStrings(got, []string{"pkg/common", "pkg/lib/x"}) {
		t.Errorf("default = %v", got)
	}
	if got := sharedModules([]string{"libs/core/z.go", "pkg/common/a.go"}, []string{"libs/**"}); !equalStrings(got, []string{"libs/core"}) {
		t.Errorf("custom = %v", got)
	}
}

func TestS03_AC6_globMatching(t *testing.T) {
	for _, c := range []struct {
		glob, name string
		want       bool
	}{
		{"cmd/billing/**", "cmd/billing/main.go", true},
		{"cmd/billing/**", "cmd/billing", false},
		{"cmd/billing/**", "cmd/billing2/main.go", false},
		{"**/api/**", "svc/api/x.yaml", true},
		{"src/*.js", "src/a/b.js", false},
		{"*.sql", "db/migrations/1.sql", true},
		{"src/voice", "src/voice/a.js", true},
		{"src/voice/", "src/voicemail/a.js", false},
	} {
		if got := globMatch(c.glob, c.name); got != c.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", c.glob, c.name, got, c.want)
		}
	}
}

func TestS03_AC6_nextAppFileRoutes(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "package.json", `{"dependencies":{"next":"14.0.0"}}`)
	writeFile(t, base, "components/Card.tsx", "export function Card() { return <div/>; }\n")
	writeFile(t, base, "pages/index.tsx", "import { Card } from '../components/Card';\nexport default function Home() { return <Card/>; }\n")
	writeFile(t, base, "pages/about.tsx", "export default function About() { return <p/>; }\n")
	dir := newRepo(t, base, "feature/card", func(d string) {
		writeFile(t, d, "components/Card.tsx", "export function Card() { return <section/>; }\n")
	})
	e := newEnv("feature/card")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if !equalStrings(out.Impact.UIRoutes, []string{"/"}) {
		t.Errorf("uiRoutes = %v, want only the page that renders Card", out.Impact.UIRoutes)
	}
}

func TestS03_AC6_symbolIndexIsCachedAcrossRuns(t *testing.T) {
	dir := apiChangeRepo(t, "")
	store := fakes.NewObjectStore()
	counting := &countingParser{Parser: code.DefaultParser()}
	for i := 0; i < 2; i++ {
		e := newEnv("bug/api-change")
		e.deps.ObjectStore = store
		e.stage(t, Options{Source: gitSource(dir), Parser: counting})
		if i == 0 {
			if counting.parsed == 0 {
				t.Fatal("the cold run parsed nothing")
			}
			counting.mark = counting.parsed
		}
	}
	if counting.parsed != counting.mark {
		t.Errorf("the warm run parsed %d more files; it must read the cached index", counting.parsed-counting.mark)
	}
	page, _ := store.List(context.Background(), "code-index/p-hos/", "")
	if len(page.Items) != 1 {
		t.Errorf("cache objects = %+v", page.Items)
	}
}

type countingParser struct {
	code.Parser
	parsed, mark int
}

func (c *countingParser) Parse(l code.Language, p string, src []byte) (code.FileIndex, error) {
	c.parsed++
	return c.Parser.Parse(l, p, src)
}

func TestS03_AC6_gitSourceReadsRenamesAndDeletes(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/x\n\ngo 1.23\n")
	writeFile(t, base, "a/old.go", "package a\n\nfunc One() int {\n\treturn 1\n}\n\nfunc Two() int {\n\treturn 2\n}\n")
	writeFile(t, base, "gone.go", "package a\n\nfunc Gone() {}\n")
	dir := newRepo(t, base, "feature/mv", func(d string) {
		removeFile(t, d, "gone.go")
		git(t, d, "mv", "a/old.go", "a/new.go")
		editFile(t, d, "a/new.go", "return 2", "return 22")
	})
	ws, err := GitSource{Dir: dir, BaseRef: "main"}.Open(context.Background(), newEnv("feature/mv").runContext())
	if err != nil {
		t.Fatal(err)
	}
	if !ws.DiffAvailable || ws.Commit == "" || ws.BaseFile == nil {
		t.Fatalf("ws = %+v", ws)
	}
	if data, ok := ws.BaseFile("a/old.go"); !ok || !strings.Contains(string(data), "return 2") {
		t.Errorf("BaseFile(a/old.go) = %q, %v", data, ok)
	}
	if _, ok := ws.BaseFile("a/new.go"); ok {
		t.Error("a file that did not exist at the merge base has no base content")
	}
	e := newEnv("feature/mv")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if !contains(out.Impact.Symbols, "Two") || contains(out.Impact.Symbols, "One") {
		t.Errorf("symbols = %v: only the edited function of the renamed file changed", out.Impact.Symbols)
	}
	if !contains(out.Impact.Files, "gone.go", "a/new.go") {
		t.Errorf("files = %v: a deleted file is still an impacted file", out.Impact.Files)
	}
}

func TestS03_AC6_namesOnlyDiffMarksEverySymbolChanged(t *testing.T) {
	dir := apiChangeRepo(t, "")
	src := SourceFunc(func(ctx context.Context, rc *pipeline.RunContext) (Workspace, error) {
		ws, err := gitSource(dir).Open(ctx, rc)
		ws.Patch = ""
		ws.Files = []common.ChangedFile{{Path: "internal/api/handler.go", Status: "modified"}}
		return ws, err
	})
	e := newEnv("bug/api-change")
	out, _ := e.stage(t, Options{Source: src})
	if !contains(out.Impact.Symbols, "GetOrder", "routes", "Serve") {
		t.Errorf("symbols = %v", out.Impact.Symbols)
	}
}

func TestS03_AC6_liveOpenAPIFeedsAreaTags(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/x\n\ngo 1.23\n")
	writeFile(t, base, "svc/handler.go", "package svc\n\nfunc Handle() { _ = \"/orders/\" }\n")
	dir := newRepo(t, base, "feature/live", func(d string) {})
	e := newEnv("")
	e.run.Ref = nil
	e.ticket = ticket("Look at GET /orders/{id}")
	var fetched string
	out, _ := e.stage(t, Options{
		Source: gitSource(dir),
		Areas:  staticAreas([]AreaRule{{Slug: "orders", OpenAPITags: []string{"orders"}}}),
		EnvURL: func(context.Context, *pipeline.RunContext) string { return "http://env.test/" },
		Fetch: func(_ context.Context, url string) ([]byte, error) {
			fetched = url
			return []byte(specHead), nil
		},
	})
	if fetched != "http://env.test/openapi.json" {
		t.Errorf("fetched %q", fetched)
	}
	if len(out.Areas.Applied) != 1 || out.Areas.Applied[0].Area != "orders" {
		t.Errorf("areas = %+v: the live spec's tag for the ticket's endpoint must match", out.Areas)
	}
	if !contains(out.Impact.Files, "svc/handler.go") {
		t.Errorf("files = %v: ripgrep or the Go search finds the endpoint's literal path", out.Impact.Files)
	}
}

func TestS03_NFR1_fiftyThousandLines(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/big\n\ngo 1.23\n")
	for i := 0; i < 500; i++ {
		var b strings.Builder
		fmt.Fprintf(&b, "package p%d\n\n", i%20)
		for j := 0; j < 10; j++ {
			fmt.Fprintf(&b, "func F%d_%d(x int) int {\n\ty := x + %d\n\tif y > 3 {\n\t\ty = G%d(y)\n\t}\n\t// padding\n\t// padding\n\t// padding\n\treturn y\n}\n\n", i, j, j, (i+1)%500)
		}
		for b.Len() < 100*30 {
			b.WriteString("// filler\n")
		}
		writeFile(t, base, fmt.Sprintf("p%d/f%d.go", i%20, i), b.String())
	}
	dir := newRepo(t, base, "feature/big", func(d string) {
		editFile(t, d, "p0/f0.go", "y := x + 0", "y := x + 100")
	})
	e := newEnv("feature/big")
	start := time.Now()
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if d := time.Since(start); d > 90*time.Second {
		t.Errorf("cold analysis of ~50k lines took %s, want at most 5 minutes cold and 90 s warm", d)
	}
	if !contains(out.Impact.Symbols, "F0_0") {
		t.Errorf("symbols = %v", out.Impact.Symbols)
	}
}
