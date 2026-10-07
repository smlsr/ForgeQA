// Package models is the model router behind ports.Models. Stages call a
// logical model (qa-planner, qa-judge, ...) and never a vendor SDK. The Router
// resolves the logical name to a provider route (project row, platform default
// row, then QA_MODEL_* defaults), checks the run budget, calls the provider
// with retries, enforces JSON mode, prices the call, writes one qa_work_ledger
// entry per provider call and publishes com.forgeqa.ledger.appended.
//
// Prompt and completion bodies are never logged, traced or put on the bus.
// QA_MODEL_DEBUG_DUMP=<dir> writes them to local disk and is honoured only when
// QA_ENV=dev.
package models
