package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

func requireTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not installed", name)
	}
}

// packTicket describes one ticket of a synthetic ticket pack.
type packTicket struct {
	id          string
	technical   []string
	user        []string
	screenshots []string
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newTree creates a temporary repo root holding a ticket pack and the given files.
func newTree(t *testing.T, tickets []packTicket, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	var entries []map[string]any
	for _, tk := range tickets {
		entries = append(entries, map[string]any{
			"tempId": tk.id,
			"docs": map[string]any{
				"technical":   orEmpty(tk.technical),
				"user":        orEmpty(tk.user),
				"screenshots": orEmpty(tk.screenshots),
			},
		})
	}
	raw, err := json.Marshal(map[string]any{"tickets": entries})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, ticketsFile, string(raw))
	for rel, content := range files {
		writeFile(t, root, rel, content)
	}
	return root
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func techPage(ticketLine string, body string) string {
	return "---\ntitle: A page\n" + ticketLine + "audience: technical\nrelated: []\nupdated: 2026-10-06\n---\n" + body
}

func userPage(extra string, body string) string {
	return "---\ntitle: A user page\nticket: T-1\naudience: user\nrelated: []\nscreens: []\nupdated: 2026-10-06\n" + extra + "---\n" + body
}

func checkTree(t *testing.T, root string) []problem {
	t.Helper()
	problems, err := run(options{root: root, tickets: ticketsFile})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return problems
}

func joined(problems []problem) string {
	var lines []string
	for _, p := range problems {
		lines = append(lines, p.String())
	}
	return strings.Join(lines, "\n")
}

func execDocsCheck(root string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = execute([]string{"-root", root}, &out, &errOut)
	return code, out.String(), errOut.String()
}
