// Package datasets is the synthetic data engine (W-028). A [Schema] names
// tables, columns and generators; [Build] turns a schema and a seed into rows
// that are the same on every machine and every run, with foreign keys that
// always point at an existing parent row.
//
// The pieces:
//
//   - schema.go and validate.go: the schema shape, its checks and the PII guard.
//   - rng.go, locales.go, gen.go, build.go: a PCG random source, embedded
//     faker-like tables and the generators. Nothing here reads real data, the
//     clock or the network.
//   - render.go: json, csv and Postgres INSERT output of one [Data].
//   - engine.go: [Engine] stores each version under datasets/{name}/v{N}/ in the
//     object store with a manifest and records a qa_datasets row through a
//     [Catalog].
//   - port.go: [Port] adapts the engine to ports.Datasets.
package datasets
