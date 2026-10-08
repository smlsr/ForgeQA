package harness

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// SkillBundle is one selected skill as the agent sees it.
type SkillBundle struct {
	Manifest common.SkillManifest
	// SkillMD is the content of the skill's SKILL.md.
	SkillMD string
	// Files are the skill's templates and examples, keyed by path relative to
	// the skill folder (templates/x.go.tmpl, examples/y_test.go).
	Files map[string]string
}

// TaskInput is everything BuildTask assembles.
type TaskInput struct {
	// TicketMarkdown is the authoring ticket: what to build and its criteria.
	TicketMarkdown string
	// Cases are the plan cases the agent authors.
	Cases []common.TestCase
	// Steps are the accepted English steps of those cases.
	Steps []common.Step
	// Skills are the selected skills. Only these are mounted.
	Skills []SkillBundle
	// Memory is the MEMORY view; entries are filtered to the sections the
	// skills name in memorySections.
	Memory []common.MemoryEntry
	// Conventions are the repository's test conventions.
	Conventions string
	// AllowedPaths are the globs the agent may write.
	AllowedPaths []string
	// Mode is "" or "test_fix".
	Mode string
	// Instruction is the test_fix instruction.
	Instruction string
	// ScopeFiles are the only files a test_fix may change.
	ScopeFiles []string
}

// Paths inside the task bundle.
const (
	taskFile        = TaskDir + "/TASK.md"
	memoryFile      = TaskDir + "/MEMORY.md"
	conventionsFile = TaskDir + "/CONVENTIONS.md"
	mcpFile         = TaskDir + "/mcp.json"
	resultSchema    = TaskDir + "/RESULT.schema.json"
	skillsDir       = TaskDir + "/skills"
)

// ModeTestFix limits the change to the files in TaskInput.ScopeFiles.
const ModeTestFix = "test_fix"

// SkillMDPath is the bundle path of a skill's SKILL.md.
func SkillMDPath(key string) string { return skillsDir + "/" + key + "/SKILL.md" }

// BuildTask assembles the harness task. The skills' files, MEMORY, conventions
// and the MCP config go into task.Files under .qa-task/; the explicit rules go
// into task.Instructions.
func BuildTask(in TaskInput) (common.HarnessTask, error) {
	if strings.TrimSpace(in.TicketMarkdown) == "" {
		return common.HarnessTask{}, fmt.Errorf("harness: the authoring ticket is empty")
	}
	if len(in.AllowedPaths) == 0 {
		return common.HarnessTask{}, fmt.Errorf("harness: no allowed paths: the agent would have nowhere to write")
	}
	if in.Mode == ModeTestFix && len(in.ScopeFiles) == 0 {
		return common.HarnessTask{}, fmt.Errorf("harness: test_fix needs the files it may change")
	}
	files := map[string]string{}
	keys := make([]string, 0, len(in.Skills))
	sections := map[common.MemorySection]bool{}
	var servers []string
	for _, s := range in.Skills {
		key := s.Manifest.Key
		if key == "" {
			return common.HarnessTask{}, fmt.Errorf("harness: a skill has no key")
		}
		if strings.TrimSpace(s.SkillMD) == "" {
			return common.HarnessTask{}, fmt.Errorf("harness: skill %s has no SKILL.md", key)
		}
		keys = append(keys, key)
		files[SkillMDPath(key)] = s.SkillMD
		for rel, body := range s.Files {
			c := path.Clean(rel)
			if path.IsAbs(c) || c == ".." || strings.HasPrefix(c, "../") {
				return common.HarnessTask{}, fmt.Errorf("harness: skill %s file %q leaves the skill folder", key, rel)
			}
			files[skillsDir+"/"+key+"/"+c] = body
		}
		for _, sec := range s.Manifest.MemorySections {
			sections[sec] = true
		}
		servers = append(servers, s.Manifest.MCPTools...)
	}
	mcp, err := MCPConfig(servers)
	if err != nil {
		return common.HarnessTask{}, err
	}
	files[mcpFile] = string(mcp)
	files[memoryFile] = renderMemory(in.Memory, sections)
	files[conventionsFile] = strings.TrimSpace(in.Conventions+"\n") + "\n"
	files[resultSchema] = resultSchemaJSON
	task := common.HarnessTask{
		TicketMarkdown: renderTicket(in),
		Instructions:   rules(in),
		AllowedPaths:   append([]string(nil), in.AllowedPaths...),
		SkillKeys:      keys,
	}
	files[taskFile] = task.TicketMarkdown + "\n\n" + task.Instructions
	task.Files = files
	return task, nil
}

