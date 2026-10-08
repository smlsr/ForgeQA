package inventory_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const mono = "testdata/mono"

var goTestFunc = regexp.MustCompile(`(?m)^func ((?:Test|Benchmark)\w+)\(`)

func TestInventory_AC1_GoServiceEntriesAnnotationsKindsAndRows(t *testing.T) {
	src := load(t, mono, "go-service")
	r := newRig(t, inventory.Config{Source: src})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}

	for file, body := range src.files {
		if !strings.HasSuffix(file, "_test.go") {
			continue
		}
		for _, m := range goTestFunc.FindAllStringSubmatch(body, -1) {
			e := byName(t, res.Index, file, m[1])
			if e.Framework != inventory.FrameworkGoTest {
				t.Errorf("%s framework = %s, want gotest", e.ID, e.Framework)
			}
		}
	}

	stored := byName(t, res.Index, "service_test.go", "TestService_OrderIsStored")
	if !reflect.DeepEqual(stored.ACRefs, []string{"AC-1"}) {
		t.Errorf("acRefs of the @ac AC-1 test = %v, want [AC-1]", stored.ACRefs)
	}
	total := byName(t, res.Index, "service_test.go", "TestService_TotalIncludesTax")
	if !reflect.DeepEqual(total.ACRefs, []string{"AC-2", "AC-3"}) || !reflect.DeepEqual(total.Areas, []string{"orders"}) {
		t.Errorf("acRefs = %v areas = %v, want [AC-2 AC-3] and [orders]", total.ACRefs, total.Areas)
	}
	if got := byName(t, res.Index, "service_test.go", "TestService_OrderIsStored").Kind; got != inventory.KindUnit {
		t.Errorf("root test kind = %s, want unit", got)
	}
	for _, name := range []string{"TestCache_SurvivesRestart", "TestCache_Eviction"} {
		if k := byName(t, res.Index, "test/redis/cache_test.go", name).Kind; k != inventory.KindIntegration {
			t.Errorf("%s kind = %s, want integration (file under test/redis/)", name, k)
		}
	}
	if k := byName(t, res.Index, "store_integration_test.go", "TestStore_Postgres").Kind; k != inventory.KindIntegration {
		t.Errorf("build-tagged test kind = %s, want integration", k)
	}
	if k := byName(t, res.Index, "service_test.go", "BenchmarkTotal").Kind; k != inventory.KindPerf {
		t.Errorf("benchmark kind = %s, want perf", k)
	}
	if got := byName(t, res.Index, "test/redis/cache_test.go", "TestCache_SurvivesRestart").ACRefs; !reflect.DeepEqual(got, []string{"AC-5"}) {
		t.Errorf("`AC-5:` comment acRefs = %v, want [AC-5]", got)
	}
	if got := byName(t, res.Index, "test/redis/cache_test.go", "TestCache_Eviction"); got.Ticket != "FQA-77" || !contains(got.Tags, "slow") {
		t.Errorf("@ticket / @tag not read: ticket %q tags %v", got.Ticket, got.Tags)
	}

	rows := r.store.Rows(project.ID)
	if len(rows) != 3 {
		t.Fatalf("qa_inventory_files rows = %d, want 3 (one per test file): %+v", len(rows), rows)
	}
	kinds := map[string]inventory.Kind{}
	for _, row := range rows {
		kinds[row.Path] = row.Kind
		if !row.LastSeenAt.Equal(r.clock.Now()) {
			t.Errorf("%s last_seen_at = %v, want the build time", row.Path, row.LastSeenAt)
		}
	}
	want := map[string]inventory.Kind{"service_test.go": inventory.KindUnit, "test/redis/cache_test.go": inventory.KindIntegration, "store_integration_test.go": inventory.KindIntegration}
	if !reflect.DeepEqual(kinds, want) {
		t.Errorf("row kinds = %v, want %v", kinds, want)
	}

	if _, err := r.b.Build(context.Background(), project, "c1", nil); err != nil {
		t.Fatal(err)
	}
	if again := r.store.Rows(project.ID); len(again) != 3 {
		t.Errorf("rows after a second build = %d, want 3: upsert is by path", len(again))
	}
}

