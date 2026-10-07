package policy

import (
	"path"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// SkillGrant is what one skill adds to the scope of a run that selected it.
type SkillGrant struct {
	// OutputPaths are globs the skill may write; they also let it write lockfiles it names.
	OutputPaths []string
	// Commands are extra programs the skill may exec.
	Commands []string
	// Network are hosts (optionally host:port) the skill reaches.
	Network []string
}

// Overlay is the project-level extension of the base policy. The zero value
// adds nothing.
type Overlay struct {
	// WriteAllow and WriteDeny are qa.yaml writeScope.allow and writeScope.deny.
	WriteAllow []string
	WriteDeny  []string
	// EgressAllow is qa.yaml sandbox.egressAllow.
	EgressAllow []string
	// CIConfigAllow lists CI config files the project lets the worker write.
	CIConfigAllow []string
	// Commands are extra programs every run may exec.
	Commands []string
	// Skills holds the grants of every known skill by key.
	Skills map[string]SkillGrant
}

// GrantFromManifest derives the grant of a skill from its manifest: every
// language's outputPaths, the program its execution command starts with plus
// requires.tools, and requires.network.
func GrantFromManifest(m common.SkillManifest) SkillGrant {
	var g SkillGrant
	for _, paths := range m.OutputPaths {
		g.OutputPaths = append(g.OutputPaths, paths...)
	}
	if f := strings.Fields(m.Execution.Command); len(f) > 0 {
		g.Commands = append(g.Commands, path.Base(f[0]))
	}
	g.Commands = append(g.Commands, m.Requires.Tools...)
	g.Network = append(g.Network, m.Requires.Network...)
	return g
}

// OverlayFromConfig builds the overlay of a project from its qa.yaml, the
// sandbox egress allow-list and the manifests of the skills it can select.
func OverlayFromConfig(cfg common.ProjectConfig, egressAllow []string, skills ...common.SkillManifest) Overlay {
	o := Overlay{EgressAllow: egressAllow}
	if cfg.WriteScope != nil {
		o.WriteAllow = cfg.WriteScope.Allow
		o.WriteDeny = cfg.WriteScope.Deny
	}
	if len(skills) > 0 {
		o.Skills = make(map[string]SkillGrant, len(skills))
	}
	for _, m := range skills {
		o.Skills[m.Key] = GrantFromManifest(m)
	}
	return o
}

// scope merges the overlay with the grants of the skills a run selected. The
// result is the input.scope document qa.rego reads.
func (o Overlay) scope(skillKeys []string, harnessCommit bool) map[string]any {
	allow, declared := o.WriteAllow, []string(nil)
	commands, hosts := o.Commands, o.EgressAllow
	for _, key := range skillKeys {
		g, ok := o.Skills[key]
		if !ok {
			continue
		}
		allow = concat(allow, g.OutputPaths)
		declared = concat(declared, g.OutputPaths)
		commands = concat(commands, g.Commands)
		hosts = concat(hosts, g.Network)
	}
	return map[string]any{
		"allow":           anyStrings(allow),
		"deny":            anyStrings(o.WriteDeny),
		"declared":        anyStrings(declared),
		"ci_config_allow": anyStrings(o.CIConfigAllow),
		"commands":        anyStrings(commands),
		"hosts":           anyStrings(hosts),
		"harness_commit":  harnessCommit,
	}
}

func concat(a, b []string) []string {
	if len(b) == 0 {
		return a
	}
	out := make([]string, 0, len(a)+len(b))
	return append(append(out, a...), b...)
}

// anyStrings returns a sorted, de-duplicated []any so OPA ingests it without a JSON round trip.
func anyStrings(in []string) []any {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, dup := seen[s]; dup || s == "" {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	sort.Strings(out)
	res := make([]any, len(out))
	for i, s := range out {
		res[i] = s
	}
	return res
}
