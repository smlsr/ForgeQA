# policies/qa.rego — extends F-181. Input: { role, tool, action, path, repo, stage, spendUsd, ceilingUsd, egressHost, project }
package forge.qa

import rego.v1

qa_roles := {"qa", "qa-author", "qa-analyst", "qa-explorer"}

default allow_write := false
default allow_tool := false
default allow_egress := false
default allow_spend := false

# ---- write scope ---------------------------------------------------------------
allow_write if {
  input.role in qa_roles
  some p in data.forge.qa.allowed_write_globs[input.repo]
  glob.match(p, ["/"], input.path)
  not denied_path
}
denied_path if {
  some d in data.forge.qa.denied_write_globs[input.repo]
  glob.match(d, ["/"], input.path)
}
denied_path if startswith(input.path, ".git/")
denied_path if endswith(input.path, ".snap"); not input.project.visualApproved
denied_path if input.path == "package.json"; not input.project.allowDevDeps

# ---- tools ---------------------------------------------------------------------
author_tools := {"fs.read", "fs.write", "fs.edit", "shell.test", "shell.pkg", "mcp.playwright", "mcp.devtools", "mcp.serena", "mcp.openapi"}
analyst_tools := {"fs.read", "mcp.serena", "evidence.read"}
explorer_tools := {"mcp.playwright", "mcp.devtools", "fs.read"}
allow_tool if { input.role == "qa-author"; input.tool in author_tools }
allow_tool if { input.role == "qa";        input.tool in author_tools }
allow_tool if { input.role == "qa-analyst"; input.tool in analyst_tools }
allow_tool if { input.role == "qa-explorer"; input.tool in explorer_tools }

# ---- egress --------------------------------------------------------------------
allow_egress if { input.egressHost in data.forge.qa.egress_allow[input.repo] }
allow_egress if { input.egressHost in data.forge.qa.egress_allow_global }   # registries, model endpoint, evidence, E2E, TTS

# ---- spend ---------------------------------------------------------------------
allow_spend if { input.spendUsd <= input.ceilingUsd }

decision := {"allow_write": allow_write, "allow_tool": allow_tool, "allow_egress": allow_egress, "allow_spend": allow_spend}
