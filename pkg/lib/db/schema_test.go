//go:build integration

package db_test

import (
	"bytes"
	"fmt"
	"math/rand"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const defaultDatabaseURL = "postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable"

// repoRoot is the directory holding scripts/ and db/; the package sits three levels below it.
const repoRoot = "../../.."

var (
	baseURL    string
	schemaName string
	scratchURL string
	firstRun   string
	secondRun  string
)

// TestMain installs the migrations into a throwaway schema of the compose postgres, twice, and
// drops the schema afterwards, so the shared database is never left with test tables.
func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	baseURL = os.Getenv("DATABASE_URL")
	if baseURL == "" {
		baseURL = defaultDatabaseURL
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	schemaName = fmt.Sprintf("qa_schema_test_%d_%d", os.Getpid(), rng.Intn(1_000_000))

	scratch, err := withSearchPath(baseURL, schemaName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "schema_test:", err)
		return 1
	}
	scratchURL = scratch

	if _, stderr, err := psql(baseURL, "CREATE SCHEMA "+schemaName); err != nil {
		fmt.Fprintf(os.Stderr, "schema_test: cannot reach postgres at %s (start it with make compose-up): %v\n%s", describe(baseURL), err, stderr)
		return 1
	}
	defer func() {
		if _, stderr, err := psql(baseURL, "DROP SCHEMA IF EXISTS "+schemaName+" CASCADE"); err != nil {
			fmt.Fprintf(os.Stderr, "schema_test: dropping %s failed: %v\n%s", schemaName, err, stderr)
		}
	}()

	if firstRun, err = installSchema(scratchURL); err != nil {
		fmt.Fprintf(os.Stderr, "schema_test: first install failed: %v\n%s", err, firstRun)
		return 1
	}
	if secondRun, err = installSchema(scratchURL); err != nil {
		fmt.Fprintf(os.Stderr, "schema_test: second install failed: %v\n%s", err, secondRun)
		return 1
	}
	// dbtest and the other integration tests of this package read the scratch schema through DATABASE_URL.
	if err := os.Setenv("DATABASE_URL", scratchURL); err != nil {
		fmt.Fprintln(os.Stderr, "schema_test:", err)
		return 1
	}
	return m.Run()
}

func TestSchema_AC5_ApplyingTwiceIsAnIdempotentNoop(t *testing.T) {
	for _, version := range []string{"001_init", "002_screens", "003_manual_qa", "004_full_pipeline", "005_rls", "006_idempotency", "008_rollups", "009_skills"} {
		if !strings.Contains(firstRun, version+": applying") {
			t.Errorf("first run did not apply %s:\n%s", version, firstRun)
		}
		if !strings.Contains(secondRun, version+": nothing to apply") {
			t.Errorf("second run did not skip %s:\n%s", version, secondRun)
		}
		if strings.Contains(secondRun, version+": applying") {
			t.Errorf("second run replayed %s:\n%s", version, secondRun)
		}
	}
	if !strings.Contains(secondRun, "install-schema: nothing to apply") {
		t.Errorf("second run did not report a no-op:\n%s", secondRun)
	}

	got := query(t, "SELECT string_agg(version, ',' ORDER BY version) FROM qa_schema_migrations")
	const want = "001,002,003,004,005,006,008,009"
	if got != want {
		t.Errorf("qa_schema_migrations = %q, want %s", got, want)
	}

	out, err := installSchema(scratchURL, "--verify")
	if err != nil {
		t.Errorf("--verify after two runs failed: %v\n%s", err, out)
	}
}

func TestSchema_AC5_ProjectsKeyIsUniquePerTenant(t *testing.T) {
	cols := query(t, `SELECT string_agg(a.attname, ',' ORDER BY k.ord)
FROM pg_constraint c
JOIN pg_class r ON r.oid = c.conrelid
JOIN LATERAL unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord) ON true
JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum
WHERE c.contype = 'u' AND r.relname = 'qa_projects' AND r.relnamespace = current_schema()::regnamespace
GROUP BY c.oid`)
	if cols != "tenant_id,key" {
		t.Fatalf("unique constraint columns on qa_projects = %q, want tenant_id,key", cols)
	}

	tx := func(extra string) (string, error) {
		_, stderr, err := psql(scratchURL, `BEGIN;
INSERT INTO qa_tenants (id, name) VALUES ('t-uniq-1', 'one'), ('t-uniq-2', 'two');
INSERT INTO qa_projects (id, tenant_id, key, name) VALUES ('p-1', 't-uniq-1', 'checkout', 'Checkout');
`+extra+`
ROLLBACK;`)
		return stderr, err
	}

	if stderr, err := tx(`INSERT INTO qa_projects (id, tenant_id, key, name) VALUES ('p-2', 't-uniq-2', 'checkout', 'Same key, other tenant');`); err != nil {
		t.Errorf("the same key under another tenant was rejected: %v\n%s", err, stderr)
	}

	stderr, err := tx(`INSERT INTO qa_projects (id, tenant_id, key, name) VALUES ('p-3', 't-uniq-1', 'checkout', 'Duplicate');`)
	if err == nil {
		t.Fatal("a second project with the same (tenant_id, key) was accepted")
	}
	if !strings.Contains(stderr, "duplicate key value violates unique constraint") {
		t.Errorf("duplicate (tenant_id, key) failed for another reason:\n%s", stderr)
	}
}

