# policies/qa.rego — FORGE-QA sandbox policy (ticket P-016). Same file standalone and appended to F-181.
#
# Input (built by pkg/lib/policy):
#   kind      write | exec | network | delete
#   realpath  repository-relative real path (absolute means outside the repository); path is the fallback
#   command   command line (shell metacharacters are denied); argv is the program and its arguments
#   argv      program and arguments
#   host      host or host:port
#   scope     merged overlay for this run:
#             allow[] deny[]      write globs (qa.yaml writeScope + skills' outputPaths)
#             declared[]          globs a skill declares as outputs (may touch lockfiles)
#             ci_config_allow[]   CI config globs that may be written
#             commands[]          extra programs (skills' declared commands and tools)
#             hosts[]             egress hosts (qa.yaml sandbox.egressAllow + skills' requires.network)
#             harness_commit      true only for the harness commit step
# Base lists live in data.json (data.forge.qa_data, kept apart from the rules so lookups stay fast); projects
# extend them through the overlay, not by editing this file.
#
# Result: data.forge.qa.decision = {"allow": bool, "reasons": [string]}. Everything is denied unless a rule allows it.
package forge.qa

import rego.v1

kind := object.get(input, "kind", "")

scope := object.get(input, "scope", {})

scope_list(name) := object.get(scope, name, [])

# `**/x` also matches `x` at the repository root.
glob_match(pattern, value) if glob.match(pattern, ["/"], value)

glob_match(pattern, value) if {
	startswith(pattern, "**/")
	glob.match(trim_prefix(pattern, "**/"), ["/"], value)
}

# ---- write and delete -----------------------------------------------------------
# Each section below is reached only through its kind in `decision`, so its rules carry no kind guard.
target := p if {
	p := object.get(input, "realpath", "")
	p != ""
} else := p if {
	p := object.get(input, "path", "")
	p != ""
}

target_in_root if {
	target
	not startswith(target, "/")
	not startswith(target, "../")
	target != ".."
}

write_allows contains sprintf("write_scope_allow: %s", [p]) if {
	target_in_root
	some p in scope_list("allow")
	glob_match(p, target)
}

write_denials contains "missing_path" if {
	not target
}

write_denials contains "outside_write_scope" if {
	target
	not target_in_root
}

write_denials contains "outside_write_scope" if {
	target_in_root
	count(write_allows) == 0
}

write_denials contains "write_scope_denied" if {
	target_in_root
	some d in scope_list("deny")
	glob_match(d, target)
}

segments := split(target, "/")

base_name := segments[count(segments) - 1]

write_denials contains "git_dir_is_read_only" if {
	target
	some s in segments
	data.forge.qa_data.protected_dir_names[s]
}

write_denials contains "ci_config_protected" if {
	target
	ci_config_path
	not ci_config_allowed
}

ci_config_path if data.forge.qa_data.ci_config_dirs[segments[0]]

ci_config_path if data.forge.qa_data.ci_config_names[base_name]

ci_config_allowed if {
	some a in scope_list("ci_config_allow")
	glob_match(a, target)
}

write_denials contains "lockfile_protected" if {
	target
	data.forge.qa_data.lockfile_names[base_name]
	not lockfile_declared
}

lockfile_declared if {
	some a in scope_list("declared")
	glob_match(a, target)
}

write_denials contains "delete_of_test_file" if {
	kind == "delete"
	target
	some g in data.forge.qa_data.test_file_globs
	glob_match(g, target)
}

write_details contains sprintf("realpath: %s", [target]) if {
	target
	count(write_denials) > 0
}

# ---- exec -----------------------------------------------------------------------
exec_argv := input.argv if {
	count(object.get(input, "argv", [])) > 0
} else := [t |
	some t in regex.split(`\s+`, trim_space(object.get(input, "command", "")))
	t != ""
]

program := parts[count(parts) - 1] if {
	exec_argv[0]
	parts := split(exec_argv[0], "/")
}

