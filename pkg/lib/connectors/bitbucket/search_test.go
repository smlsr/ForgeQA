package bitbucket_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func dcWithRunner(t *testing.T, dir string, run bitbucket.Runner) *bitbucket.DC {
	t.Helper()
	cfg := dcConfig()
	cfg.LocalCloneDir = dir
	a, err := bitbucket.NewDC(spec(t, bitbucket.KindDC, cfg, connectors.NewHTTPClient(connectors.HTTPOptions{})), secrets(), bitbucket.WithRunner(run))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestBitbucket_AC5_DCSearchFallsBackToRipgrepInTheLocalClone(t *testing.T) {
	var gotDir, gotName string
	var gotArgs []string
	a := dcWithRunner(t, "/clones/hos-demo", func(_ context.Context, dir, name string, args ...string) ([]byte, error) {
		gotDir, gotName, gotArgs = dir, name, args
		return []byte("./src/app.go\n./README.md\n\n"), nil
	})
	got, err := a.Search(ctx(), "func c")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != "README.md" || got[1].Path != "src/app.go" {
		t.Errorf("Search = %+v, want sorted paths without ./", got)
	}
	if gotDir != "/clones/hos-demo" || gotName != "rg" || !strings.Contains(strings.Join(gotArgs, " "), "--fixed-strings") || gotArgs[len(gotArgs)-2] != "func c" {
		t.Errorf("rg ran as %s %v in %s: the query must be passed as a literal after -e", gotName, gotArgs, gotDir)
	}
}

func TestBitbucket_AC5_DCSearchOutcomes(t *testing.T) {
	none := exec.Command("sh", "-c", "exit 1").Run()
	if none == nil {
		t.Fatal("expected an exit error from sh")
	}
	noMatch := dcWithRunner(t, "/clones/x", func(context.Context, string, string, ...string) ([]byte, error) { return nil, none })
	if got, err := noMatch.Search(ctx(), "zzz"); err != nil || len(got) != 0 {
		t.Errorf("no match = %+v, %v, want empty and nil", got, err)
	}
	missing := dcWithRunner(t, "/clones/x", func(context.Context, string, string, ...string) ([]byte, error) {
		return nil, &exec.Error{Name: "rg", Err: exec.ErrNotFound}
	})
	if _, err := missing.Search(ctx(), "x"); !errors.Is(err, bitbucket.ErrSearchUnavailable) {
		t.Errorf("rg missing = %v, want ErrSearchUnavailable", err)
	}
	broken := dcWithRunner(t, "/clones/x", func(context.Context, string, string, ...string) ([]byte, error) { return nil, errors.New("boom") })
	if _, err := broken.Search(ctx(), "x"); err == nil || errors.Is(err, bitbucket.ErrSearchUnavailable) {
		t.Errorf("rg failure = %v, want a plain error", err)
	}
	noClone := dcWithRunner(t, "", nil)
	if _, err := noClone.Search(ctx(), "x"); !errors.Is(err, bitbucket.ErrSearchUnavailable) {
		t.Errorf("no clone = %v, want ErrSearchUnavailable", err)
	}
	if _, err := noClone.Search(ctx(), " "); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty query = %v, want ErrInvalid", err)
	}
}

func TestBitbucket_AC5_DCSearchRunsRealRipgrep(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("rg is not installed")
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "app.go"), []byte(appHead), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := dcConfig()
	cfg.LocalCloneDir = dir
	a, err := bitbucket.NewDC(spec(t, bitbucket.KindDC, cfg, connectors.NewHTTPClient(connectors.HTTPOptions{})), secrets())
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.Search(ctx(), "func c()")
	if err != nil || len(got) != 1 || got[0].Path != "src/app.go" {
		t.Errorf("Search = %+v, %v", got, err)
	}
	if got, err := a.Search(ctx(), "-e --files"); err != nil || len(got) != 0 {
		t.Errorf("a query that looks like flags = %+v, %v, want no match and no error", got, err)
	}
}
