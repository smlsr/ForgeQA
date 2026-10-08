package scout

import (
	"bytes"
	_ "embed"
	"fmt"
	"path"
	"regexp"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

//go:embed tables.yaml
var embeddedTables []byte

// Tables are the detection tables the scanner reads. DefaultTables returns the
// embedded set; Options.Tables replaces it.
type Tables struct {
	IgnoreDirs          []string            `yaml:"ignoreDirs"`
	Manifests           map[string]string   `yaml:"manifests"`
	Frameworks          []FrameworkRule     `yaml:"frameworks"`
	BrokerDeps          []string            `yaml:"brokerDeps"`
	PathKinds           map[string][]string `yaml:"pathKinds"`
	TestFrameworks      []TestFrameworkRule `yaml:"testFrameworks"`
	TestDirs            []string            `yaml:"testDirs"`
	Capabilities        []CapabilityRule    `yaml:"capabilities"`
	Voice               VoiceRules          `yaml:"voice"`
	MakeRoles           map[string][]string `yaml:"makeRoles"`
	TestCommandPattern  string              `yaml:"testCommandPattern"`
	SetupCommandPattern string              `yaml:"setupCommandPattern"`
	Docs                DocRules            `yaml:"docs"`
	CIFiles             []string            `yaml:"ciFiles"`
	EnvExamples         []string            `yaml:"envExamples"`
	Skills              []SkillRule         `yaml:"skills"`
	AreaContainers      []string            `yaml:"areaContainers"`
	AreaIgnoreDirs      []string            `yaml:"areaIgnoreDirs"`
	EvidenceSkipWords   []string            `yaml:"evidenceSkipWords"`

	ignore       map[string]bool
	testCommand  *regexp.Regexp
	docHeading   *regexp.Regexp
	testHeading  *regexp.Regexp
	runHeading   *regexp.Regexp
	setupCommand *regexp.Regexp
	areaCont     map[string]bool
	areaSkip     map[string]bool
	evSkip       map[string]bool
}

// FrameworkRule maps a dependency to a framework and, optionally, a service kind.
type FrameworkRule struct {
	Eco  string `yaml:"eco"`
	Dep  string `yaml:"dep"`
	Name string `yaml:"name"`
	Kind string `yaml:"kind"`
}

// TestFrameworkRule says which files and dependencies mean a test framework.
type TestFrameworkRule struct {
	Name  string   `yaml:"name"`
	Files []string `yaml:"files"`
	Deps  []string `yaml:"deps"`
	// YieldTo names frameworks that own a file when both match it: a spec file
	// in a Playwright project is not a Vitest test.
	YieldTo []string `yaml:"yieldTo"`
}

// CapabilityRule maps a compose image token to an environment capability.
type CapabilityRule struct {
	Token      string `yaml:"token"`
	Capability string `yaml:"capability"`
}

// VoiceRules are the hints for a voice surface.
type VoiceRules struct {
	PathWords []string `yaml:"pathWords"`
	DepTokens []string `yaml:"depTokens"`
}

// DocRules say which documents and headings hold run and test commands.
type DocRules struct {
	Files               []string `yaml:"files"`
	HeadingPattern      string   `yaml:"headingPattern"`
	RunHeadingPattern   string   `yaml:"runHeadingPattern"`
	TestHeadingPattern  string   `yaml:"testHeadingPattern"`
	CommandPrefixes     []string `yaml:"commandPrefixes"`
	commandPrefixLookup map[string]bool
}

// SkillRule recommends a skill when its signal tokens are present.
type SkillRule struct {
	Key        string   `yaml:"key"`
	All        []string `yaml:"all"`
	Any        []string `yaml:"any"`
	Confidence float64  `yaml:"confidence"`
	Reason     string   `yaml:"reason"`
}

var (
	tablesOnce sync.Once
	tablesVal  *Tables
	tablesErr  error
)

// DefaultTables returns the embedded detection tables.
func DefaultTables() (*Tables, error) {
	tablesOnce.Do(func() { tablesVal, tablesErr = ParseTables(embeddedTables) })
	return tablesVal, tablesErr
}

// ParseTables decodes and validates a tables document.
func ParseTables(raw []byte) (*Tables, error) {
	var t Tables
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("scout: tables: %w", err)
	}
	var err error
	if t.testCommand, err = regexp.Compile(t.TestCommandPattern); err != nil {
		return nil, fmt.Errorf("scout: tables: testCommandPattern: %w", err)
	}
	if t.docHeading, err = regexp.Compile(t.Docs.HeadingPattern); err != nil {
		return nil, fmt.Errorf("scout: tables: docs.headingPattern: %w", err)
	}
	if t.testHeading, err = regexp.Compile(t.Docs.TestHeadingPattern); err != nil {
		return nil, fmt.Errorf("scout: tables: docs.testHeadingPattern: %w", err)
	}
	if t.runHeading, err = regexp.Compile(t.Docs.RunHeadingPattern); err != nil {
		return nil, fmt.Errorf("scout: tables: docs.runHeadingPattern: %w", err)
	}
	if t.setupCommand, err = regexp.Compile(t.SetupCommandPattern); err != nil {
		return nil, fmt.Errorf("scout: tables: setupCommandPattern: %w", err)
	}
	t.areaCont, t.areaSkip, t.evSkip = set(t.AreaContainers), set(t.AreaIgnoreDirs), set(t.EvidenceSkipWords)
	t.ignore = map[string]bool{}
	for _, d := range t.IgnoreDirs {
		t.ignore[d] = true
	}
	t.Docs.commandPrefixLookup = map[string]bool{}
	for _, p := range t.Docs.CommandPrefixes {
		t.Docs.commandPrefixLookup[p] = true
	}
	for _, s := range t.Skills {
		if s.Key == "" || (len(s.All) == 0 && len(s.Any) == 0) {
			return nil, fmt.Errorf("scout: tables: skill rule %q needs a key and at least one signal", s.Key)
		}
	}
	for _, f := range t.Frameworks {
		if f.Eco == "" || f.Dep == "" || f.Name == "" {
			return nil, fmt.Errorf("scout: tables: framework rule %+v needs eco, dep and name", f)
		}
	}
	return &t, nil
}

