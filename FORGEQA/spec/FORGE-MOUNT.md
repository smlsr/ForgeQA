# FORGE-MOUNT.md — running inside Forge with the same code (vFINAL-3)

Forge (the agentic engineering platform: Jira control plane, Symphony/Temporal dispatcher, sandbox
tiers gVisor/Firecracker/VM, sandbox-agent + OpenCode harness, Bifrost model router, Rovo MCP,
evidence service F-165, OPA policy F-181) calls FORGE-QA as its `qa` role. Nothing in a stage
knows which caller it serves.

## Adapter matrix

| interface (`pkg/lib/<x>/iface.go`) | standalone impl | Forge impl |
|---|---|---|
| TrackerAdapter | jira_cloud / jira_dc REST, mock, LoggingNoop | jira_rovo_mcp (Rovo MCP), falls back to REST |
| ScmAdapter | bitbucket / bitbucket_dc / github / gitlab / local_fs | same (Forge passes the repo policy + ref) |
| SandboxAdapter | docker / k8s-job / host | forge (sandbox-agent API; tier from ticket policy) |
| HarnessAdapter (authoring worker) | opencode-local / cursor-cli / claude-code-cli | Forge OpenCode harness via sandbox-agent |
| EvidenceStore | s3 / gcs / fs | forge (F-165 evidence service; marker-upserted comments parity) |
| ModelRouter | bifrost / openai / anthropic / vertex / azure / ollama / mock | bifrost logical names |
| PolicyEngine | embedded OPA (`policies/qa.rego`) | Forge OPA (F-181) with qa.rego appended |
| Executor | qa-worker loop (bus-driven) | Temporal activity per stage (`ForgeQaStageActivity`) called by Forge's TicketRun workflow |
| Events | Dapr qa-bus | Dapr qa-bus + Forge WorkerEvent stream |
| Console | apps/web/console standalone | same pages mounted at `/forge/qa/*` via `apps/web/console/src/mount` (+ `packages/ui`) |

## Contract with Forge
- Forge dispatches `RunRequest` with `caller=forge`, `forge{runId, sandboxAgentUrl, policy, contextPack}`.
- Each stage is one activity: idempotent on `(runId, stage)`, heartbeat every 30 s, retry policy from
  Forge; output = the same `qa_stage_results` row + bundle file. Run state lives in FORGE-QA's Postgres;
  Forge holds only the workflow handle.
- Forge's F-160 (old QA verdict) is superseded by `10-verdict.json`; F-165 comment marker parity
  (`<!-- forge:qa:{ticketRef} -->`).
- Logical models: `qa-planner-200k`, `qa-judge-64k`, `qa-author-200k|1m`, `qa-analyst-200k`,
  `qa-voice-writer-200k`, `qa-researcher-200k`, `qa-explorer-200k`, `qa-embed` resolved by Bifrost.
- Skills and strategies are the same folders; Forge mounts `skills/` read-only into the sandbox.

## Parity suite (Q-parity)
The e2e suite runs the fixture tickets through both executors (standalone worker vs Temporal
activities with fake Forge services) and asserts byte-identical stage outputs (after normalizing ids
and timestamps), identical verdicts, identical bundle file lists.