func TestInventory_AC1_AcMapUsesTicketAnnotationOrTheRunsTicketForChangedFiles(t *testing.T) {
	src := load(t, mono, "go-service")
	r := newRig(t, inventory.Config{Source: src})
	if _, err := r.b.Build(context.Background(), project, "c1", nil); err != nil {
		t.Fatal(err)
	}
	for _, row := range r.store.Rows(project.ID) {
		if len(row.ACs) != 0 {
			t.Errorf("%s has AC links %v although no ticket is known", row.Path, row.ACs)
		}
	}

	_, err := r.b.BuildRequest(context.Background(), inventory.Request{
		Project: project, Ref: "c2", ChangedFiles: []string{"test/redis/cache_test.go"}, TicketRef: "FQA-9",
	})
	if err != nil {
		t.Fatal(err)
	}
	links := map[string][]inventory.ACLink{}
	for _, row := range r.store.Rows(project.ID) {
		links[row.Path] = row.ACs
	}
	if want := []inventory.ACLink{{ACID: "AC-5", TicketRef: "FQA-9"}}; !reflect.DeepEqual(links["test/redis/cache_test.go"], want) {
		t.Errorf("changed file links = %v, want %v", links["test/redis/cache_test.go"], want)
	}
	if len(links["service_test.go"]) != 0 {
		t.Errorf("an unchanged file got links %v from the run's ticket", links["service_test.go"])
	}
}

func TestInventory_AC2_WebAppVitestAndPlaywright(t *testing.T) {
	src := load(t, mono, "web-app")
	r := newRig(t, inventory.Config{Source: src})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	unit := byName(t, res.Index, "src/app.test.jsx", "web-app routes > @ac AC-1 / renders the Home panel")
	if unit.Framework != inventory.FrameworkVitest || unit.Kind != inventory.KindUnit {
		t.Errorf("vitest entry = %s/%s, want vitest/unit", unit.Framework, unit.Kind)
	}
	if !reflect.DeepEqual(unit.ACRefs, []string{"AC-1"}) {
		t.Errorf("vitest acRefs = %v", unit.ACRefs)
	}
	if got := byName(t, res.Index, "src/app.test.jsx", "web-app routes > settings renders the retry field").ACRefs; !reflect.DeepEqual(got, []string{"AC-4"}) {
		t.Errorf("annotation inside the test body acRefs = %v, want [AC-4]", got)
	}
	spec := byName(t, res.Index, "e2e/orders.spec.ts", "orders > orders list [AC-2]")
	if spec.Framework != inventory.FrameworkPlaywright || spec.Kind != inventory.KindE2E || !contains(spec.Tags, "ui") {
		t.Errorf("playwright entry = %s/%s tags %v, want playwright/e2e with the ui tag", spec.Framework, spec.Kind, spec.Tags)
	}
	if !reflect.DeepEqual(spec.ACRefs, []string{"AC-2"}) {
		t.Errorf("'orders list [AC-2]' acRefs = %v, want [AC-2]", spec.ACRefs)
	}
	if k := byName(t, res.Index, "e2e/orders.spec.ts", "orders export").Kind; k != inventory.KindE2E {
		t.Errorf("test.skip entry kind = %s, want e2e", k)
	}
}