func renderTicket(in TaskInput) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(in.TicketMarkdown))
	b.WriteString("\n\n## Plan cases\n")
	for _, c := range in.Cases {
		fmt.Fprintf(&b, "\n### %s (%s, %s)\n", c.ID, strings.Join(c.ACIDs, ", "), c.Kind)
		if c.Target != "" {
			fmt.Fprintf(&b, "- target: %s\n", c.Target)
		}
		if c.SkillKey != "" {
			fmt.Fprintf(&b, "- skill: %s\n", c.SkillKey)
		}
		if c.Path != "" {
			fmt.Fprintf(&b, "- path: %s\n", c.Path)
		}
		list(&b, "preconditions", c.Preconditions)
		list(&b, "steps", c.Steps)
		list(&b, "expected", c.Expected)
	}
	if len(in.Steps) > 0 {
		b.WriteString("\n## Steps\n\n")
		steps := append([]common.Step(nil), in.Steps...)
		sort.SliceStable(steps, func(i, j int) bool { return steps[i].Order < steps[j].Order })
		for _, s := range steps {
			fmt.Fprintf(&b, "%d. [%s] %s -> %s\n", s.Order, s.ACID, s.Action, s.Expected)
		}
	}
	return b.String()
}

func list(b *strings.Builder, name string, items []string) {
	for _, it := range items {
		fmt.Fprintf(b, "- %s: %s\n", name, it)
	}
}

func renderMemory(entries []common.MemoryEntry, sections map[common.MemorySection]bool) string {
	var b strings.Builder
	b.WriteString("# MEMORY\n")
	bySection := map[common.MemorySection][]string{}
	for _, e := range entries {
		if e.Status != common.MemoryStatusActive || !sections[e.Section] {
			continue
		}
		bySection[e.Section] = append(bySection[e.Section], strings.TrimSpace(e.Body))
	}
	names := make([]string, 0, len(bySection))
	for s := range bySection {
		names = append(names, string(s))
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(&b, "\n## %s\n", n)
		for _, body := range bySection[common.MemorySection(n)] {
			fmt.Fprintf(&b, "- %s\n", body)
		}
	}
	return b.String()
}

func rules(in TaskInput) string {
	var b strings.Builder
	b.WriteString("## Rules\n\n")
	b.WriteString("1. Write only under these paths: " + strings.Join(in.AllowedPaths, ", ") + ". Never edit production code, CI or config outside them.\n")
	b.WriteString("2. Name every test after the criterion it proves: Go `Test<Area>_AC<n>_<slug>`, TypeScript `it(\"AC-n ...\")`, Python `test_ac<n>_<slug>`.\n")
	b.WriteString("3. Annotate every test with `@ac <id>` and `@area <slug>` in its doc comment.\n")
	b.WriteString("4. Never skip, disable, focus or delete a test, and never update a snapshot baseline.\n")
	b.WriteString("5. Every test asserts an observable result; no fixed sleeps over two seconds.\n")
	b.WriteString("6. Run the subset of tests you wrote before you finish.\n")
	b.WriteString("7. Read the skills under `" + skillsDir + "`, `" + memoryFile + "` and `" + conventionsFile + "`; they are read-only.\n")
	b.WriteString("8. Finish by writing `" + ResultPath + "` at the workspace root, shaped as `" + resultSchema + "`: {summary, filesChanged[], testsAdded[], testsAmended[], openQuestions[]}.\n")
	if in.Mode == ModeTestFix {
		fmt.Fprintf(&b, "\n## Test fix\n\nInstruction: %s\n\nChange only: %s. Any other file is reverted and the run is RISK.\n",
			strings.TrimSpace(in.Instruction), strings.Join(in.ScopeFiles, ", "))
	}
	return b.String()
}

const resultSchemaJSON = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "required": ["summary"],
  "properties": {
    "summary": {"type": "string", "minLength": 1},
    "filesChanged": {"type": "array", "items": {"type": "string"}},
    "testsAdded": {"type": "array", "items": {"type": "string"}},
    "testsAmended": {"type": "array", "items": {"type": "string"}},
    "openQuestions": {"type": "array", "items": {"type": "string"}}
  }
}
`

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func mustJSON(v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}
