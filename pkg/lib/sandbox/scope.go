package sandbox

import (
	"context"
	"fmt"
	"path"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ScopePolicy is the policy a session uses when Options.Policy is nil. It
// denies by default and fails closed: a write or delete is allowed only inside
// scope.Allow and outside scope.Deny, never touches .git, and never leaves the
// workspace (decided on the realpath, so a symlink cannot widen the scope). Exec
// is allowed, and network only to egressAllow. The production OPA policy
// replaces it through Options.Policy.
func ScopePolicy(scope common.WriteScope, egressAllow []string) ports.Policy {
	return scopePolicy{scope: scope, egress: egressAllow}
}

type scopePolicy struct {
	scope  common.WriteScope
	egress []string
}

func deny(reasons ...string) (common.PolicyDecision, error) {
	return common.PolicyDecision{Allow: false, Reasons: reasons}, nil
}

// Evaluate implements ports.Policy.
func (p scopePolicy) Evaluate(_ context.Context, in common.PolicyInput) (common.PolicyDecision, error) {
	switch in.Kind {
	case "write", "delete":
		target := in.RealPath
		if target == "" {
			target = in.Path
		}
		return p.evaluatePath(target)
	case "exec":
		if in.Command == "" && len(in.Argv) == 0 {
			return deny("no_command")
		}
		return common.PolicyDecision{Allow: true}, nil
	case "network":
		if !hostMatches(p.egress, in.Host) {
			return deny(fmt.Sprintf("host_not_allowed: %s", in.Host))
		}
		return common.PolicyDecision{Allow: true}, nil
	}
	return deny("unknown_kind: " + in.Kind)
}

func (p scopePolicy) evaluatePath(target string) (common.PolicyDecision, error) {
	if target == "" {
		return deny("no_path")
	}
	clean := path.Clean(target)
	switch {
	case path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../"):
		return deny("outside_workspace: " + target)
	case clean == ".git" || strings.HasPrefix(clean, ".git/") || strings.Contains(clean, "/.git/") || strings.HasSuffix(clean, "/.git"):
		return deny("git_dir_is_read_only: " + clean)
	case matchAny(p.scope.Deny, clean):
		return deny("path_denied: " + clean)
	case !matchAny(p.scope.Allow, clean):
		return deny("outside_write_scope: " + clean)
	}
	return common.PolicyDecision{Allow: true}, nil
}
