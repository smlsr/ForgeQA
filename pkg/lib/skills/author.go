package skills

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"text/template/parse"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// RenderedFile is a file of authoring material.
type RenderedFile struct {
	// Name is the path inside the skill folder, without the .tmpl suffix for a template.
	Name    string `json:"name"`
	Content string `json:"content"`
}

// AuthoringMaterial is what the authoring worker receives for one case.
type AuthoringMaterial struct {
	SkillKey          string         `json:"skillKey"`
	Language          string         `json:"language"`
	SkillMD           string         `json:"skillMd"`
	TemplatesRendered []RenderedFile `json:"templatesRendered"`
	Examples          []RenderedFile `json:"examples"`
	OutputPaths       []string       `json:"outputPaths"`
	MCPTools          []string       `json:"mcpTools"`
	MemorySections    []string       `json:"memorySections"`
}

// AuthorOptions add to the data a template sees.
type AuthorOptions struct {
	// Data overrides or adds template fields, for example ConsumerCmd or Stream.
	Data map[string]any
}

const (
	maxExamples     = 20
	maxExampleBytes = 64 << 10
)

// extLang maps a file extension to the language of the manifest's languages.
var extLang = map[string]string{
	".go": "go", ".py": "python", ".ts": "typescript", ".tsx": "typescript", ".js": "javascript",
	".mjs": "javascript", ".java": "java", ".kt": "kotlin", ".sh": "bash",
}

// Author renders the skill's templates for case c in language lang and returns
// them with SKILL.md, the examples, the output globs, the MCP tools and the
// memory sections. See AuthorWith for extra template data.
func (rt *Runtime) Author(ctx context.Context, skill common.SkillManifest, c common.TestCase, lang string) (AuthoringMaterial, error) {
	return rt.AuthorWith(ctx, skill, c, lang, AuthorOptions{})
}

