//go:build integration

package seed_test

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
)

const defaultDatabaseURL = "postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable"

// repoRoot is the directory holding scripts/ and db/; the package sits three levels below it.
const repoRoot = "../../.."

var scratchURL string

// TestMain installs db/migrations into a throwaway schema of DATABASE_URL, so the shared database is never seeded or left with tables.
func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		base = defaultDatabaseURL
	}
	schema := fmt.Sprintf("qa_seed_test_%d_%d", os.Getpid(), rand.New(rand.NewSource(time.Now().UnixNano())).Intn(1_000_000))
	u, err := url.Parse(base)
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed_test:", err)
		return 1
	}
	q := u.Query()
	q.Set("options", "-c search_path="+schema)
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	scratchURL = u.String()

	if out, err := psql(base, "CREATE SCHEMA "+schema); err != nil {
		fmt.Fprintf(os.Stderr, "seed_test: cannot reach postgres (make compose-up): %v\n%s", err, out)
		return 1
	}
	defer func() { _, _ = psql(base, "DROP SCHEMA IF EXISTS "+schema+" CASCADE") }()

	root, _ := filepath.Abs(repoRoot)
	cmd := exec.Command(filepath.Join(root, "scripts", "install-schema.sh"))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "DATABASE_URL="+scratchURL)
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "seed_test: install-schema failed: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

