//go:build integration

package s03impact

import (
	"context"
	"os"
	"os/exec"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/code"
)

func oasdiffBin(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("OASDIFF_BIN")
	if bin == "" {
		p, err := exec.LookPath("oasdiff")
		if err != nil {
			t.Skip("oasdiff is not installed (the qa-worker image pins it in versions.yaml); set OASDIFF_BIN to run this test")
		}
		bin = p
	}
	return bin
}

func TestS03_AC5_oasdiffCLI(t *testing.T) {
	cli := OasdiffCLI{Bin: oasdiffBin(t)}
	if !cli.Available(context.Background()) {
		t.Fatal("the oasdiff binary does not run")
	}
	checkDiffer(t, cli)
}

func TestS03_AC5_oasdiffAndBuiltinAgree(t *testing.T) {
	cli := OasdiffCLI{Bin: oasdiffBin(t)}
	for _, c := range specCases {
		edited := []byte(c.edit(specHead))
		a, err := cli.Diff(context.Background(), []byte(specHead), edited)
		if err != nil {
			t.Fatal(err)
		}
		b, err := BuiltinDiffer{}.Diff(context.Background(), []byte(specHead), edited)
		if err != nil {
			t.Fatal(err)
		}
		if len(a) != len(b) || (len(a) == 1 && a[0].Change != b[0].Change) {
			t.Errorf("%s: oasdiff %+v, builtin %+v", c.name, a, b)
		}
	}
}

func TestS03_AC5_stageUsesTheOasdiffBinary(t *testing.T) {
	bin := oasdiffBin(t)
	dir := apiChangeRepo(t, "")
	e := newEnv("bug/api-change")
	out, _ := e.stage(t, Options{Source: gitSource(dir), OasdiffBin: bin})
	if got, ok := opOf(out, "GET", "/orders/{id}"); !ok || got != ChangeBreaking || !out.APIBreaking {
		t.Errorf("ops = %+v apiBreaking = %v", out.Impact.APIOperations, out.APIBreaking)
	}
}

func TestS03_AC6_stageWithTreeSitter(t *testing.T) {
	if !code.TreeSitterBuilt {
		t.Fatal("the integration build must use tree-sitter")
	}
	dir := apiChangeRepo(t, "")
	e := newEnv("bug/api-change")
	out, _ := e.stage(t, Options{Source: gitSource(dir), APIDiffer: BuiltinDiffer{}})
	for _, want := range []string{"GetOrder", "routes", "Serve", "Total"} {
		if !contains(out.Impact.Symbols, want) {
			t.Errorf("symbols %v lack %s", out.Impact.Symbols, want)
		}
	}
	web := newRepo(t, fixture("web-app"), "change/panel", func(d string) {
		editFile(t, d, "src/components/Panel.jsx", "<h1 id={`${title}-h`}>{title}</h1>", "<h2 id={`${title}-h`}>{title}</h2>")
	})
	we := newEnv("change/panel")
	wout, _ := we.stage(t, Options{Source: gitSource(web)})
	if !equalStrings(wout.Impact.UIRoutes, []string{"/", "/orders", "/settings"}) {
		t.Errorf("uiRoutes = %v", wout.Impact.UIRoutes)
	}
}
