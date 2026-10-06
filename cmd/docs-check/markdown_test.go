package main

import (
	"strings"
	"testing"
)

func TestImages_AC4_missingImageNamesPageAndImage(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/user/console/review.md": userPage("", "# Review\n\nText\n\n![Run detail](../img/04-missing.png)\n"),
	})
	got := joined(checkTree(t, root))
	if !strings.Contains(got, "docs/user/console/review.md:13") || !strings.Contains(got, "../img/04-missing.png") {
		t.Fatalf("want page, line and image named, got:\n%s", got)
	}
}

func TestImages_AC4_cliFailsNamingPageAndImage(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/user/console/review.md": userPage("", "# Review\n\n![Run detail](../img/04-missing.png)\n"),
	})
	gitInit(t, root)
	code, _, stderr := execDocsCheck(root)
	if code != 1 || !strings.Contains(stderr, "docs/user/console/review.md") || !strings.Contains(stderr, "04-missing.png") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestImages_AC5_existingImagesPass(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/user/console/review.md":      userPage("", "# Review\n\n![Run](../img/04-run.png \"title\")\n\n<img src=\"../img/04-run.png\" alt=\"x\">\n\n![Abs](/img/04-run.png)\n"),
		"docs/user/img/04-run.png":         "png",
		"docs/technical/a/p.md":            techPage("ticket: T-1\n", "![d](diagram%20one.png)\n"),
		"docs/technical/a/diagram one.png": "png",
	})
	if got := joined(checkTree(t, root)); got != "" {
		t.Fatalf("unexpected problems:\n%s", got)
	}
}

func TestImages_AC5_externalAnchorAndCodeReferencesAreIgnored(t *testing.T) {
	body := "# P\n\n![a](https://example.com/a.png) ![b](data:image/png;base64,AAA) ![c](#frag)\n\n" +
		"Inline `![x](nope.png)` is code.\n\n```md\n![y](also-nope.png)\n```\n"
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": techPage("ticket: T-1\n", body)})
	if got := joined(checkTree(t, root)); got != "" {
		t.Fatalf("unexpected problems:\n%s", got)
	}
}

func TestImages_AC5_directoryIsNotAnImage(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/technical/a/p.md":     techPage("ticket: T-1\n", "![d](dir)\n"),
		"docs/technical/a/dir/x.md": techPage("ticket: T-1\n", "# x\n"),
	})
	if got := joined(checkTree(t, root)); !strings.Contains(got, `image "dir" does not exist`) {
		t.Fatalf("directory accepted as image:\n%s", got)
	}
}

func TestImages_AC5_screensMustBeEmbedded(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/user/console/p.md": userPage("", "# P\n"),
	})
	page := strings.Replace(userPage("", "# P\n\n![Run](../img/04-run.png)\n"), "screens: []", `screens: ["04", "12"]`, 1)
	writeFile(t, root, "docs/user/console/p.md", page)
	writeFile(t, root, "docs/user/img/04-run.png", "png")
	got := joined(checkTree(t, root))
	if !strings.Contains(got, `screens lists "12"`) || strings.Contains(got, `screens lists "04"`) {
		t.Fatalf("want only screen 12 reported, got:\n%s", got)
	}
}

func TestImages_AC5_ticketScreenshotsMustBeEmbedded(t *testing.T) {
	pack := []packTicket{{id: "T-1", user: []string{"docs/user/console/p.md"}, screenshots: []string{"docs/user/img/04-run.png", "docs/user/img/12-out.png"}}}
	root := newTree(t, pack, map[string]string{
		"docs/user/console/p.md":   userPage("", "# P\n\n![Run](../img/04-run.png)\n"),
		"docs/user/img/04-run.png": "png",
	})
	got := joined(checkTree(t, root))
	if !strings.Contains(got, "docs/user/img/12-out.png") || strings.Contains(got, "04-run.png") {
		t.Fatalf("want only the unembedded screenshot reported, got:\n%s", got)
	}
}

func TestMermaid_AC4_emptyBlockNamesFileAndLine(t *testing.T) {
	body := "# P\n\nIntro\n\n```mermaid\n\n   \n```\n"
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": techPage("ticket: T-1\n", body)})
	got := joined(checkTree(t, root))
	// frontmatter is 7 lines, so the opening fence is on line 12
	if !strings.Contains(got, "docs/technical/a/p.md:12: mermaid block is empty") {
		t.Fatalf("want file and line named, got:\n%s", got)
	}
}

func TestMermaid_AC4_cliFailsNamingFileAndLine(t *testing.T) {
	root := newTree(t, oneTicket, map[string]string{
		"docs/technical/a/p.md": techPage("ticket: T-1\n", "```mermaid\n```\n"),
	})
	gitInit(t, root)
	code, _, stderr := execDocsCheck(root)
	if code != 1 || !strings.Contains(stderr, "docs/technical/a/p.md:8: mermaid block is empty") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestMermaid_AC5_blockMustStartWithDiagramType(t *testing.T) {
	body := "```mermaid\nA --> B\n```\n"
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": techPage("ticket: T-1\n", body)})
	got := joined(checkTree(t, root))
	if !strings.Contains(got, `docs/technical/a/p.md:8: mermaid block must start with a diagram type`) || !strings.Contains(got, `found "A"`) {
		t.Fatalf("unexpected report:\n%s", got)
	}
}

func TestMermaid_AC5_validBlocksPass(t *testing.T) {
	blocks := []string{
		"flowchart LR\n  a --> b",
		"graph TD;\n  a --> b",
		"sequenceDiagram\n  A->>B: hi",
		"stateDiagram-v2\n  [*] --> S",
		"erDiagram\n  A ||--o{ B : has",
		"%% a comment\n\n%%{init: {'theme':'neutral'}}%%\nflowchart TB\n  a --> b",
		"---\ntitle: With config\n---\nflowchart TB\n  a --> b",
	}
	for i, b := range blocks {
		root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": techPage("ticket: T-1\n", "```mermaid\n"+b+"\n```\n")})
		if got := joined(checkTree(t, root)); got != "" {
			t.Errorf("block %d reported problems:\n%s", i, got)
		}
	}
}

func TestMermaid_AC5_tildeFenceAndOtherLanguages(t *testing.T) {
	body := "~~~mermaid\n~~~\n\n```go\n// not mermaid\n```\n\n```\nplain\n```\n"
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": techPage("ticket: T-1\n", body)})
	got := joined(checkTree(t, root))
	if strings.Count(got, "\n")+1 != 1 || !strings.Contains(got, "mermaid block is empty") {
		t.Fatalf("want exactly the empty tilde block reported, got:\n%s", got)
	}
}

func TestMermaid_AC5_nestedFenceInsideLongerFenceIsContent(t *testing.T) {
	body := "````md\n```mermaid\n```\n````\n"
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": techPage("ticket: T-1\n", body)})
	if got := joined(checkTree(t, root)); got != "" {
		t.Fatalf("unexpected problems:\n%s", got)
	}
}

func TestMermaid_AC5_unclosedFenceIsReported(t *testing.T) {
	body := "```mermaid\nflowchart LR\n  a --> b\n"
	root := newTree(t, oneTicket, map[string]string{"docs/technical/a/p.md": techPage("ticket: T-1\n", body)})
	if got := joined(checkTree(t, root)); !strings.Contains(got, "docs/technical/a/p.md:8: code fence is never closed") {
		t.Fatalf("unclosed fence not reported:\n%s", got)
	}
}