func psql(url, sql string) (string, error) {
	cmd := exec.Command("psql", "-X", "-q", "-tA", "-v", "ON_ERROR_STOP=1", "-d", url)
	cmd.Stdin = strings.NewReader(sql)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// freshDB empties every table Run writes and returns a handle on the scratch schema.
func freshDB(t *testing.T) *gorm.DB {
	t.Helper()
	d, err := db.Open(context.Background(), scratchURL, db.WithMaxConns(2))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	g := d.Gorm()
	if err := g.Exec("TRUNCATE " + strings.Join(seed.Tables, ", ") + " CASCADE").Error; err != nil {
		t.Fatal(err)
	}
	return g
}

func column(t *testing.T, g *gorm.DB, sql string) []string {
	t.Helper()
	var out []string
	if err := g.Raw(sql).Scan(&out).Error; err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func TestSeed_AC1_ProjectsMembersAndModelRoutes(t *testing.T) {
	g := freshDB(t)
	if _, err := seed.Run(context.Background(), g, seed.Options{}); err != nil {
		t.Fatal(err)
	}
	if got := column(t, g, "SELECT key FROM qa_projects"); !reflect.DeepEqual(got, []string{"HOS", "LOOM", "OTH"}) {
		t.Fatalf("projects = %v", got)
	}
	members := column(t, g, "SELECT project_id || ':' || subject FROM qa_project_members")
	for _, want := range []string{"p-hos:u-qa", "p-hos:u-appr", "p-hos:u-view", "p-loom:u-loom"} {
		if !contains(members, want) {
			t.Errorf("member %s missing from %v", want, members)
		}
	}
	routes := column(t, g, "SELECT logical || ':' || provider FROM qa_model_routes WHERE project_id IS NULL")
	if len(routes) != 8 {
		t.Fatalf("platform routes = %v, want eight", routes)
	}
	for _, r := range routes {
		if !strings.HasSuffix(r, ":mock") {
			t.Errorf("route %s does not point at provider mock", r)
		}
	}
	if got := column(t, g, "SELECT DISTINCT logical FROM qa_model_routes"); !reflect.DeepEqual(got, sorted(seed.LogicalModels)) {
		t.Errorf("logical models = %v", got)
	}
}

func TestSeed_AC1_SeededRowsMatchTheFixtures(t *testing.T) {
	g := freshDB(t)
	if _, err := seed.Run(context.Background(), g, seed.Options{}); err != nil {
		t.Fatal(err)
	}
	skills := column(t, g, "SELECT skill_key FROM qa_project_skills WHERE project_id = 'p-hos'")
	if !reflect.DeepEqual(skills, sorted(seed.DefaultBasePack)) {
		t.Errorf("p-hos skills = %v", skills)
	}
	if got := column(t, g, "SELECT DISTINCT name || ':' || capabilities::text FROM qa_environments"); len(got) != 1 || !strings.Contains(got[0], `"docker", "redis", "db", "browser"`) {
		t.Errorf("environments = %v", got)
	}
	if got := column(t, g, "SELECT skill_key || ':' || reusable::text FROM qa_test_assets WHERE project_id = 'p-hos'"); !reflect.DeepEqual(got, []string{"gotest-unit:true"}) {
		t.Errorf("assets = %v", got)
	}
	runs := column(t, g, "SELECT id || ':' || status FROM qa_runs")
	if !reflect.DeepEqual(runs, []string{"run-1:pass", "run-fail-1:fail"}) {
		t.Errorf("runs = %v", runs)
	}
	if got := column(t, g, "SELECT run_id || ':' || overall FROM qa_verdicts"); !reflect.DeepEqual(got, []string{"run-1:pass", "run-fail-1:fail"}) {
		t.Errorf("verdicts = %v", got)
	}
	if got := column(t, g, "SELECT ac_id || ':' || skill_key FROM qa_run_cases WHERE run_id = 'run-1'"); !reflect.DeepEqual(got, []string{"AC-1:gotest-unit", "AC-3:gotest-unit"}) {
		t.Errorf("cases = %v", got)
	}
	if got := column(t, g, "SELECT count(*)::text FROM qa_manual_queue"); got[0] != "0" {
		t.Errorf("the seeded runs must not enter the manual queue, got %v", got)
	}
}

func TestSeed_AC2_SecondRunIsAPureUpsert(t *testing.T) {
	g := freshDB(t)
	ctx := context.Background()
	if _, err := seed.Run(ctx, g, seed.Options{}); err != nil {
		t.Fatal(err)
	}
	first, err := seed.RowCounts(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Run(ctx, g, seed.Options{}); err != nil {
		t.Fatalf("second run: %v", err)
	}
	second, err := seed.RowCounts(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("row counts changed: %v -> %v", first, second)
	}
	if first["qa_projects"] != 3 || first["qa_model_routes"] != 8 {
		t.Fatalf("unexpected counts %v", first)
	}
}

func TestSeed_AC2_MinimalThenFullKeepsEveryRowUnique(t *testing.T) {
	g := freshDB(t)
	ctx := context.Background()
	if _, err := seed.Run(ctx, g, seed.Options{Minimal: true}); err != nil {
		t.Fatal(err)
	}
	counts, err := seed.RowCounts(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	if counts["qa_tenants"] != 1 || counts["qa_projects"] != 1 || counts["qa_model_routes"] != 0 || counts["qa_runs"] != 0 {
		t.Fatalf("minimal counts = %v", counts)
	}
	if got := column(t, g, "SELECT subject FROM qa_project_members"); !reflect.DeepEqual(got, []string{"u-admin"}) {
		t.Fatalf("minimal members = %v, want the tenant admin only", got)
	}
	if _, err := seed.Run(ctx, g, seed.Options{}); err != nil {
		t.Fatalf("full run after minimal: %v", err)
	}
}

func TestSeed_AC2_ABasePackFromQAYAMLReplacesTheDefault(t *testing.T) {
	g := freshDB(t)
	if _, err := seed.Run(context.Background(), g, seed.Options{BasePack: []string{"gotest-unit", "manual"}}); err != nil {
		t.Fatal(err)
	}
	if got := column(t, g, "SELECT DISTINCT skill_key FROM qa_project_skills"); !reflect.DeepEqual(got, []string{"gotest-unit", "manual"}) {
		t.Fatalf("skills = %v", got)
	}
}

func sorted(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func contains(in []string, s string) bool {
	for _, v := range in {
		if v == s {
			return true
		}
	}
	return false
}
