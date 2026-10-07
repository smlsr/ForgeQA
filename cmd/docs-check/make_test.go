package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mappingKeys(t *testing.T, file string) map[string]*yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(readFile(t, file)), &doc); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	keys := map[string]*yaml.Node{}
	root := doc.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		keys[root.Content[i].Value] = root.Content[i+1]
	}
	return keys
}

func TestDocsConfig_AC1_strictNoHandMaintainedNav(t *testing.T) {
	root := repoRoot(t)
	for site, want := range map[string]struct{ docsDir, siteDir string }{
		"technical": {"technical", "../bin/docs/technical"},
		"user":      {"user", "../bin/docs/user"},
	} {
		keys := mappingKeys(t, filepath.Join(root, "docs", "mkdocs."+site+".yml"))
		if keys["docs_dir"].Value != want.docsDir || keys["site_dir"].Value != want.siteDir {
			t.Errorf("%s: docs_dir=%q site_dir=%q, want %q and %q", site, keys["docs_dir"].Value, keys["site_dir"].Value, want.docsDir, want.siteDir)
		}
		if keys["strict"] == nil || keys["strict"].Value != "true" {
			t.Errorf("%s: strict mode is not on", site)
		}
		if _, hasNav := keys["nav"]; hasNav {
			t.Errorf("%s: nav is hand-maintained; remove it so the navigation comes from the folder tree", site)
		}
		if keys["theme"] == nil || !strings.Contains(readFile(t, filepath.Join(root, "docs", "mkdocs."+site+".yml")), "name: material") {
			t.Errorf("%s: theme is not material", site)
		}
		text := readFile(t, filepath.Join(root, "docs", "mkdocs."+site+".yml"))
		for _, want := range []string{"pymdownx.superfences", "name: mermaid", "admonition", "- search"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: config lacks %q", site, want)
			}
		}
	}
}

func TestMake_AC5_checkIncludesDocsCheck(t *testing.T) {
	requireTool(t, "make")
	requireTool(t, "go")
	root := repoRoot(t)

	out, err := exec.Command("make", "-n", "-C", root, "check").CombinedOutput()
	if err != nil {
		t.Fatalf("make -n check: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "go run ./cmd/docs-check") {
		t.Fatalf("make check does not run docs-check; plan:\n%s", out)
	}

	help, err := exec.Command("make", "-s", "-C", root, "help").CombinedOutput()
	if err != nil {
		t.Fatalf("make help: %v\n%s", err, help)
	}
	for _, target := range []string{"docs", "docs-serve", "docs-check"} {
		if !strings.Contains(string(help), "  "+target+" ") {
			t.Errorf("make help does not list %q", target)
		}
	}
}

func TestRepo_AC5_checkedInPagesAreValid(t *testing.T) {
	problems, err := run(options{root: repoRoot(t), tickets: ticketsFile})
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(problems); got != "" {
		t.Fatalf("the repository's own docs have problems:\n%s", got)
	}
}

func dockerCommand(t *testing.T) []string {
	t.Helper()
	docker := strings.Fields(os.Getenv("DOCKER"))
	if len(docker) == 0 {
		docker = []string{"docker"}
	}
	if _, err := exec.LookPath(docker[0]); err != nil {
		t.Skipf("%s not installed", docker[0])
	}
	if err := exec.Command(docker[0], append(docker[1:], "info")...).Run(); err != nil {
		t.Skipf("%s is not usable here: %v", strings.Join(docker, " "), err)
	}
	return docker
}

func TestDocs_AC1_buildsBothSitesStrictWithRenderedMermaid(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the sites in containers")
	}
	requireTool(t, "make")
	dockerCommand(t)
	root := repoRoot(t)

	out, err := exec.Command("make", "-C", root, "docs").CombinedOutput()
	if err != nil {
		t.Fatalf("make docs: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "WARNING") {
		t.Fatalf("make docs printed warnings:\n%s", out)
	}
	for _, site := range []string{"technical", "user"} {
		if _, err := os.Stat(filepath.Join(root, "bin", "docs", site, "index.html")); err != nil {
			t.Errorf("site %s was not built: %v", site, err)
		}
	}
	index := readFile(t, filepath.Join(root, "bin", "docs", "technical", "index.html"))
	if !strings.Contains(index, `<pre class="mermaid"><code>flowchart`) {
		t.Fatal("the Mermaid container diagram of docs/technical/index.md is not in bin/docs/technical/index.html")
	}
}
