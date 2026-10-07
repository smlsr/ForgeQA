// Package config is the config engine. The run store is the primary source of
// project configuration; files under .forge/qa/ in the repository are optional.
// Every change is a row of qa_config_revisions with a diff and an actor, and
// can be rolled back by writing a new revision.
//
// A kind is one configuration document: qa, thresholds, environments, areas,
// template, voice, strategy or memory. Effective merges, per kind and from the
// lowest layer up, the built-in defaults, the repository file (only when
// configSync is repo_file or both) and the latest revision of the store, and
// names the layer of every key. Put validates a document against the schema of
// its kind before it writes anything; Rollback and Sync build on Put, so every
// path to the store is validated the same way.
//
// Loader is the worker's read path: it caches Effective for 30 seconds and drops
// a project when com.forgeqa.config.revised arrives.
package config
