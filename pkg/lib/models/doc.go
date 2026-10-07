// Package models is the model router. Stages and skills call a logical model
// (qa-planner, qa-judge, ...) through Router.Complete or Router.Embed and never
// see a vendor SDK, a vendor model id or an API key.
//
// A call resolves its route (project row, then platform default row, then the
// QA_MODEL_* environment defaults), is checked against the run budget, goes to
// one provider adapter (bifrost, openai, anthropic, vertex, azure, ollama or
// mock) with retries on 429 and 5xx, is validated against the caller's JSON
// schema when it names one, is priced from the route's micros-per-1k prices,
// and is appended to the work ledger and announced as
// com.forgeqa.ledger.appended.
//
// Prompt and completion bodies are never logged, never put on a span and never
// published. Only QA_MODEL_DEBUG_DUMP in a dev environment writes them, to a
// local directory.
//
// Router implements ports.Models. Budget implements ports.Budget. LedgerSink
// has the method set of ports.LedgerSink, so the ledger recorder of the
// pipeline satisfies it as well.
package models
