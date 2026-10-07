// Package library is the engine of the approved test library. Every test,
// template, WAV, k6 script, dataset, verifier and scenario a run authors is
// registered here with a fingerprint and its provenance, so the next run can
// reuse it instead of writing it again.
//
// The engine keeps four rules:
//
//   - Register fingerprints the normalized content, upserts the asset by
//     (project, path, name) and adds a version only when the fingerprint
//     changed.
//   - RecordResult counts the outcome of a reused asset. An asset approves
//     itself after library.autoApproveAfterPasses clean passes in a row and
//     retires after library.retireAfterFails failures in a row.
//   - Approve, Retire and Reinstate are the human decisions of the console
//     (A-006); each writes an audit entry.
//   - Search and ForReuse rank assets by embedding similarity through the
//     qa-embed model, and by trigram similarity when no embedding is available.
//
// Persistence is the [Store] interface, the bus is [bus.Publisher] and every
// other collaborator is a port, so the engine runs against the fakes.
package library