func TestInventory_AC3_OnlyChangedFilesAreParsedAndTheNewCommitIsCached(t *testing.T) {
	src := load(t, mono, "")
	parser := newCounting()
	r := newRig(t, inventory.Config{Source: src, Parser: parser})
	ctx := context.Background()

	first, err := r.b.Build(ctx, project, "C1", nil)
	if err != nil {
		t.Fatal(err)
	}
	total := int(parser.calls.Load())
	if first.Stats.Incremental || first.Stats.Parsed != total || total < 10 {
		t.Fatalf("first build stats %+v, parser calls %d: want a full build over every test file", first.Stats, total)
	}
	if _, _, err := r.cache.Get(ctx, inventory.CacheKey(project.TenantID, project.ID, "C1")); err != nil {
		t.Fatalf("index of C1 not cached: %v", err)
	}

	src.files["go-service/service_test.go"] += "\n// @ac AC-9\nfunc TestService_Added(t *testing.T) {}\n"
	src.files["py-service/tests/test_pricing.py"] = strings.Replace(src.files["py-service/tests/test_pricing.py"], "test_refund_is_negative", "test_refund_is_signed", 1)
	parser.calls.Store(0)
	parser.files = nil
	second, err := r.b.Build(ctx, project, "C2", []string{"go-service/service_test.go", "py-service/tests/test_pricing.py"})
	if err != nil {
		t.Fatal(err)
	}
	if got := parser.calls.Load(); got != 2 {
		t.Fatalf("parser calls for a 2-file change = %d (%v), want 2", got, parser.files)
	}
	if !second.Stats.Incremental || second.Stats.Parsed != 2 {
		t.Errorf("stats = %+v, want incremental with 2 parsed", second.Stats)
	}
	if second.Index.BaseCommit != "C1" || second.Index.Commit != "C2" {
		t.Errorf("index commits = %s from %s", second.Index.Commit, second.Index.BaseCommit)
	}
	byName(t, second.Index, "go-service/service_test.go", "TestService_Added")
	byName(t, second.Index, "py-service/tests/test_pricing.py", "TestRefunds::test_refund_is_signed")
	if len(second.Index.Entries) != len(first.Index.Entries)+1 {
		t.Errorf("entries = %d, want %d: the rest comes from the cache", len(second.Index.Entries), len(first.Index.Entries)+1)
	}
	if _, _, err := r.cache.Get(ctx, inventory.CacheKey(project.TenantID, project.ID, "C2")); err != nil {
		t.Errorf("cache for C2 not written: %v", err)
	}

	delete(src.files, "go-service/test/redis/cache_test.go")
	parser.calls.Store(0)
	third, err := r.b.Build(ctx, project, "C3", []string{"go-service/test/redis/cache_test.go", "go-service/README.md"})
	if err != nil {
		t.Fatal(err)
	}
	if third.Stats.Removed != 1 || third.Stats.Parsed != 0 || parser.calls.Load() != 0 {
		t.Errorf("deleted file: stats %+v parser calls %d, want 1 removed and nothing parsed", third.Stats, parser.calls.Load())
	}
	for _, f := range filesOf(third.Index) {
		if f == "go-service/test/redis/cache_test.go" {
			t.Error("deleted file is still indexed")
		}
	}
	for _, row := range r.store.Rows(project.ID) {
		if row.Path == "go-service/test/redis/cache_test.go" {
			t.Error("deleted file still has a qa_inventory_files row")
		}
	}

	parser.calls.Store(0)
	again, err := r.b.Build(ctx, project, "C3", nil)
	if err != nil {
		t.Fatal(err)
	}
	if parser.calls.Load() != 0 || !again.Stats.CacheHit {
		t.Errorf("rebuild of a cached commit parsed %d files, stats %+v, want a cache hit", parser.calls.Load(), again.Stats)
	}

	parser.calls.Store(0)
	forced, err := r.b.BuildRequest(ctx, inventory.Request{Project: project, Ref: "C3", Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if forced.Stats.Incremental || int(parser.calls.Load()) != forced.Stats.Parsed || forced.Stats.Parsed < 10 {
		t.Errorf("forced build stats %+v, calls %d, want a full parse", forced.Stats, parser.calls.Load())
	}
}

func TestInventory_AC3_ChangedConfigReparsesItsPackageAndDiffComesFromTheScm(t *testing.T) {
	src := load(t, mono, "")
	parser := newCounting()
	diffs := 0
	r := newRig(t, inventory.Config{Source: src, Parser: parser, Diff: func(_ context.Context, base, head string) (common.DiffResult, error) {
		diffs++
		if base != "C1" || head != "C2" {
			t.Errorf("diff asked for %s..%s", base, head)
		}
		return common.DiffResult{Files: []common.ChangedFile{
			{Path: "jest-lib/package.json", Status: "modified"},
			{Path: "node_modules/x/y.test.js", Status: "added"},
			{Path: "README.md", Status: "modified"},
		}}, nil
	}})
	ctx := context.Background()
	if _, err := r.b.Build(ctx, project, "C1", nil); err != nil {
		t.Fatal(err)
	}
	parser.calls.Store(0)
	parser.files = nil
	src.files["jest-lib/package.json"] = `{ "devDependencies": { "vitest": "^2.0.0" } }`
	res, err := r.b.Build(ctx, project, "C2", nil)
	if err != nil {
		t.Fatal(err)
	}
	if diffs != 1 {
		t.Errorf("scm diff calls = %d, want 1", diffs)
	}
	if !reflect.DeepEqual(parser.files, []string{"jest-lib/src/sum.test.ts"}) {
		t.Errorf("re-parsed %v, want only the test file of the package whose config changed", parser.files)
	}
	if fw := byName(t, res.Index, "jest-lib/src/sum.test.ts", "sum > adds [AC-1]").Framework; fw != inventory.FrameworkVitest {
		t.Errorf("framework after the config change = %s, want vitest", fw)
	}
}

func TestInventory_AC3_NoCacheMeansFullBuildAndSymbolsFromTheCodeIndex(t *testing.T) {
	src := load(t, mono, "go-service")
	ci := fakes.NewCodeIndex().
		Define(common.CodeSymbol{Name: "NewService", Kind: "func", File: "orders/service.go", Line: 3}).
		Define(common.CodeSymbol{Name: "Total", Kind: "func", File: "orders/total.go", Line: 3})
	parser := newCounting()
	b, err := inventory.New(inventory.Config{Source: src, Store: inventory.NewMemStore(), Parser: parser, CodeIndex: symbolsAt{ci}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		res, err := b.Build(context.Background(), project, "c", []string{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Stats.Incremental {
			t.Error("a build without a cache must not be incremental")
		}
	}
	if parser.calls.Load() != 6 {
		t.Errorf("parser calls = %d, want 3 files twice", parser.calls.Load())
	}
	res, _ := b.Build(context.Background(), project, "c", nil)
	e := byName(t, res.Index, "service_test.go", "TestService_TotalIncludesTax")
	if !reflect.DeepEqual(e.SymbolsReferenced, []string{"Total", "example.com/go-service/orders"}) {
		t.Errorf("symbols = %v, want the import and the call resolved by the code index", e.SymbolsReferenced)
	}
}

// symbolsAt answers Symbols for any ref from a fixture graph.
type symbolsAt struct{ *fakes.CodeIndex }

func (s symbolsAt) Symbols(ctx context.Context, _ string) ([]common.CodeSymbol, error) {
	var out []common.CodeSymbol
	for _, f := range []string{"orders/service.go", "orders/total.go"} {
		syms, err := s.CodeIndex.Symbols(ctx, f)
		if err != nil {
			return nil, err
		}
		out = append(out, syms...)
	}
	return out, nil
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestInventory_NewValidatesItsInputs(t *testing.T) {
	if _, err := inventory.New(inventory.Config{Store: inventory.NewMemStore()}); err == nil {
		t.Error("New without a source succeeded")
	}
	if _, err := inventory.New(inventory.Config{Source: inventory.FromFS(os.DirFS("."))}); err == nil {
		t.Error("New without a store succeeded")
	}
	b, _ := inventory.New(inventory.Config{Source: inventory.FromFS(os.DirFS(mono)), Store: inventory.NewMemStore()})
	if _, err := b.Build(context.Background(), inventory.Project{}, "c", nil); err == nil {
		t.Error("Build without a project succeeded")
	}
}

// failingParser fails on the files in bad and parses the rest.
type failingParser struct {
	inner inventory.Parser
	bad   map[string]bool
}

func (f *failingParser) Parse(file string, src []byte) (inventory.Parsed, error) {
	if f.bad[file] {
		return inventory.Parsed{}, errors.New("syntax error")
	}
	return f.inner.Parse(file, src)
}

func TestInventory_AC3_ParseErrorKeepsTheStoredRowAndLinks(t *testing.T) {
	const broken = "go-service/service_test.go"
	src := load(t, mono, "")
	parser := &failingParser{inner: inventory.NewParser(), bad: map[string]bool{}}
	r := newRig(t, inventory.Config{Source: src, Parser: parser})
	ctx := context.Background()

	src.files[broken] += "\n// @ac AC-9\n// @ticket FQA-9\nfunc TestService_Linked(t *testing.T) {}\n"
	if _, err := r.b.Build(ctx, project, "C1", nil); err != nil {
		t.Fatal(err)
	}
	before := rowOf(r.store.Rows(project.ID), broken)
	if before == nil || len(before.ACs) == 0 {
		t.Fatalf("setup: %s has no row with AC links: %+v", broken, before)
	}

	parser.bad[broken] = true
	incr, err := r.b.Build(ctx, project, "C2", []string{broken})
	if err != nil {
		t.Fatal(err)
	}
	if incr.Stats.Removed != 0 {
		t.Errorf("incremental build stats %+v, want nothing removed for a file that still exists", incr.Stats)
	}
	after := rowOf(r.store.Rows(project.ID), broken)
	if after == nil {
		t.Fatalf("a parse error deleted the qa_inventory_files row of %s", broken)
	}
	if !reflect.DeepEqual(after.ACs, before.ACs) {
		t.Errorf("AC links of %s changed from %v to %v", broken, before.ACs, after.ACs)
	}

	if _, err := r.b.BuildRequest(ctx, inventory.Request{Project: project, Ref: "C3", Full: true}); err != nil {
		t.Fatal(err)
	}
	if rowOf(r.store.Rows(project.ID), broken) == nil {
		t.Errorf("a parse error in a full rebuild deleted the row of %s", broken)
	}

	parser.bad[broken] = false
	delete(src.files, broken)
	gone, err := r.b.Build(ctx, project, "C4", []string{broken})
	if err != nil {
		t.Fatal(err)
	}
	if gone.Stats.Removed != 1 || rowOf(r.store.Rows(project.ID), broken) != nil {
		t.Errorf("a deleted file must still lose its row: stats %+v", gone.Stats)
	}
}

func TestInventory_AC5_FileHeaderACRefsReachEveryTestAndRow(t *testing.T) {
	src := &mapSource{files: map[string]string{
		"hdr_test.go": "// @ac AC-4, AC-6\n// @ticket FQA-9\npackage hdr\n\nfunc TestPlain(t *testing.T) {}\n\n// @ac AC-1\nfunc TestOwn(t *testing.T) {}\n",
	}}
	r := newRig(t, inventory.Config{Source: src})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := byName(t, res.Index, "hdr_test.go", "TestPlain").ACRefs; !reflect.DeepEqual(got, []string{"AC-4", "AC-6"}) {
		t.Errorf("header-only @ac acRefs = %v, want [AC-4 AC-6]", got)
	}
	if got := byName(t, res.Index, "hdr_test.go", "TestOwn").ACRefs; !reflect.DeepEqual(got, []string{"AC-1", "AC-4", "AC-6"}) {
		t.Errorf("header and own @ac acRefs = %v, want [AC-1 AC-4 AC-6]", got)
	}
	row := rowOf(r.store.Rows(project.ID), "hdr_test.go")
	if row == nil || len(row.ACs) != 3 {
		t.Fatalf("qa_inventory_ac_map links of hdr_test.go = %+v, want AC-1, AC-4, AC-6 under FQA-9", row)
	}
}

func rowOf(rows []inventory.FileRow, file string) *inventory.FileRow {
	for i := range rows {
		if rows[i].Path == file {
			return &rows[i]
		}
	}
	return nil
}
