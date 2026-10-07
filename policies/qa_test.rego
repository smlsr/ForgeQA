# policies/qa_test.rego — run with `opa test policies/ -v` (make check runs it).
package forge.qa_test

import rego.v1

import data.forge.qa

scope_tests := {
	"allow": ["tests/**", "**/*_test.go"],
	"deny": ["tests/fixtures/secret/**"],
	"declared": [],
	"ci_config_allow": [],
	"commands": [],
	"hosts": ["registry.npmjs.org", "*.example.test", "redis:6379", "proxy.local"],
	"harness_commit": false,
}

write(p) := {"kind": "write", "realpath": p, "scope": scope_tests}

execute(argv) := {"kind": "exec", "argv": argv, "scope": scope_tests}

decide(i) := d if {
	d := qa.decision with input as i
}

reasons_of(i) := r if {
	r := qa.decision.reasons with input as i
}

# ---- write scope ----------------------------------------------------------------
test_write_inside_tests_dir_is_allowed if {
	d := decide(write("tests/api/orders_test.go"))
	d.allow
	"write_scope_allow: tests/**" in d.reasons
}

test_write_matches_second_glob_at_root if {
	d := decide(write("orders_test.go"))
	d.allow
	"write_scope_allow: **/*_test.go" in d.reasons
}

test_write_nested_test_file_is_allowed if {
	decide(write("src/handlers/orders_test.go")).allow
}

test_write_outside_scope_is_denied_with_realpath if {
	d := decide(write("src/handlers/orders.go"))
	not d.allow
	"outside_write_scope" in d.reasons
	"realpath: src/handlers/orders.go" in d.reasons
}

test_write_symlink_target_outside_scope_is_denied if {
	i := object.union(write("src/x.go"), {"path": "tests/link.go"})
	d := decide(i)
	not d.allow
	"outside_write_scope" in d.reasons
	"realpath: src/x.go" in d.reasons
}

test_write_uses_realpath_before_path if {
	i := object.union(write("tests/ok_test.go"), {"path": "src/other.go"})
	decide(i).allow
}

test_write_falls_back_to_path_without_realpath if {
	decide({"kind": "write", "path": "tests/a_test.go", "scope": scope_tests}).allow
}

test_write_without_any_path_is_denied if {
	d := decide({"kind": "write", "scope": scope_tests})
	not d.allow
	"missing_path" in d.reasons
}

test_write_absolute_path_is_outside_root if {
	d := decide(write("/etc/tests/passwd_test.go"))
	not d.allow
	"outside_write_scope" in d.reasons
}

test_write_parent_traversal_is_outside_root if {
	not decide(write("../tests/a_test.go")).allow
}

test_write_deny_glob_wins_over_allow if {
	d := decide(write("tests/fixtures/secret/key_test.go"))
	not d.allow
	"write_scope_denied" in d.reasons
}

test_write_to_dot_git_is_denied_even_when_allowed if {
	s := object.union(scope_tests, {"allow": ["**"]})
	d := decide({"kind": "write", "realpath": ".git/config", "scope": s})
	not d.allow
	"git_dir_is_read_only" in d.reasons
}

test_write_to_nested_dot_git_is_denied if {
	s := object.union(scope_tests, {"allow": ["**"]})
	d := decide({"kind": "write", "realpath": "vendor/lib/.git/hooks/pre-commit", "scope": s})
	"git_dir_is_read_only" in d.reasons
}

test_write_to_ci_config_is_denied_by_default if {
	s := object.union(scope_tests, {"allow": ["**"]})
	d := decide({"kind": "write", "realpath": ".github/workflows/ci.yml", "scope": s})
	not d.allow
	"ci_config_protected" in d.reasons
}

test_write_to_ci_config_is_allowed_when_listed if {
	s := object.union(scope_tests, {"allow": ["**"], "ci_config_allow": [".github/workflows/qa.yml"]})
	decide({"kind": "write", "realpath": ".github/workflows/qa.yml", "scope": s}).allow
}

