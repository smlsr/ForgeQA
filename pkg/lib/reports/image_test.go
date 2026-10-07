package reports_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
)

const pdfLayer = "../../../images/qa-worker/pdf"

func TestReports_AC1_PDFLayerInstallsChromiumAndShipsTheWrapper(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(pdfLayer, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if got := read("install-chromium.sh"); !strings.Contains(got, "apt-get install -y --no-install-recommends chromium") {
		t.Errorf("install-chromium.sh does not install chromium")
	}
	dockerfile := read("Dockerfile")
	for _, want := range []string{"install-chromium.sh", "/usr/local/bin/forge-qa-pdf", "FROM ${BASE_IMAGE}"} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("Dockerfile lacks %q", want)
		}
	}
	// The wrapper and ChromiumPDF must print with the same flags.
	wrapper := read("forge-qa-pdf")
	var args []string
	c := &reports.ChromiumPDF{Run: writePDFRunner("%PDF-1.4", &args), TempDir: t.TempDir()}
	if _, err := c.HTMLToPDF(context.Background(), []byte("x")); err != nil {
		t.Fatal(err)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "--") && !strings.HasPrefix(a, "--print-to-pdf=") && !strings.Contains(wrapper, a) {
			t.Errorf("forge-qa-pdf lacks the flag %s that ChromiumPDF passes", a)
		}
	}
}

func TestReports_AC1_PDFWrapperRunsTheBinaryItIsGivenAndChecksTheOutput(t *testing.T) {
	dir := t.TempDir()
	html := filepath.Join(dir, "in.html")
	if err := os.WriteFile(html, []byte("<p>x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := fake("good", `for a in "$@"; do case "$a" in --print-to-pdf=*) out="${a#--print-to-pdf=}";; esac; done
printf '%%PDF-1.4' > "$out"
`)
	run := func(bin, out string) error {
		cmd := exec.Command(filepath.Join(pdfLayer, "forge-qa-pdf"), html, out)
		cmd.Env = append(os.Environ(), "CHROMIUM_BIN="+bin)
		return cmd.Run()
	}
	out := filepath.Join(dir, "out.pdf")
	if err := run(good, out); err != nil {
		t.Fatalf("wrapper with a good browser: %v", err)
	}
	if raw, _ := os.ReadFile(out); string(raw) != "%PDF-1.4" {
		t.Errorf("output = %q", raw)
	}
	silent := fake("silent", "exit 0\n")
	if err := run(silent, filepath.Join(dir, "none.pdf")); err == nil {
		t.Error("wrapper accepted a browser that wrote no PDF")
	}
	if err := exec.Command(filepath.Join(pdfLayer, "forge-qa-pdf")).Run(); err == nil {
		t.Error("wrapper without arguments succeeded")
	}
}
