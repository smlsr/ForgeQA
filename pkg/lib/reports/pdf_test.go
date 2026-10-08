package reports_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
)

func writePDFRunner(content string, gotArgs *[]string) reports.Runner {
	return func(_ context.Context, name string, args ...string) error {
		*gotArgs = append([]string{name}, args...)
		for _, a := range args {
			if out, ok := strings.CutPrefix(a, "--print-to-pdf="); ok {
				return os.WriteFile(out, []byte(content), 0o600)
			}
		}
		return errors.New("no --print-to-pdf argument")
	}
}

func TestReports_AC1_ChromiumPDFRunsHeadlessPrintToPDF(t *testing.T) {
	var args []string
	c := &reports.ChromiumPDF{Binary: "chromium-test", Run: writePDFRunner("%PDF-1.7 body", &args), TempDir: t.TempDir()}
	pdf, err := c.HTMLToPDF(context.Background(), []byte("<html>report</html>"))
	if err != nil {
		t.Fatalf("HTMLToPDF: %v", err)
	}
	if string(pdf) != "%PDF-1.7 body" {
		t.Errorf("pdf = %q", pdf)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"chromium-test", "--headless", "--print-to-pdf=", "--no-pdf-header-footer", "file://"} {
		if !strings.Contains(joined, want) {
			t.Errorf("command %q lacks %q", joined, want)
		}
	}
	entries, _ := os.ReadDir(c.TempDir)
	if len(entries) != 0 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestReports_AC1_ChromiumPDFRejectsBadOutput(t *testing.T) {
	var args []string
	notPDF := &reports.ChromiumPDF{Run: writePDFRunner("<html>", &args), TempDir: t.TempDir()}
	if _, err := notPDF.HTMLToPDF(context.Background(), []byte("x")); err == nil || !strings.Contains(err.Error(), "not a pdf") {
		t.Errorf("non-pdf output = %v", err)
	}
	noFile := &reports.ChromiumPDF{Run: func(context.Context, string, ...string) error { return nil }, TempDir: t.TempDir()}
	if _, err := noFile.HTMLToPDF(context.Background(), []byte("x")); err == nil {
		t.Error("a run that wrote no file succeeded")
	}
	failing := &reports.ChromiumPDF{Run: func(context.Context, string, ...string) error { return errBoom }, TempDir: t.TempDir()}
	if _, err := failing.HTMLToPDF(context.Background(), []byte("x")); !errors.Is(err, errBoom) {
		t.Errorf("runner error = %v", err)
	}
}

func TestReports_AC1_ChromiumPDFWithTheRealBinary(t *testing.T) {
	bin, err := exec.LookPath("chromium")
	if err != nil {
		t.Skip("chromium is not installed here; the worker image carries it")
	}
	c := &reports.ChromiumPDF{Binary: bin, TempDir: t.TempDir()}
	pdf, err := c.HTMLToPDF(context.Background(), []byte("<!doctype html><title>t</title><p>hello"))
	if err != nil || !strings.HasPrefix(string(pdf), "%PDF-") {
		t.Errorf("real chromium = %d bytes, %v", len(pdf), err)
	}
}

func TestReports_AC1_ChromiumPDFRunsARealProcess(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-chromium")
	body := "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in --print-to-pdf=*) out=\"${a#--print-to-pdf=}\";; esac; done\nprintf '%%PDF-1.4 from a process' > \"$out\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	c := &reports.ChromiumPDF{Binary: script, TempDir: t.TempDir()}
	pdf, err := c.HTMLToPDF(context.Background(), []byte("<p>x"))
	if err != nil || string(pdf) != "%PDF-1.4 from a process" {
		t.Errorf("HTMLToPDF = %q, %v", pdf, err)
	}

	failing := filepath.Join(dir, "failing-chromium")
	if err := os.WriteFile(failing, []byte("#!/bin/sh\necho 'no display' >&2\nexit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err = (&reports.ChromiumPDF{Binary: failing, TempDir: t.TempDir()}).HTMLToPDF(context.Background(), []byte("<p>x"))
	if err == nil || !strings.Contains(err.Error(), "no display") {
		t.Errorf("failing process = %v, want its stderr in the error", err)
	}
}