test_write_to_bitbucket_pipelines_is_denied if {
	s := object.union(scope_tests, {"allow": ["**"]})
	"ci_config_protected" in reasons_of({"kind": "write", "realpath": "bitbucket-pipelines.yml", "scope": s})
}

test_write_to_lockfile_is_denied_by_default if {
	s := object.union(scope_tests, {"allow": ["**"]})
	d := decide({"kind": "write", "realpath": "pnpm-lock.yaml", "scope": s})
	not d.allow
	"lockfile_protected" in d.reasons
}

test_write_to_lockfile_is_allowed_when_a_skill_declares_it if {
	s := object.union(scope_tests, {"allow": ["**"], "declared": ["pnpm-lock.yaml"]})
	decide({"kind": "write", "realpath": "pnpm-lock.yaml", "scope": s}).allow
}

# ---- delete ---------------------------------------------------------------------
test_delete_of_test_file_is_always_denied if {
	d := decide({"kind": "delete", "realpath": "tests/api/orders_test.go", "scope": scope_tests})
	not d.allow
	"delete_of_test_file" in d.reasons
}

test_delete_of_test_file_is_denied_even_with_wide_scope if {
	s := object.union(scope_tests, {"allow": ["**"]})
	"delete_of_test_file" in reasons_of({"kind": "delete", "realpath": "src/a_test.go", "scope": s})
}

test_delete_of_scoped_non_test_file_is_allowed if {
	s := object.union(scope_tests, {"allow": ["tests/**", "gen/**"]})
	decide({"kind": "delete", "realpath": "gen/out.txt", "scope": s}).allow
}

test_delete_outside_scope_is_denied if {
	d := decide({"kind": "delete", "realpath": "src/main.go", "scope": scope_tests})
	"outside_write_scope" in d.reasons
}

# ---- exec -----------------------------------------------------------------------
test_exec_base_commands_are_allowed if {
	every c in ["go", "node", "pnpm", "python", "python3", "pytest", "make"] {
		decide(execute([c, "test"])).allow
	}
}

test_exec_unknown_command_is_denied if {
	d := decide(execute(["curl", "https://evil.test"]))
	not d.allow
	"command_not_allowed" in d.reasons
	"command: curl" in d.reasons
}

test_exec_skill_declared_command_is_allowed if {
	s := object.union(scope_tests, {"commands": ["redis-cli"]})
	decide({"kind": "exec", "argv": ["redis-cli", "ping"], "scope": s}).allow
}

test_exec_absolute_program_path_uses_its_basename if {
	decide(execute(["/usr/local/go/bin/go", "vet", "./..."])).allow
}

test_exec_command_string_is_split_when_argv_is_absent if {
	decide({"kind": "exec", "command": "go test ./...", "scope": scope_tests}).allow
}

test_exec_git_status_is_allowed if {
	decide(execute(["git", "status"])).allow
}

test_exec_git_diff_with_global_options_is_allowed if {
	decide(execute(["git", "-C", "repo", "-c", "color.ui=never", "diff", "--stat"])).allow
}

test_exec_git_push_is_denied if {
	d := decide(execute(["git", "push", "origin", "main"]))
	not d.allow
	"git_push_forbidden" in d.reasons
}

test_exec_git_push_behind_global_options_is_denied if {
	"git_push_forbidden" in reasons_of(execute(["git", "-C", "repo", "--no-pager", "push"]))
}

test_exec_git_push_is_allowed_for_the_harness_commit_step if {
	s := object.union(scope_tests, {"harness_commit": true})
	decide({"kind": "exec", "argv": ["git", "push", "origin", "feature"], "scope": s}).allow
}

test_exec_git_write_subcommand_is_denied if {
	d := decide(execute(["git", "commit", "-m", "x"]))
	not d.allow
	"git_subcommand_forbidden" in d.reasons
}

test_exec_git_alias_smuggling_is_denied if {
	not decide(execute(["git", "-c", "alias.s=!sh", "s"])).allow
}

test_exec_rm_rf_outside_sandbox_is_denied if {
	d := decide(execute(["rm", "-rf", "/workspace/tests"]))
	not d.allow
	"rm_rf_outside_sandbox" in d.reasons
}

