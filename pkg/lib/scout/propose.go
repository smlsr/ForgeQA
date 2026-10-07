package scout

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// candidate is a proposal with the identity the diff compares on.
type candidate struct {
	common.ScoutProposal
	// key names the fact: a service, environment, area, skill or connector name.
	key string
	// keyed marks list sections whose lines start with their key; a different
	// line under the same key is a conflict, not a second fact.
	keyed bool
}

const (
	kindMemory      = "memory"
	kindArea        = "area"
	kindEnvironment = "environment"
	kindTestCommand = "test_command"
	kindConnector   = "connector"
	kindSkill       = "skill"
)

func memory(section common.MemorySection, body string, conf float64) candidate {
	return candidate{ScoutProposal: common.ScoutProposal{Kind: kindMemory, Section: string(section), Body: body, Confidence: conf}, key: body}
}

var (
	jiraKey     = regexp.MustCompile(`\b([A-Z][A-Z0-9]{1,9})-\d+\b`)
	notJiraKeys = map[string]bool{"UTF": true, "SHA": true, "MD": true, "ISO": true, "HTTP": true, "TLS": true, "RFC": true, "CVE": true, "AES": true, "TCP": true, "UDP": true, "IPV": true, "X": true, "WAV": true, "GPT": true}
)

// candidates builds every proposal in a fixed order: purpose, services,
// build_run, test commands, seed, environments, observe, voice, areas,
// connectors, skills.
func (m *merged) candidates(tb *Tables) []candidate {
	var out []candidate
	rep := &m.rep
	if m.purpose != "" {
		out = append(out, memory(common.MemorySectionPurpose, m.purpose, 0.5))
	}
	for _, s := range rep.Services {
		c := memory(common.MemorySectionServices, serviceLine(s), 0.7)
		c.key, c.keyed = s.Name, true
		out = append(out, c)
	}
	if run := m.runCommand(); run.cmd != "" {
		out = append(out, memory(common.MemorySectionBuildRun, run.cmd, run.conf))
	}
	for _, t := range m.testCommands() {
		out = append(out, memory(common.MemorySectionTestCommands, t.cmd, t.conf))
		c := candidate{ScoutProposal: common.ScoutProposal{Kind: kindTestCommand, Body: t.cmd, Confidence: t.conf}, key: t.cmd}
		out = append(out, c)
	}
	for _, cmd := range m.make["seed"] {
		out = append(out, memory(common.MemorySectionSeed, cmd, 0.7))
	}
	for _, p := range m.seeds {
		out = append(out, memory(common.MemorySectionSeed, "seed script: "+p, 0.5))
	}
	out = append(out, m.environments()...)
	out = append(out, m.observe()...)
	if len(rep.VoicePaths) > 0 {
		out = append(out, memory(common.MemorySectionVoice, "voice surfaces: "+strings.Join(limit(rep.VoicePaths, 5), ", "), 0.5))
	}
	for _, a := range m.areas {
		out = append(out, candidate{ScoutProposal: common.ScoutProposal{Kind: kindArea, Body: a, Confidence: 0.5}, key: a})
	}
	out = append(out, m.connectors()...)
	out = append(out, m.skills(tb)...)
	return out
}

func limit(in []string, n int) []string {
	if len(in) > n {
		return in[:n]
	}
	return in
}

func serviceLine(s Service) string {
	var b strings.Builder
	b.WriteString(s.Name)
	if len(s.Kinds) > 0 {
		fmt.Fprintf(&b, " (%s)", strings.Join(s.Kinds, ", "))
	}
	if stack := append(append([]string{}, s.Languages...), s.Frameworks...); len(stack) > 0 {
		fmt.Fprintf(&b, ": %s", strings.Join(stack, ", "))
	}
	if len(s.Ports) > 0 {
		fmt.Fprintf(&b, "; ports %s", strings.Join(s.Ports, ", "))
	}
	fmt.Fprintf(&b, "; path %s", s.Path)
	return b.String()
}

type command struct {
	cmd  string
	conf float64
}

// runCommand picks the one way to build and run: a Makefile run target, then a
// compose file, then the first run command in the documents. It never invents one.
func (m *merged) runCommand() command {
	if c := m.make["run"]; len(c) > 0 {
		return command{c[0], 0.8}
	}
	if len(m.rep.ComposeFiles) > 0 {
		return command{composeUp(shortest(m.rep.ComposeFiles)), 0.6}
	}
	for _, d := range m.rep.DocCommands {
		if d.Role == "run" {
			return command{d.Command, 0.55}
		}
	}
	return command{}
}

func composeUp(file string) string {
	if base := path.Base(file); file == base && (base == "docker-compose.yml" || base == "docker-compose.yaml" || base == "compose.yml" || base == "compose.yaml") {
		return "docker compose up"
	}
	return "docker compose -f " + file + " up"
}

func shortest(files []string) string {
	best := files[0]
	for _, f := range files[1:] {
		if len(f) < len(best) || (len(f) == len(best) && f < best) {
			best = f
		}
	}
	return best
}