// AuthorWith is Author with extra template data.
//
// Every template sees these fields: AcIds, AcId, AcName, CaseId, CaseName
// (<Skill>_<AcName>_<Slug>, for example Redis_AC1_RetentionTrimsOldEntries),
// Target, Expected, Steps, Preconditions, Environment, Data, Path, Package,
// Area, RunId, SkillKey and Language. A field the template names that has no
// value is rendered as <FieldName> for the authoring worker to fill in.
func (rt *Runtime) AuthorWith(ctx context.Context, skill common.SkillManifest, c common.TestCase, lang string, o AuthorOptions) (AuthoringMaterial, error) {
	sk, err := rt.resolve(ctx, skill.Key)
	if err != nil {
		return AuthoringMaterial{}, err
	}
	if err := rt.reg.verify(ctx, sk); err != nil {
		return AuthoringMaterial{}, err
	}
	m := sk.Manifest
	if lang == "" && len(m.Languages) > 0 {
		lang = m.Languages[0]
	}
	if len(m.Languages) > 0 && !contains(m.Languages, lang) {
		return AuthoringMaterial{}, invalid("skill %s does not support language %q (has %s)", m.Key, lang, strings.Join(m.Languages, ", "))
	}
	md, err := os.ReadFile(filepath.Join(sk.Dir, FileSkillMD))
	if err != nil {
		return AuthoringMaterial{}, fmt.Errorf("skills: read SKILL.md of %s: %w", m.Key, err)
	}
	out := AuthoringMaterial{
		SkillKey: m.Key, Language: lang, SkillMD: string(md),
		OutputPaths:       append([]string{}, m.OutputPaths[lang]...),
		MCPTools:          append([]string{}, m.MCPTools...),
		MemorySections:    []string{},
		TemplatesRendered: []RenderedFile{},
		Examples:          []RenderedFile{},
	}
	for _, s := range m.MemorySections {
		out.MemorySections = append(out.MemorySections, string(s))
	}
	data := rt.caseData(ctx, m, c, lang, out.OutputPaths)
	for k, v := range o.Data {
		data[k] = v
	}
	if out.TemplatesRendered, err = renderTemplates(sk.Dir, lang, data); err != nil {
		return AuthoringMaterial{}, err
	}
	if out.Examples, err = readExamples(sk.Dir, lang); err != nil {
		return AuthoringMaterial{}, err
	}
	return out, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (rt *Runtime) caseData(ctx context.Context, m common.SkillManifest, c common.TestCase, lang string, outputs []string) map[string]any {
	scope := ScopeFrom(ctx)
	acID := ""
	if len(c.ACIDs) > 0 {
		acID = c.ACIDs[0]
	}
	slugSrc := c.ID
	switch {
	case len(c.Expected) > 0:
		slugSrc = c.Expected[0]
	case c.Target != "":
		slugSrc = c.Target
	}
	prefix := "Skill"
	if w := words(m.Key); len(w) > 0 {
		prefix = pascal(w[0])
	}
	slug := pascal(strings.Join(firstN(words(slugSrc), 6), " "))
	if len(slug) > 48 {
		slug = slug[:48]
	}
	name := prefix + "_" + acName(acID)
	if slug != "" {
		name += "_" + slug
	}
	pkgSrc := c.Path
	if pkgSrc == "" && len(outputs) > 0 {
		pkgSrc = strings.SplitN(outputs[0], "*", 2)[0]
	}
	return map[string]any{
		"AcIds": strings.Join(c.ACIDs, ", "), "AcId": acID, "AcName": acName(acID),
		"CaseId": c.ID, "CaseName": name, "Target": c.Target,
		"Expected": strings.Join(c.Expected, "; "), "Steps": c.Steps, "Preconditions": c.Preconditions,
		"Environment": c.Environment, "Data": c.Data, "Path": c.Path, "Package": goPackageFor(pkgSrc),
		"Area": "", "RunId": scope.RunID, "SkillKey": m.Key, "Language": lang,
	}
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// templateLang returns the language a template file name is for ("" = any).
func templateLang(name string) string {
	return extLang[path.Ext(strings.TrimSuffix(name, ".tmpl"))]
}

func renderTemplates(dir, lang string, data map[string]any) ([]RenderedFile, error) {
	tdir := filepath.Join(dir, "templates")
	var files []string
	err := filepath.WalkDir(tdir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".tmpl") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("skills: read templates: %w", err)
	}
	sort.Strings(files)
	out := []RenderedFile{}
	for _, p := range files {
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if tl := templateLang(rel); tl != "" && lang != "" && tl != lang {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("skills: read %s: %w", rel, err)
		}
		tpl, err := template.New(rel).Funcs(templateFuncs()).Parse(string(raw))
		if err != nil {
			return nil, &ProblemError{Path: p, Message: "template does not parse: " + firstLine(err.Error())}
		}
		d := withPlaceholders(tpl, data)
		var buf bytes.Buffer
		if err := tpl.Execute(&buf, d); err != nil {
			return nil, &ProblemError{Path: p, Message: "template does not render: " + firstLine(err.Error())}
		}
		out = append(out, RenderedFile{Name: strings.TrimSuffix(rel, ".tmpl"), Content: buf.String()})
	}
	return out, nil
}

// withPlaceholders returns data plus <Name> for every top-level field the
// template references that data lacks.
func withPlaceholders(tpl *template.Template, data map[string]any) map[string]any {
	out := make(map[string]any, len(data))
	for k, v := range data {
		out[k] = v
	}
	if tpl.Tree == nil {
		return out
	}
	var walk func(n parse.Node)
	walk = func(n parse.Node) {
		switch n := n.(type) {
		case *parse.ListNode:
			if n == nil {
				return
			}
			for _, c := range n.Nodes {
				walk(c)
			}
		case *parse.ActionNode:
			walk(n.Pipe)
		case *parse.PipeNode:
			if n == nil {
				return
			}
			for _, c := range n.Cmds {
				walk(c)
			}
		case *parse.CommandNode:
			for _, a := range n.Args {
				walk(a)
			}
		case *parse.FieldNode:
			if len(n.Ident) > 0 {
				if _, ok := out[n.Ident[0]]; !ok {
					out[n.Ident[0]] = "<" + n.Ident[0] + ">"
				}
			}
		case *parse.IfNode:
			walk(n.Pipe)
			walk(n.List)
			walk(n.ElseList)
		case *parse.RangeNode:
			walk(n.Pipe)
			walk(n.List)
			walk(n.ElseList)
		case *parse.WithNode:
			walk(n.Pipe)
			walk(n.List)
			walk(n.ElseList)
		}
	}
	walk(tpl.Tree.Root)
	return out
}

func readExamples(dir, lang string) ([]RenderedFile, error) {
	edir := filepath.Join(dir, "examples")
	out := []RenderedFile{}
	err := filepath.WalkDir(edir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() || len(out) >= maxExamples {
			return nil
		}
		if el := extLang[path.Ext(d.Name())]; el != "" && lang != "" && el != lang {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if len(b) > maxExampleBytes || bytes.IndexByte(b, 0) >= 0 {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		out = append(out, RenderedFile{Name: filepath.ToSlash(rel), Content: string(b)})
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("skills: read examples: %w", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
