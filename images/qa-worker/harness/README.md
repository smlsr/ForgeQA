# qa-worker harness files

The authoring worker (stage S08, `pkg/lib/stages/s08author`) runs one coding
harness per authoring ticket inside a sandbox session. This folder documents
what the skill images must provide for that and holds the example MCP file the
adapters render. It adds no layer to `images/qa-worker/Dockerfile`: the harness
CLIs run in the `images/skill-*` sandbox images, never in the worker.

## What a skill image provides

| Harness (kind) | Binary on `PATH` | Pinned in |
|---|---|---|
| `opencode-local` | `opencode` | `versions.yaml` (skill images) |
| `cursor-cli` | `cursor-agent` | `versions.yaml` (skill images) |
| `claude-code-cli` | `claude` | `versions.yaml` (skill images) |
| `forge` | none: Forge's sandbox-agent runs OpenCode | Forge |
| `fake` | none: tests only | n/a |

MCP servers a skill lists in `mcpTools` start inside the same image:
`playwright-mcp` (`mcp-server-playwright`, pinned by `PLAYWRIGHT_MCP_VERSION`
in `images/skill-ui`), `openapi` (`qa-openapi-tool mcp`) and the optional
`serena`. `mcp.example.json` shows the file an adapter stages as
`.qa-task/mcp.json` when `playwright-ui` is selected.

## Contract with the adapters

- The adapter stages a read-only task bundle under `.qa-task/` in the workspace:
  `TASK.md`, `MEMORY.md`, `CONVENTIONS.md`, `RESULT.schema.json`, `mcp.json` and
  `skills/<key>/{SKILL.md,templates/**,examples/**}`. Only the selected skills
  are present.
- The agent writes `RESULT.json` at the workspace root:
  `{summary, filesChanged[], testsAdded[], testsAmended[], openQuestions[]}`.
- The agent gets the model proxy endpoint (`QA_MODEL_PROXY_URL`, plus
  `ANTHROPIC_BASE_URL` and `OPENAI_BASE_URL`), never a provider key. The sandbox
  refuses key-like environment variables; the CLIs read the placeholder
  `qa-model-proxy` from their config files (`.qa-task/opencode.json`,
  `.qa-task/claude-settings.json`). `cmd/qa-modelproxy` swaps in the real
  credential and ledgers each call.
- The workspace write scope is the project's `writeScope.allow` plus the skills'
  `outputPaths`, plus the adapters' own files (`.qa-task/**`, `RESULT.json`,
  `.cursor/mcp.json`). The worker drops those files from the diff.