// testCommands returns the test commands from the first source that has any:
// Makefile targets, CI steps, documents, then the toolchain defaults.
func (m *merged) testCommands() []command {
	var out []command
	add := func(conf float64, cmds ...string) {
		for _, c := range cmds {
			dup := false
			for _, o := range out {
				if normalize(o.cmd) == normalize(c) {
					dup = true
				}
			}
			if !dup {
				out = append(out, command{c, conf})
			}
		}
	}
	if len(m.make["test"]) > 0 {
		add(0.8, m.make["test"]...)
		add(0.6, m.make["test_extra"]...)
		return out
	}
	add(0.6, m.make["test_extra"]...)
	for _, s := range m.rep.CITestSteps {
		add(0.65, s.Command)
	}
	if len(out) > 0 {
		return out
	}
	for _, d := range m.rep.DocCommands {
		if d.Role == "test" {
			add(0.6, d.Command)
		}
	}
	if len(out) > 0 {
		return out
	}
	add(0.4, m.defaults...)
	for _, tr := range m.rep.TestRootDetails {
		for _, f := range tr.Frameworks {
			switch f {
			case "gotest":
				add(0.4, "go test ./...")
			case "pytest":
				add(0.4, "pytest")
			}
		}
	}
	return out
}

// environments proposes local-compose from the shallowest compose file.
func (m *merged) environments() []candidate {
	rep := &m.rep
	if len(rep.ComposeFiles) == 0 {
		return nil
	}
	file := shortest(rep.ComposeFiles)
	caps := []string{"docker"}
	var svcs []string
	for _, cs := range rep.ComposeServices {
		if cs.File != file {
			continue
		}
		label := cs.Name
		if len(cs.Capabilities) > 0 {
			label += " (" + strings.Join(cs.Capabilities, ", ") + ")"
		}
		svcs = append(svcs, label)
		caps = union(caps, cs.Capabilities)
	}
	sort.Strings(caps[1:])
	const name = "local-compose"
	body := fmt.Sprintf("%s: capabilities %s; start %s", name, strings.Join(caps, ", "), composeUp(file))
	envLine := body
	if len(svcs) > 0 {
		envLine += "; services " + strings.Join(svcs, ", ")
	}
	mem := memory(common.MemorySectionEnvironments, envLine, 0.7)
	mem.key, mem.keyed = name, true
	env := candidate{ScoutProposal: common.ScoutProposal{Kind: kindEnvironment, Body: body, Confidence: 0.7}, key: name}
	return []candidate{mem, env}
}

// observe notes the logging, metrics and tracing services in compose.
func (m *merged) observe() []candidate {
	var out []candidate
	for _, cs := range m.rep.ComposeServices {
		for _, c := range cs.Capabilities {
			if c != "observability" {
				continue
			}
			line := "observability: " + cs.Name
			if cs.Image != "" {
				line += " (" + cs.Image + ")"
			}
			if len(cs.Ports) > 0 {
				line += " ports " + strings.Join(cs.Ports, ", ")
			}
			out = append(out, memory(common.MemorySectionObserve, line, 0.5))
		}
	}
	return out
}

// connectors proposes the SCM from the remotes and the Jira project key from
// commit subjects.
func (m *merged) connectors() []candidate {
	var out []candidate
	scm := ""
	for _, r := range m.repos {
		for _, remote := range r.Remotes {
			switch l := strings.ToLower(remote); {
			case strings.Contains(l, "github"):
				scm = "github"
			case strings.Contains(l, "gitlab"):
				scm = "gitlab"
			case strings.Contains(l, "bitbucket"):
				scm = "bitbucket"
			}
			if scm != "" {
				break
			}
		}
		if scm != "" {
			break
		}
	}
	if scm != "" {
		body := "scm: " + scm
		out = append(out, candidate{ScoutProposal: common.ScoutProposal{Kind: kindConnector, Body: body, Confidence: 0.8}, key: body})
	}
	counts := map[string]int{}
	for _, r := range m.repos {
		for _, s := range r.CommitSubjects {
			for _, k := range jiraKey.FindAllStringSubmatch(s, -1) {
				if !notJiraKeys[k[1]] {
					counts[k[1]]++
				}
			}
		}
	}
	best, n := "", 0
	for k, c := range counts {
		if c > n || (c == n && k < best) {
			best, n = k, c
		}
	}
	if best != "" {
		body := "jira: " + best
		conf := 0.5 + 0.05*float64(n)
		if conf > 0.9 {
			conf = 0.9
		}
		out = append(out, candidate{ScoutProposal: common.ScoutProposal{Kind: kindConnector, Body: body, Confidence: conf}, key: body})
	}
	return out
}

// skills proposes every skill whose rule matches the signals.
func (m *merged) skills(tb *Tables) []candidate {
	have := set(m.rep.Signals)
	var out []candidate
	for _, r := range tb.Skills {
		ok := true
		for _, tok := range r.All {
			ok = ok && have[tok]
		}
		if len(r.Any) > 0 {
			any := false
			for _, tok := range r.Any {
				any = any || have[tok]
			}
			ok = ok && any
		}
		if !ok {
			continue
		}
		out = append(out, candidate{ScoutProposal: common.ScoutProposal{Kind: kindSkill, Body: r.Key, Confidence: r.Confidence}, key: r.Key})
		if m.rep.SkillReasons == nil {
			m.rep.SkillReasons = map[string]string{}
		}
		m.rep.SkillReasons[r.Key] = r.Reason
	}
	return out
}