args := array.slice(exec_argv, 1, count(exec_argv))

program_allowed if data.forge.qa_data.base_commands[program]

program_allowed if program in scope_list("commands")

exec_denials contains "missing_command" if {
	not program
}

exec_denials contains "shell_syntax_forbidden" if {
	some ch in data.forge.qa_data.shell_metacharacters
	contains(object.get(input, "command", ""), ch)
}

exec_denials contains "command_not_allowed" if {
	program
	not program_allowed
}

exec_allows contains sprintf("command_allowed: %s", [program]) if {
	program_allowed
}

exec_details contains sprintf("command: %s", [program]) if {
	count(exec_denials) > 0
	program
}

# git: read-only subcommands only; push only from the harness commit step.
git_positional contains i if {
	program == "git"
	some i, a in args
	not startswith(a, "-")
	not git_option_value(i)
}

git_option_value(i) if {
	i > 0
	data.forge.qa_data.git_global_options_with_value[args[i - 1]]
}

git_subcommand := args[min(git_positional)] if count(git_positional) > 0

exec_denials contains "git_push_forbidden" if {
	git_subcommand == "push"
	not object.get(scope, "harness_commit", false)
}

exec_denials contains "git_subcommand_forbidden" if {
	git_subcommand
	git_subcommand != "push"
	not data.forge.qa_data.git_readonly_subcommands[git_subcommand]
}

# rm: every target must live under the sandbox tmp directory.
rm_targets := [a |
	program == "rm"
	some a in args
	not startswith(a, "-")
]

rm_recursive if {
	program == "rm"
	some a in args
	a == "--recursive"
}

rm_recursive if {
	program == "rm"
	some a in args
	startswith(a, "-")
	not startswith(a, "--")
	regex.match(`[rR]`, a)
}

in_sandbox_tmp(t) if {
	not contains(t, "..")
	some g in data.forge.qa_data.sandbox_tmp_globs
	glob.match(g, ["/"], t)
}

rm_outside_sandbox if {
	some t in rm_targets
	not in_sandbox_tmp(t)
}

exec_denials contains "rm_needs_target" if {
	program == "rm"
	count(rm_targets) == 0
}

exec_denials contains "rm_rf_outside_sandbox" if {
	rm_recursive
	rm_outside_sandbox
}

exec_denials contains "rm_outside_sandbox" if {
	program == "rm"
	not rm_recursive
	rm_outside_sandbox
}

# ---- network --------------------------------------------------------------------
host := lower(object.get(input, "host", ""))

hostname := split(host, ":")[0]

net_allows contains sprintf("host_allowed: %s", [e]) if {
	host != ""
	some e in scope_list("hosts")
	net_entry_matches(lower(e))
}

net_entry_matches(e) if glob.match(e, ["."], host)

net_entry_matches(e) if glob.match(e, ["."], hostname)

net_denials contains "missing_host" if {
	host == ""
}

net_denials contains "host_not_allowed" if {
	host != ""
	count(net_allows) == 0
}

net_details contains sprintf("host: %s", [host]) if count(net_denials) > 0

# ---- decision -------------------------------------------------------------------
write_decision := decide(write_allows, write_denials, write_details)

exec_decision := decide(exec_allows, exec_denials, exec_details)

network_decision := decide(net_allows, net_denials, net_details)

decide(allows, denials, details) := {"allow": true, "reasons": sort(allows)} if {
	count(denials) == 0
	count(allows) > 0
} else := {"allow": false, "reasons": array.concat(sort(denials), sort(details))} if {
	count(denials) > 0
} else := {"allow": false, "reasons": ["default_deny"]}

decision := write_decision if kind in {"write", "delete"}

else := exec_decision if kind == "exec"

else := network_decision if kind == "network"

else := {"allow": false, "reasons": ["unknown_kind"]}

allow := decision.allow
