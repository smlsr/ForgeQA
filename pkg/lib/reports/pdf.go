package reports

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// ErrNoAnchor is returned by Store.PutRender when the project has no run a
// render could hang from yet.
var ErrNoAnchor = errors.New("reports: project has no run to anchor a render on")

// PDFRenderer prints one self-contained HTML document to PDF.
type PDFRenderer interface {
	// HTMLToPDF returns the PDF bytes of html. The HTML loads no external asset.
	HTMLToPDF(ctx context.Context, html []byte) ([]byte, error)
}

// Runner starts a process and waits for it.
type Runner func(ctx context.Context, name string, args ...string) error

// ChromiumPDF prints with headless Chromium, the binary the worker image carries
// (images/qa-worker/pdf).
type ChromiumPDF struct {
	// Binary is the Chromium executable; empty means "chromium".
	Binary string
	// Run starts the process; nil runs it with os/exec.
	Run Runner
	// TempDir holds the input and output files; empty means os.TempDir.
	TempDir string
}

var _ PDFRenderer = (*ChromiumPDF)(nil)

// HTMLToPDF writes html to a private temp directory, runs
// `chromium --headless --print-to-pdf` on it and returns the PDF.
func (c *ChromiumPDF) HTMLToPDF(ctx context.Context, html []byte) ([]byte, error) {
	dir, err := os.MkdirTemp(c.TempDir, "forge-qa-pdf-")
	if err != nil {
		return nil, fmt.Errorf("reports: pdf temp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "report.html"), filepath.Join(dir, "report.pdf")
	if err := os.WriteFile(in, html, 0o600); err != nil {
		return nil, fmt.Errorf("reports: pdf input: %w", err)
	}
	bin := c.Binary
	if bin == "" {
		bin = "chromium"
	}
	run := c.Run
	if run == nil {
		run = execRun
	}
	err = run(ctx, bin,
		"--headless", "--no-sandbox", "--disable-gpu", "--disable-extensions", "--disable-dev-shm-usage",
		"--no-pdf-header-footer", "--print-to-pdf="+out, "file://"+in)
	if err != nil {
		return nil, fmt.Errorf("reports: chromium: %w", err)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		return nil, fmt.Errorf("reports: chromium wrote no pdf: %w", err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, fmt.Errorf("reports: chromium output is not a pdf")
	}
	return pdf, nil
}

func execRun(ctx context.Context, name string, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := stderr.String()
		if len(msg) > 512 {
			msg = msg[:512]
		}
		return fmt.Errorf("%w: %s", err, msg)
	}
	return nil
}
