package scout

import (
	"bufio"
	"bytes"
	"path"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	makeTarget   = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_.\-/% ]*?)\s*:(?:[^=]|$)`)
	jenkinsShell = regexp.MustCompile(`(?s)\bsh\s*\(?\s*(?:script\s*:\s*)?(?:'''|"""|'|")(.+?)(?:'''|"""|'|")`)
	ciKeys       = map[string]bool{"run": true, "script": true, "commands": true, "before_script": true, "after_script": true, "command": true, "cmd": true}
)

// detectMakefiles reads every Makefile and *.mk file and records the targets and
// the commands that run them by role (test, run, build, seed, lint).
func (r *repoResult) detectMakefiles(t *tree, tb *Tables, b *budget) {
	targetsByDir := map[string][]string{}
	var dirs []string
	for _, p := range t.files {
		base := path.Base(p)
		if base != "Makefile" && base != "makefile" && base != "GNUmakefile" && !(strings.HasSuffix(base, ".mk") && strings.Count(p, "/") <= 2) {
			continue
		}
		if strings.Count(p, "/") > 3 {
			continue
		}
		data, ok := t.read(b, p)
		if !ok {
			continue
		}
		dir := dirOf(p)
		if strings.HasSuffix(base, ".mk") {
			dir = ""
			if d := dirOf(p); d != "mk" && d != "" {
				dir = d
			}
		}
		if _, seen := targetsByDir[dir]; !seen {
			dirs = append(dirs, dir)
		}
		targetsByDir[dir] = append(targetsByDir[dir], parseMakeTargets(data)...)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		targets := dedupe(targetsByDir[dir])
		for _, tg := range targets {
			r.rep.MakeTargets = appendUnique(r.rep.MakeTargets, tg)
		}
		have := set(targets)
		for role, names := range tb.MakeRoles {
			if role == "extraTest" {
				for _, n := range names {
					if have[n] {
						r.addMake("test_extra", dir, n)
					}
				}
				continue
			}
			for _, n := range names {
				if have[n] {
					r.addMake(role, dir, n)
					break
				}
			}
		}
	}
	sort.Strings(r.rep.MakeTargets)
	if len(r.rep.MakeTargets) > maxMakeTargets {
		r.rep.MakeTargets = r.rep.MakeTargets[:maxMakeTargets]
	}
}

func (r *repoResult) addMake(role, dir, target string) {
	cmd := "make " + target
	if wd := r.workdir(dir); wd != "" {
		cmd = "make -C " + wd + " " + target
	}
	r.make[role] = appendUnique(r.make[role], cmd)
}

// parseMakeTargets returns the explicit rule targets of a Makefile in file
// order, without special targets, variable assignments and pattern rules.
func parseMakeTargets(data []byte) []string {
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), maxReadBytes)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '\t' || line[0] == '#' || line[0] == ' ' {
			continue
		}
		m := makeTarget.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for _, name := range strings.Fields(m[1]) {
			if strings.HasPrefix(name, ".") || strings.ContainsAny(name, "%$()") {
				continue
			}
			out = append(out, name)
		}
	}
	return out
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := in[:0:0]
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// detectCI records the CI files and the test commands their steps run.
func (r *repoResult) detectCI(t *tree, tb *Tables, b *budget) {
	for _, p := range t.files {
		if !tb.isCI(p) {
			continue
		}
		r.rep.CIFiles = append(r.rep.CIFiles, r.pfx(p))
		data, ok := t.read(b, p)
		if !ok {
			continue
		}
		for _, cmd := range ciCommands(path.Base(p), data) {
			if tb.testCommand.MatchString(cmd) {
				r.rep.CITestSteps = append(r.rep.CITestSteps, CommandStep{File: r.pfx(p), Role: "test", Command: cmd})
			}
		}
	}
}

// ciCommands returns the shell lines of a CI file, in order and without duplicates.
func ciCommands(base string, data []byte) []string {
	var lines []string
	if base == "Jenkinsfile" {
		for _, m := range jenkinsShell.FindAllSubmatch(data, -1) {
			lines = append(lines, string(m[1]))
		}
	} else {
		var root yaml.Node
		if yaml.Unmarshal(data, &root) != nil {
			return nil
		}
		collectCI(&root, false, &lines)
	}
	var out []string
	for _, block := range lines {
		for _, l := range joinContinuations(strings.Split(block, "\n")) {
			l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
			if l != "" && !strings.HasPrefix(l, "#") {
				out = appendUnique(out, l)
			}
		}
	}
	return out
}

func collectCI(n *yaml.Node, inCmd bool, out *[]string) {
	switch n.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, c := range n.Content {
			collectCI(c, inCmd, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			collectCI(n.Content[i+1], ciKeys[n.Content[i].Value], out)
		}
	case yaml.ScalarNode:
		if inCmd {
			*out = append(*out, n.Value)
		}
	case yaml.AliasNode:
		if n.Alias != nil {
			collectCI(n.Alias, inCmd, out)
		}
	}
}

// joinContinuations joins lines that end in a backslash with the next line.
func joinContinuations(lines []string) []string {
	var out []string
	var cur string
	for _, l := range lines {
		t := strings.TrimRight(l, " \t")
		if strings.HasSuffix(t, "\\") {
			if cur != "" {
				t = strings.TrimLeft(t, " \t")
			}
			cur += strings.TrimRight(strings.TrimSuffix(t, "\\"), " \t") + " "
			continue
		}
		if cur != "" {
			l = strings.TrimLeft(l, " \t")
		}
		out = append(out, cur+l)
		cur = ""
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// detectDocs reads README, AGENTS.md and CONTRIBUTING for fenced command blocks
// under run, test and setup headings, and notes the purpose line.
func (r *repoResult) detectDocs(t *tree, tb *Tables, b *budget) {
	for _, p := range t.files {
		if tb.isDoc(p) {
			r.rep.Docs = append(r.rep.Docs, r.pfx(p))
		} else if strings.HasPrefix(p, "docs/") && strings.HasSuffix(p, ".md") && strings.Count(p, "/") == 1 {
			r.rep.Docs = append(r.rep.Docs, r.pfx(p))
		}
	}
	for _, p := range t.files {
		if !tb.isDoc(p) || !strings.HasSuffix(p, ".md") {
			continue
		}
		data, ok := t.read(b, p)
		if !ok {
			continue
		}
		cmds, purpose := parseMarkdown(tb, p, data)
		for _, c := range cmds {
			c.File = r.pfx(c.File)
			r.rep.DocCommands = append(r.rep.DocCommands, c)
			r.rep.RunCommands = appendUnique(r.rep.RunCommands, c.Command)
		}
		if r.purpose == "" && p == "README.md" {
			r.purpose = purpose
		}
	}
}

var (
	fenceOpen = regexp.MustCompile("^\\s*(```+|~~~+)\\s*([A-Za-z0-9_+-]*)")
	atxHead   = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.*?)\s*#*\s*$`)
	shellLang = map[string]bool{"": true, "sh": true, "bash": true, "shell": true, "console": true, "zsh": true, "terminal": true, "shell-session": true}
)

// parseMarkdown returns the commands in fenced blocks under matching headings
// and the first descriptive paragraph.
func parseMarkdown(tb *Tables, file string, data []byte) ([]CommandStep, string) {
	var (
		cmds     []CommandStep
		heading  string
		fence    string
		lang     string
		block    []string
		para     []string
		purpose  string
		inPara   = true
		seenHead bool
	)
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), maxReadBytes)
	flush := func() {
		if !tb.docHeading.MatchString(heading) || !shellLang[strings.ToLower(lang)] {
			return
		}
		role := "setup"
		switch {
		case tb.testHeading.MatchString(heading):
			role = "test"
		case tb.runHeading.MatchString(heading):
			role = "run"
		}
		for _, c := range blockCommands(tb, lang == "", block) {
			if len(cmds) >= maxDocCommands {
				break
			}
			r := role
			if r != "test" && tb.setupCommand.MatchString(c) {
				r = "setup"
			}
			cmds = append(cmds, CommandStep{File: file, Heading: heading, Role: r, Command: c})
		}
	}
	for sc.Scan() {
		line := sc.Text()
		if fence != "" {
			if strings.HasPrefix(strings.TrimSpace(line), fence) {
				flush()
				fence, block = "", nil
				continue
			}
			block = append(block, line)
			continue
		}
		if m := fenceOpen.FindStringSubmatch(line); m != nil {
			fence, lang, block = m[1], m[2], nil
			inPara = false
			continue
		}
		if m := atxHead.FindStringSubmatch(line); m != nil {
			heading = m[1]
			if seenHead && purpose == "" && len(para) > 0 {
				purpose = paragraph(para)
			}
			seenHead = true
			para, inPara = nil, true
			continue
		}
		if purpose == "" && inPara {
			trimmed := strings.TrimSpace(line)
			switch {
			case trimmed == "":
				if len(para) > 0 {
					purpose = paragraph(para)
				}
			case strings.ContainsAny(trimmed[:1], "|-*>`<![=+") || strings.HasPrefix(trimmed, "[!["):
				para = nil
			default:
				para = append(para, trimmed)
			}
		}
	}
	if purpose == "" {
		purpose = paragraph(para)
	}
	return cmds, purpose
}

func paragraph(lines []string) string {
	s := strings.Join(lines, " ")
	if len([]rune(s)) < 20 {
		return ""
	}
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300])
	}
	return s
}

// blockCommands returns the command lines of a fenced block. In an unlabelled
// block only lines that start like a command count.
func blockCommands(tb *Tables, unlabelled bool, lines []string) []string {
	var out []string
	for _, l := range joinContinuations(lines) {
		l = strings.TrimSpace(l)
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(l, "$ "), "> "))
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		first := strings.Fields(l)[0]
		if unlabelled && !tb.Docs.commandPrefixLookup[first] && !strings.HasPrefix(first, "./") {
			continue
		}
		out = appendUnique(out, l)
	}
	return out
}
