package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func TestHarness_AC5_playwrightSkillMountsMCPAndItsSkillMD(t *testing.T) {
	// The twoway skill exists in the catalog but is not selected for this ticket.
	selected := []SkillBundle{skill("playwright-ui", "# Playwright UI\nUse getByRole.", []string{"playwright-mcp"})}
	task, err := BuildTask(baseInput(selected...))
	if err != nil {
		t.Fatalf("BuildTask: %v", err)
	}
	var doc struct {
		Servers map[string]MCPServer `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(task.Files[".qa-task/mcp.json"]), &doc); err != nil {
		t.Fatalf("mcp.json: %v", err)
	}
	if got := doc.Servers["playwright-mcp"].Command; got != "mcp-server-playwright" {
		t.Errorf("mcp.json mounts playwright-mcp as %q, want mcp-server-playwright", got)
	}
	if got := task.Files[SkillMDPath("playwright-ui")]; !strings.Contains(got, "Use getByRole") {
		t.Errorf("playwright-ui SKILL.md missing from the bundle: %q", got)
	}
	if _, ok := task.Files[SkillMDPath("twoway")]; ok {
		t.Errorf("twoway SKILL.md is in the bundle, but twoway was not selected")
	}
	for p := range task.Files {
		if strings.Contains(p, "twoway") {
			t.Errorf("bundle path %s names an unselected skill", p)
		}
	}
	if len(task.SkillKeys) != 1 || task.SkillKeys[0] != "playwright-ui" {
		t.Errorf("SkillKeys = %v, want [playwright-ui]", task.SkillKeys)
	}
}

func TestHarness_AC6_taskAssemblyCarriesTicketPlanStepsSkillsMemoryAndRules(t *testing.T) {
	in := baseInput(skill("redis-inject", "# Redis\nInject streams.", nil, common.MemorySectionDataAndFixtures))
	in.Memory = []common.MemoryEntry{
		{Section: common.MemorySectionDataAndFixtures, Body: "redis runs on 6379", Status: common.MemoryStatusActive},
		{Section: common.MemorySectionDataAndFixtures, Body: "stale fact", Status: common.MemoryStatusStale},
		{Section: common.MemorySectionServices, Body: "not requested by any skill", Status: common.MemoryStatusActive},
	}
	task, err := BuildTask(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# HOS-77 retention", "### c1 (AC-1, integration)", "- steps: add entries", "1. [AC-1] add old entry -> stored"} {
		if !contains(task.TicketMarkdown, want) {
			t.Errorf("ticket markdown lacks %q:\n%s", want, task.TicketMarkdown)
		}
	}
	if i, j := strings.Index(task.TicketMarkdown, "add old entry"), strings.Index(task.TicketMarkdown, "read stream"); i < 0 || j < 0 || i > j {
		t.Errorf("steps are not in order: %d %d", i, j)
	}
	mem := task.Files[".qa-task/MEMORY.md"]
	if !contains(mem, "redis runs on 6379") || contains(mem, "stale fact") || contains(mem, "not requested") {
		t.Errorf("MEMORY.md must hold only active entries of the skills' sections:\n%s", mem)
	}
	for _, p := range []string{".qa-task/TASK.md", ".qa-task/CONVENTIONS.md", ".qa-task/RESULT.schema.json",
		".qa-task/skills/redis-inject/SKILL.md", ".qa-task/skills/redis-inject/templates/case.tmpl", ".qa-task/skills/redis-inject/examples/ok_test.txt"} {
		if _, ok := task.Files[p]; !ok {
			t.Errorf("bundle lacks %s; have %v", p, sortedKeys(task.Files))
		}
	}
	for _, want := range []string{"tests/redis/**", "Test<Area>_AC<n>_<slug>", "@ac", "@area", "Never skip", "RESULT.json", "filesChanged"} {
		if !contains(task.Instructions, want) {
			t.Errorf("rules lack %q:\n%s", want, task.Instructions)
		}
	}
	if len(task.AllowedPaths) != 1 || task.AllowedPaths[0] != "tests/redis/**" {
		t.Errorf("AllowedPaths = %v", task.AllowedPaths)
	}
}

func TestHarness_AC6_testFixModeNamesTheInstructionAndTheOnlyFiles(t *testing.T) {
	in := baseInput(skill("redis-inject", "# Redis", nil))
	in.Mode, in.Instruction, in.ScopeFiles = ModeTestFix, "Fix AC-2 only", []string{"tests/api/orders_ac2_test.go"}
	task, err := BuildTask(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Fix AC-2 only", "tests/api/orders_ac2_test.go", "RISK"} {
		if !contains(task.Instructions, want) {
			t.Errorf("test_fix rules lack %q:\n%s", want, task.Instructions)
		}
	}
	in.ScopeFiles = nil
	if _, err := BuildTask(in); err == nil {
		t.Error("test_fix without scope files built a task")
	}
}

func TestHarness_AC6_taskAssemblyRejectsBadInput(t *testing.T) {
	good := func() TaskInput { return baseInput(skill("redis-inject", "# Redis", nil)) }
	cases := map[string]func(*TaskInput){
		"empty ticket":      func(in *TaskInput) { in.TicketMarkdown = " " },
		"no allowed paths":  func(in *TaskInput) { in.AllowedPaths = nil },
		"skill without md":  func(in *TaskInput) { in.Skills[0].SkillMD = "" },
		"skill without key": func(in *TaskInput) { in.Skills[0].Manifest.Key = "" },
		"unknown mcp":       func(in *TaskInput) { in.Skills[0].Manifest.MCPTools = []string{"nope-mcp"} },
		"skill file escape": func(in *TaskInput) { in.Skills[0].Files["../../etc/passwd"] = "x" },
	}
	for name, mutate := range cases {
		in := good()
		mutate(&in)
		if _, err := BuildTask(in); err == nil {
			t.Errorf("%s: BuildTask succeeded", name)
		}
	}
}

func TestHarness_AC6_mcpCatalogListsOptionalServers(t *testing.T) {
	raw, err := MCPConfig([]string{"playwright-mcp", "openapi", "serena", "openapi"})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Servers map[string]MCPServer `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Servers) != 3 {
		t.Errorf("servers = %v, want 3 distinct", doc.Servers)
	}
	empty, err := MCPConfig(nil)
	if err != nil || !strings.Contains(string(empty), `"mcpServers": {}`) {
		t.Errorf("no skills: %q %v", empty, err)
	}
}
