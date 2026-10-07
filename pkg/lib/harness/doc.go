// Package harness implements ports.Harness: the coding agent that authors tests
// inside a sandbox session for stage S08.
//
// BuildTask assembles the work order: the authoring ticket, plan cases and
// steps, the selected skills' SKILL.md, templates and examples, MEMORY
// excerpts, conventions and the explicit write rules. It returns a
// common.HarnessTask whose Files hold the read-only task bundle under
// .qa-task/, including the MCP configuration the selected skills ask for.
//
// Adapters run one harness each: opencode-local, cursor-cli and claude-code-cli
// execute the CLI in the session, forge hands the job to sandbox-agent, and Fake
// writes scripted files for stage tests. Every adapter stages the bundle, runs
// the agent, reports its token and cost usage to the Meter in the context, and
// returns the RESULT.json the agent wrote. A missing RESULT.json is
// ErrNoResult. No adapter ever passes a provider API key to the agent: it
// receives the model proxy endpoint only.
package harness