func (t *Tables) ignored(name string) bool { return t.ignore[name] }

func (t *Tables) isCI(p string) bool {
	for _, pat := range t.CIFiles {
		target := p
		if !strings.Contains(pat, "/") {
			target = path.Base(p)
		}
		if ok, _ := path.Match(pat, target); ok {
			return true
		}
	}
	return false
}

func (t *Tables) isEnvExample(base string) bool {
	for _, n := range t.EnvExamples {
		if n == base {
			return true
		}
	}
	return false
}

func (t *Tables) isDoc(p string) bool {
	if strings.Contains(p, "/") {
		return false
	}
	for _, n := range t.Docs.Files {
		if n == p {
			return true
		}
	}
	return false
}

func (t *Tables) isTestDir(name string) bool {
	for _, n := range t.TestDirs {
		if n == name {
			return true
		}
	}
	return false
}

func (t *Tables) capabilityOf(image string) []string {
	base := strings.ToLower(image)
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	if i := strings.IndexAny(base, ":@"); i >= 0 {
		base = base[:i]
	}
	var out []string
	for _, c := range t.Capabilities {
		if strings.Contains(base, c.Token) {
			out = appendUnique(out, c.Capability)
		}
	}
	return out
}

func (t *Tables) isBrokerDep(dep string) bool {
	d := strings.ToLower(dep)
	for _, tok := range t.BrokerDeps {
		if strings.Contains(d, tok) {
			return true
		}
	}
	return false
}

func (t *Tables) matchesFile(patterns []string, name string) bool {
	for _, pat := range patterns {
		if ok, _ := path.Match(pat, name); ok {
			return true
		}
	}
	return false
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

func set(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, v := range list {
		m[v] = true
	}
	return m
}
