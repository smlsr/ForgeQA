package skills

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// parseManifest validates skill.yaml bytes against schemas/skill.json and
// decodes them. Every failure is a *ProblemError naming path and, for a schema
// violation, the JSON pointer.
func parseManifest(path string, raw []byte) (common.SkillManifest, []byte, []error) {
	var doc any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return common.SkillManifest{}, nil, []error{&ProblemError{Path: path, Pointer: "(root)", Message: "not valid YAML: " + firstLine(err.Error())}}
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return common.SkillManifest{}, nil, []error{&ProblemError{Path: path, Pointer: "(root)", Message: "cannot be represented as JSON: " + firstLine(err.Error())}}
	}
	if verr := jsonschema.Validate("skill", js); verr != nil {
		if ve, ok := verr.(*jsonschema.ValidationError); ok {
			out := make([]error, 0, len(ve.Violations))
			for _, v := range ve.Violations {
				ptr := v.Pointer
				if ptr == "" {
					ptr = "(root)"
				}
				out = append(out, &ProblemError{Path: path, Pointer: ptr, Message: v.Message})
			}
			return common.SkillManifest{}, nil, out
		}
		return common.SkillManifest{}, nil, []error{&ProblemError{Path: path, Pointer: "(root)", Message: verr.Error()}}
	}
	var m common.SkillManifest
	dec := json.NewDecoder(bytes.NewReader(js))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return common.SkillManifest{}, nil, []error{&ProblemError{Path: path, Pointer: "(root)", Message: firstLine(err.Error())}}
	}
	return m, js, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// section is one required part of SKILL.md. A part is present when a heading
// matches one of its patterns and has a body, or, for the introduction, when the
// text before the first sub-heading matches intro.
type section struct {
	name     string
	headings *regexp.Regexp
	intro    *regexp.Regexp
	// anywhere also accepts a line of the guide that starts with the pattern.
	anywhere *regexp.Regexp
	// folder also accepts a non-empty folder of that name beside SKILL.md.
	folder string
}

// requiredSections are the six parts every SKILL.md has. The built-in guides
// fold "Setup" and "Pattern" into one "Author" procedure, so that heading, like
// "How to use", satisfies both; every other part has its own words.
var requiredSections = []section{
	{
		name:     "When to use",
		headings: regexp.MustCompile(`(?i)^(when to use|use when|when (it|this) applies|when to apply)\b`),
		intro:    regexp.MustCompile(`(?i)\b(use (this skill |it |this )?when|when to use|use this skill|use it (when|for))\b`),
	},
	{name: "Setup", headings: regexp.MustCompile(`(?i)^(setup|set up|author|authoring|how to use|prerequisites|install)\b`)},
	{name: "Pattern", headings: regexp.MustCompile(`(?i)^(pattern|patterns|author|authoring|how to use|procedure|approach|workflow)\b`)},
	{
		name:     "What to assert",
		headings: regexp.MustCompile(`(?i)^(what to assert|assert|assertions?)\b`),
		anywhere: regexp.MustCompile(`(?im)^\s*(?:[-*]|\d+\.)?\s*assert(?:s|ion|ions)?\b`),
	},
	{name: "Anti-patterns", headings: regexp.MustCompile(`(?i)^anti-?patterns?\b`)},
	{name: "Example", headings: regexp.MustCompile(`(?i)^(worked )?examples?\b`), folder: "examples"},
}

type block struct {
	heading string
	body    strings.Builder
}

// splitMarkdown returns the text before the first "##" heading and one block
// per "##" or deeper heading. Lines inside code fences are never headings.
func splitMarkdown(md string) (intro string, blocks []*block) {
	var cur *block
	var introB strings.Builder
	fence := false
	for _, line := range strings.Split(md, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
		}
		if !fence && strings.HasPrefix(line, "##") {
			h := strings.TrimSpace(strings.TrimLeft(line, "#"))
			cur = &block{heading: h}
			blocks = append(blocks, cur)
			continue
		}
		if cur == nil {
			introB.WriteString(line + "\n")
		} else {
			cur.body.WriteString(line + "\n")
		}
	}
	return introB.String(), blocks
}

// checkGuide returns one problem per missing SKILL.md section.
func checkGuide(path, md string) []error {
	intro, blocks := splitMarkdown(md)
	var out []error
	for _, s := range requiredSections {
		if sectionPresent(s, md, intro, blocks) || folderPresent(filepath.Dir(path), s.folder) {
			continue
		}
		out = append(out, &ProblemError{Path: path, Section: s.name, Message: "required section is missing or empty"})
	}
	return out
}

func sectionPresent(s section, md, intro string, blocks []*block) bool {
	for _, b := range blocks {
		if s.headings.MatchString(b.heading) && strings.TrimSpace(b.body.String()) != "" {
			return true
		}
	}
	if s.intro != nil && s.intro.MatchString(intro) {
		return true
	}
	return s.anywhere != nil && s.anywhere.MatchString(stripFences(md))
}

func stripFences(md string) string {
	var b strings.Builder
	fence := false
	for _, line := range strings.Split(md, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		if !fence {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

func folderPresent(dir, name string) bool {
	if name == "" {
		return false
	}
	entries, err := os.ReadDir(filepath.Join(dir, name))
	return err == nil && len(entries) > 0
}

// loadFolder parses and validates one skill folder. dirName is the folder name
// the key must equal; an empty dirName skips that check (imported archives).
func loadFolder(dir, dirName string) (*Skill, []error) {
	yamlPath := filepath.Join(dir, FileSkillYAML)
	raw, err := os.ReadFile(yamlPath)
	if err != nil {
		return nil, []error{&ProblemError{Path: yamlPath, Message: "cannot read: " + firstLine(err.Error())}}
	}
	m, _, problems := parseManifest(yamlPath, raw)
	if len(problems) > 0 {
		return nil, problems
	}
	if dirName != "" && m.Key != dirName {
		problems = append(problems, &ProblemError{Path: yamlPath, Pointer: "/key", Message: fmt.Sprintf("key %q must equal the folder name %q", m.Key, dirName)})
	}
	mdPath := filepath.Join(dir, FileSkillMD)
	md, err := os.ReadFile(mdPath)
	if err != nil {
		problems = append(problems, &ProblemError{Path: mdPath, Message: "cannot read: " + firstLine(err.Error())})
	} else {
		problems = append(problems, checkGuide(mdPath, string(md))...)
	}
	if len(problems) > 0 {
		return nil, problems
	}
	digest, err := DigestDir(dir)
	if err != nil {
		return nil, []error{&ProblemError{Path: dir, Message: "cannot digest: " + firstLine(err.Error())}}
	}
	return &Skill{Manifest: m, Dir: dir, Digest: digest, Origin: OriginBundled}, nil
}
