// Package policy is the embedded OPA implementation of ports.Policy. Every
// write, exec, network and delete a sandbox attempts is evaluated against
// policies/qa.rego before it happens. The engine denies by default and fails
// closed: a broken rego module, a failed evaluation, a panic or an unexpected
// result all produce Allow=false with reason policy_error and an error log.
//
// An Engine is built once from the embedded policies (New) and shared. A
// project overlay (writeScope allow and deny from qa.yaml, the sandbox egress
// allow-list, and per-skill grants taken from skill manifests) is merged with
// the grants of the skills named in each PolicyInput.Run at evaluation time, so
// one prepared query serves every project and run. The rules and base lists
// stay in policies/qa.rego and policies/data.json; this package only prepares
// the query, normalises paths against the workspace root and shapes the input.
//
// Middleware wraps a ports.Policy for the sandbox adapter (P-017) and the
// integrity checker: it resolves real paths with fsx.RealPath and turns a
// denial into a *DeniedError that matches ports.ErrPolicyDenied.
package policy