func TestSchema_AC5_SetTenantIsLocalToTheTransaction(t *testing.T) {
	stdout, stderr, err := psql(scratchURL, `BEGIN;
SELECT qa_set_tenant('tenant-a', 'sub-1');
SELECT 'in|' || current_setting('app.tenant_id') || '|' || current_setting('app.subtenant_id');
COMMIT;
SELECT 'after|' || coalesce(current_setting('app.tenant_id', true), 'NULL') || '|' || coalesce(current_setting('app.subtenant_id', true), 'NULL');
BEGIN;
SELECT qa_set_tenant('tenant-b', NULL);
SELECT 'nullsub|' || current_setting('app.tenant_id') || '|' || current_setting('app.subtenant_id');
ROLLBACK;
SELECT 'rolledback|' || coalesce(current_setting('app.tenant_id', true), 'NULL') || '|' || coalesce(current_setting('app.subtenant_id', true), 'NULL');`)
	if err != nil {
		t.Fatalf("psql failed: %v\n%s", err, stderr)
	}

	lines := map[string]string{}
	for _, line := range strings.Split(stdout, "\n") {
		if label, rest, ok := strings.Cut(line, "|"); ok {
			lines[label] = rest
		}
	}
	want := map[string]string{
		"in":         "tenant-a|sub-1",
		"after":      "|",
		"nullsub":    "tenant-b|",
		"rolledback": "|",
	}
	for label, w := range want {
		if got, ok := lines[label]; !ok || got != w {
			t.Errorf("%s: got %q (present=%v), want %q\nfull output:\n%s", label, got, ok, w, stdout)
		}
	}
}

// installSchema runs scripts/install-schema.sh against dbURL and returns its combined output.
func installSchema(dbURL string, args ...string) (string, error) {
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", err
	}
	cmd := exec.Command(filepath.Join(root, "scripts", "install-schema.sh"), args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "DATABASE_URL="+dbURL)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	return out.String(), err
}

// psql feeds sql to psql on stdin: the host client when installed, otherwise the one inside the
// compose postgres container, the same fallback scripts/install-schema.sh uses.
func psql(dbURL, sql string) (stdout, stderr string, err error) {
	args := []string{"-X", "-q", "-tA", "-v", "ON_ERROR_STOP=1"}
	var cmd *exec.Cmd
	if path, lookErr := exec.LookPath("psql"); lookErr == nil {
		cmd = exec.Command(path, append(args, "-d", dbURL)...)
	} else {
		root, absErr := filepath.Abs(repoRoot)
		if absErr != nil {
			return "", "", absErr
		}
		env := filepath.Join(root, "deploy", "compose", ".env")
		compose := filepath.Join(root, "deploy", "compose", "docker-compose.yml")
		inContainer := containerURL(dbURL)
		cmd = exec.Command("docker", append([]string{"compose", "--env-file", env, "-f", compose, "exec", "-T", "postgres", "psql"},
			append(args, "-d", inContainer)...)...)
	}
	cmd.Stdin = strings.NewReader(sql)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

func query(t *testing.T, sql string) string {
	t.Helper()
	stdout, stderr, err := psql(scratchURL, sql)
	if err != nil {
		t.Fatalf("query failed: %v\n%s\n%s", err, sql, stderr)
	}
	return strings.TrimSpace(stdout)
}

// withSearchPath returns dbURL with the connection's search_path pinned to schema.
func withSearchPath(dbURL, schema string) (string, error) {
	u, err := url.Parse(dbURL)
	if err != nil {
		return "", fmt.Errorf("DATABASE_URL is not a URL: %w", err)
	}
	q := u.Query()
	q.Set("options", "-c search_path="+schema)
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	return u.String(), nil
}

// containerURL points a URL at localhost:5432, where postgres listens inside its own container.
func containerURL(dbURL string) string {
	u, err := url.Parse(dbURL)
	if err != nil {
		return dbURL
	}
	u.Host = "localhost:5432"
	return u.String()
}

// describe returns host and database only; the URL carries the password.
func describe(dbURL string) string {
	u, err := url.Parse(dbURL)
	if err != nil {
		return "DATABASE_URL"
	}
	return u.Host + u.Path
}
