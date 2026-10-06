package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Policy is a glob-list policy engine that denies by default and fails closed.
// Writes and deletes need an allowed path; .git/** is never writable and test
// files are never deletable; exec needs an allowed command; network needs an
// allowed host.
type Policy struct {
	base
	allow, deny []string
	commands    map[string]bool
	hosts       map[string]bool
}

var _ ports.Policy = (*Policy)(nil)

// NewPolicy returns a policy that allows nothing.
func NewPolicy() *Policy {
	return &Policy{commands: map[string]bool{}, hosts: map[string]bool{}}
}

// AllowPaths adds path globs writes and deletes may touch.
func (f *Policy) AllowPaths(globs ...string) *Policy {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.allow = append(f.allow, globs...)
	return f
}

// DenyPaths adds path globs that win over every allow.
func (f *Policy) DenyPaths(globs ...string) *Policy {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deny = append(f.deny, globs...)
	return f
}

// AllowCommands adds commands exec may run.
func (f *Policy) AllowCommands(cmds ...string) *Policy {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range cmds {
		f.commands[c] = true
	}
	return f
}

// AllowHosts adds hosts network may reach.
func (f *Policy) AllowHosts(hosts ...string) *Policy {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, h := range hosts {
		f.hosts[h] = true
	}
	return f
}

func deny(reasons ...string) common.PolicyDecision {
	return common.PolicyDecision{Allow: false, Reasons: reasons}
}

// Evaluate implements ports.Policy. A scripted failure returns a denial with
// reason policy_error and the error.
func (f *Policy) Evaluate(_ context.Context, in common.PolicyInput) (common.PolicyDecision, error) {
	unlock, err := f.begin("Evaluate", in.Kind)
	if err != nil {
		return deny("policy_error"), err
	}
	defer unlock()
	switch in.Kind {
	case "write", "delete":
		path := in.RealPath
		if path == "" {
			path = in.Path
		}
		switch {
		case path == "":
			return deny("no_path"), nil
		case globMatch(".git/**", path) || globMatch("**/.git/**", path) || path == ".git":
			return deny("git_dir_is_read_only"), nil
		case in.Kind == "delete" && isTestPath(path):
			return deny("delete_of_test_file"), nil
		case matchAny(f.deny, path):
			return deny("path_denied: " + path), nil
		case !matchAny(f.allow, path):
			return deny("outside_write_scope: " + path), nil
		}
		return common.PolicyDecision{Allow: true}, nil
	case "exec":
		cmd := in.Command
		if cmd == "" && len(in.Argv) > 0 {
			cmd = in.Argv[0]
		}
		if !f.commands[cmd] {
			return deny(fmt.Sprintf("command_not_allowed: %q", cmd)), nil
		}
		return common.PolicyDecision{Allow: true}, nil
	case "network":
		if !f.hosts[in.Host] {
			return deny(fmt.Sprintf("host_not_allowed: %q", in.Host)), nil
		}
		return common.PolicyDecision{Allow: true}, nil
	}
	return deny("unknown_kind: " + in.Kind), nil
}
