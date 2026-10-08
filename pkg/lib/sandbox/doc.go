// Package sandbox implements ports.Sandbox: isolated workspaces in which
// untrusted, model-written code runs against a target repository.
//
// Two implementations share one session core. The docker sandbox runs a
// non-root container with a read-only root file system on an internal network
// whose only neighbour is an egress proxy sidecar (cmd/qa-egress). The host
// sandbox runs in a temporary directory for development and refuses to start
// when QA_ENV=prod. Both pass every exec, write and delete through the
// injected ports.Policy before it happens, enforce the write scope after each
// command, report changes with git, collect artifacts and ledger the wall time
// of each session. Fake is the in-memory double for stage tests.
//
// The docker sandbox talks to the Docker Engine HTTP API directly (see
// dockerapi.go), so the package adds no module to go.mod.
package sandbox
