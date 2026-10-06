package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func gitInit(t *testing.T, root string) {
	t.Helper()
	requireTool(t, "git")
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
}

func gitCommit(t *testing.T, root, message string) {
	t.Helper()
	cmd := exec.Command("git", "-C", root,
		"-c", "user.name=docs-check test", "-c", "user.email=docs-check@example.invalid", "-c", "commit.gpgsign=false",
		"commit", "-q", "--allow-empty", "-m", message)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
}

func checkWithGit(t *testing.T, root string) []problem {
	t.Helper()
	problems, err := run(options{root: root, tickets: ticketsFile, merged: trailerTickets})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return problems
}

var ownershipPack = []packTicket{
	{id: "P-010", technical: []string{"docs/technical/platform/dapr-qa-bus-pub-sub.md"}},
	{id: "P-011", technical: []string{"docs/technical/platform/other.md"}, user: []string{"docs/user/cli/other.md"}},
}

func TestOwnership_AC3_trailerWithoutPageNamesTicketAndPath(t *testing.T) {
	root := newTree(t, ownershipPack, nil)
	gitInit(t, root)
	gitCommit(t, root, "P-010: bus\n\nForge-Ticket: P-010")

	got := joined(checkWithGit(t, root))
	if !strings.Contains(got, "P-010") || !strings.Contains(got, "docs/technical/platform/dapr-qa-bus-pub-sub.md") {
		t.Fatalf("want ticket and missing page named, got:\n%s", got)
	}
	if strings.Contains(got, "P-011") {
		t.Fatalf("ticket without commits was reported:\n%s", got)
	}
}

func TestOwnership_AC3_cliFailsNamingTicketAndPath(t *testing.T) {
	root := newTree(t, ownershipPack, nil)
	gitInit(t, root)
	gitCommit(t, root, "P-010: bus\n\nForge-Ticket: P-010")
	code, _, stderr := execDocsCheck(root)
	if code != 1 || !strings.Contains(stderr, "P-010") || !strings.Contains(stderr, "docs/technical/platform/dapr-qa-bus-pub-sub.md") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestOwnership_AC5_pageOnDiskSatisfiesTicket(t *testing.T) {
	root := newTree(t, ownershipPack, map[string]string{
		"docs/technical/platform/dapr-qa-bus-pub-sub.md": techPage("ticket: P-010\n", "# Bus\n"),
	})
	gitInit(t, root)
	gitCommit(t, root, "P-010: bus\n\nForge-Ticket: P-010")
	if got := joined(checkWithGit(t, root)); got != "" {
		t.Fatalf("unexpected problems:\n%s", got)
	}
}

func TestOwnership_AC5_everyListedPageIsRequired(t *testing.T) {
	root := newTree(t, ownershipPack, map[string]string{
		"docs/technical/platform/other.md": techPage("ticket: P-011\n", "# Other\n"),
	})
	gitInit(t, root)
	gitCommit(t, root, "P-011: other\n\nForge-Ticket: P-011")
	got := joined(checkWithGit(t, root))
	if !strings.Contains(got, "docs/user/cli/other.md") || strings.Contains(got, "docs/technical/platform/other.md does not exist") {
		t.Fatalf("want only the missing user page reported, got:\n%s", got)
	}
}

func TestOwnership_AC5_workInFlightWithoutCommitsIsAllowed(t *testing.T) {
	root := newTree(t, ownershipPack, map[string]string{
		"docs/technical/platform/other.md": techPage("ticket: P-011\n", "# Other\n"),
	})
	gitInit(t, root)
	gitCommit(t, root, "unrelated change")
	if got := joined(checkWithGit(t, root)); got != "" {
		t.Fatalf("unexpected problems:\n%s", got)
	}
}

func TestOwnership_AC5_unknownTrailerTicketIsReported(t *testing.T) {
	root := newTree(t, ownershipPack, nil)
	gitInit(t, root)
	gitCommit(t, root, "oops\n\nForge-Ticket: X-404")
	if got := joined(checkWithGit(t, root)); !strings.Contains(got, `"X-404" is not in`) {
		t.Fatalf("unknown trailer ticket not reported:\n%s", got)
	}
}

func TestOwnership_AC5_repositoryWithoutCommitsHasNoMergedTickets(t *testing.T) {
	root := newTree(t, ownershipPack, nil)
	gitInit(t, root)
	if got := joined(checkWithGit(t, root)); got != "" {
		t.Fatalf("unexpected problems:\n%s", got)
	}
}

func TestOwnership_AC5_parseTrailerIDs(t *testing.T) {
	got := parseTrailerIDs("P-010\n\nU-005\nP-010, P-011\n\n")
	if strings.Join(got, ",") != "P-010,P-011,U-005" {
		t.Fatalf("parseTrailerIDs = %v", got)
	}
}