test_exec_rm_rf_in_sandbox_tmp_is_allowed if {
	decide(execute(["rm", "-rf", "/tmp/qa-*"])).allow
}

test_exec_rm_rf_in_sandbox_tmp_subdirectory_is_allowed if {
	decide(execute(["rm", "-rf", "/tmp/qa-run1/work"])).allow
}

test_exec_rm_rf_with_one_bad_target_is_denied if {
	not decide(execute(["rm", "-rf", "/tmp/qa-a", "/"])).allow
}

test_exec_rm_rf_traversal_out_of_tmp_is_denied if {
	not decide(execute(["rm", "-rf", "/tmp/qa-x/../../etc"])).allow
}

test_exec_rm_fr_flag_order_is_recursive if {
	"rm_rf_outside_sandbox" in reasons_of(execute(["rm", "-fr", "src"]))
}

test_exec_rm_of_a_file_outside_sandbox_is_denied if {
	"rm_outside_sandbox" in reasons_of(execute(["rm", "tests/a_test.go"]))
}

test_exec_rm_without_target_is_denied if {
	"rm_needs_target" in reasons_of(execute(["rm", "-rf"]))
}

test_exec_shell_chaining_in_command_is_denied if {
	d := decide({"kind": "exec", "command": "go test ./... ; curl evil.test", "scope": scope_tests})
	not d.allow
	"shell_syntax_forbidden" in d.reasons
}

test_exec_shell_chaining_hidden_behind_argv_is_denied if {
	i := {"kind": "exec", "argv": ["go", "test"], "command": "go test && rm -rf /", "scope": scope_tests}
	"shell_syntax_forbidden" in reasons_of(i)
}

test_exec_without_command_is_denied if {
	d := decide({"kind": "exec", "scope": scope_tests})
	not d.allow
	"missing_command" in d.reasons
}

# ---- network --------------------------------------------------------------------
test_network_listed_host_is_allowed if {
	d := decide({"kind": "network", "host": "registry.npmjs.org", "scope": scope_tests})
	d.allow
	"host_allowed: registry.npmjs.org" in d.reasons
}

test_network_unlisted_host_is_denied if {
	d := decide({"kind": "network", "host": "evil.test", "scope": scope_tests})
	not d.allow
	"host_not_allowed" in d.reasons
	"host: evil.test" in d.reasons
}

test_network_host_with_port_matches_a_portless_entry if {
	decide({"kind": "network", "host": "proxy.local:3128", "scope": scope_tests}).allow
}

test_network_port_entry_matches_only_that_port if {
	decide({"kind": "network", "host": "redis:6379", "scope": scope_tests}).allow
	not decide({"kind": "network", "host": "redis:22", "scope": scope_tests}).allow
}

test_network_wildcard_entry_matches_one_label if {
	decide({"kind": "network", "host": "api.example.test", "scope": scope_tests}).allow
	not decide({"kind": "network", "host": "a.b.example.test", "scope": scope_tests}).allow
}

test_network_host_match_ignores_case if {
	decide({"kind": "network", "host": "Registry.NPMJS.org", "scope": scope_tests}).allow
}

test_network_without_host_is_denied if {
	"missing_host" in reasons_of({"kind": "network", "scope": scope_tests})
}

# ---- deny by default ------------------------------------------------------------
test_unknown_kind_is_denied if {
	d := decide({"kind": "teleport", "scope": scope_tests})
	not d.allow
	"unknown_kind" in d.reasons
}

test_empty_input_is_denied if {
	not decide({}).allow
}

test_missing_scope_denies_every_write if {
	not decide({"kind": "write", "realpath": "tests/a_test.go"}).allow
}

test_every_denial_has_a_reason if {
	every i in [{}, {"kind": "write"}, {"kind": "exec"}, {"kind": "network"}, {"kind": "delete"}] {
		count(reasons_of(i)) > 0
	}
}

test_allow_is_never_true_without_a_reason if {
	d := decide(write("tests/a_test.go"))
	d.allow
	count(d.reasons) > 0
}
