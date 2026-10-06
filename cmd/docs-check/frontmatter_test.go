package main

import (
	"strings"
	"testing"
)

var oneTicket = []packTicket{{id: "T-1"}, {id: "T-2"}}

func TestFrontmatter_AC2_missingTicketNamesFileAndField(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/technical/platform/no-ticket.md": techPage("", "# Body\n"),
	})
	got := joined(checkTree(t, root))
	if !strings.Contains(got, "docs/technical/platform/no-ticket.md") || !strings.Contains(got, `missing field "ticket"`) {
		t.Fatalf("want the file and the missing field named, got:\n%s", got)
	}
}

func TestFrontmatter_AC2_cliExitsNonZeroNamingFileAndField(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/technical/platform/no-ticket.md": techPage("", "# Body\n"),
	})
	gitInit(t, root)
	gitCommit(t, root, "seed\n\nForge-Ticket: T-1")
	code, _, stderr := execDocsCheck(root)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stderr, "docs/technical/platform/no-ticket.md") || !strings.Contains(stderr, `missing field "ticket"`) {
		t.Fatalf("stderr does not name the file and field:\n%s", stderr)
	}
}

func TestFrontmatter_AC5_validPagesPass(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/technical/platform/ok.md": techPage("ticket: T-1\n", "# Body\n"),
		"docs/user/console/ok.md":       userPage("", "# Body\n"),
	})
	if got := joined(checkTree(t, root)); got != "" {
		t.Fatalf("valid pages reported problems:\n%s", got)
	}
}

func TestFrontmatter_AC5_everyRequiredFieldIsChecked(t *testing.T) {
	for _, field := range []string{"title", "ticket", "audience", "updated", "related"} {
		t.Run(field, func(t *testing.T) {
			var kept []string
			for _, line := range strings.Split(strings.TrimSuffix(techPage("ticket: T-1\n", ""), "\n"), "\n") {
				if !strings.HasPrefix(line, field+":") {
					kept = append(kept, line)
				}
			}
			root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": strings.Join(kept, "\n") + "\n# Body\n"})
			got := joined(checkTree(t, root))
			if !strings.Contains(got, `missing field "`+field+`"`) {
				t.Fatalf("missing %s not reported:\n%s", field, got)
			}
		})
	}
}

func TestFrontmatter_AC5_userPageNeedsScreens(t *testing.T) {
	page := strings.Replace(userPage("", "# Body\n"), "screens: []\n", "", 1)
	root := newTree(t, oneTicket, map[string]string{"docs/user/console/p.md": page})
	if got := joined(checkTree(t, root)); !strings.Contains(got, `missing field "screens"`) {
		t.Fatalf("missing screens not reported:\n%s", got)
	}
}

func TestFrontmatter_AC5_noFrontmatterBlockIsReported(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": "# Just a heading\n"})
	got := joined(checkTree(t, root))
	if !strings.Contains(got, "docs/technical/a/p.md:1: no frontmatter block") || !strings.Contains(got, `missing field "ticket"`) {
		t.Fatalf("unexpected report:\n%s", got)
	}
}

func TestFrontmatter_AC5_ticketAndRelatedMustExist(t *testing.T) {
	page := "---\ntitle: X\nticket: Z-9\naudience: technical\nrelated: [T-1, Q-7]\nupdated: 2026-10-06\n---\n# X\n"
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": page})
	got := joined(checkTree(t, root))
	if !strings.Contains(got, `ticket "Z-9" is not in`) || !strings.Contains(got, `related ticket "Q-7" is not in`) {
		t.Fatalf("unknown ids not reported:\n%s", got)
	}
	if strings.Contains(got, `"T-1"`) {
		t.Fatalf("known related ticket was reported:\n%s", got)
	}
}

func TestFrontmatter_AC5_audienceMustMatchSource(t *testing.T) {
	page := strings.Replace(techPage("ticket: T-1\n", "# X\n"), "audience: technical", "audience: user", 1)
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": page})
	if got := joined(checkTree(t, root)); !strings.Contains(got, `"audience" must be "technical"`) {
		t.Fatalf("audience mismatch not reported:\n%s", got)
	}
}

func TestFrontmatter_AC5_updatedMustBeADate(t *testing.T) {
	for _, bad := range []string{"yesterday", "2026-13-40", "10/06/2026"} {
		page := strings.Replace(techPage("ticket: T-1\n", "# X\n"), "updated: 2026-10-06", "updated: "+bad, 1)
		root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": page})
		if got := joined(checkTree(t, root)); !strings.Contains(got, `"updated" must be a date`) {
			t.Errorf("updated %q not reported:\n%s", bad, got)
		}
	}
}

func TestFrontmatter_AC5_relatedMustBeAList(t *testing.T) {
	page := strings.Replace(techPage("ticket: T-1\n", "# X\n"), "related: []", "related: T-2", 1)
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": page})
	if got := joined(checkTree(t, root)); !strings.Contains(got, `"related" must be a list`) {
		t.Fatalf("scalar related not reported:\n%s", got)
	}
}

func TestFrontmatter_AC5_invalidYAMLIsReported(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": "---\ntitle: [unclosed\n---\n# X\n"})
	if got := joined(checkTree(t, root)); !strings.Contains(got, "frontmatter is not valid YAML") {
		t.Fatalf("invalid YAML not reported:\n%s", got)
	}
}

func TestFrontmatter_AC5_contractsAreExempt(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{"docs/technical/contracts/SCHEMA.md": "# Schema\n\nNo frontmatter here.\n"})
	if got := joined(checkTree(t, root)); got != "" {
		t.Fatalf("contract page reported problems:\n%s", got)
	}
}

func TestFrontmatter_AC5_contractsStillGetMermaidCheck(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{"docs/technical/contracts/BUS.md": "# Bus\n\n```mermaid\n```\n"})
	if got := joined(checkTree(t, root)); !strings.Contains(got, "docs/technical/contracts/BUS.md:3: mermaid block is empty") {
		t.Fatalf("contract mermaid block not checked:\n%s", got)
	}
}
