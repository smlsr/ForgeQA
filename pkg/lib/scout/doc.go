// Package scout reads a repository and proposes how to test it. Scan walks the
// repositories through a read-only fs.FS within a time budget and returns a Report:
// languages and frameworks, CI files and their test steps, Makefile targets, run
// and test commands from README, AGENTS.md and CONTRIBUTING, Dockerfiles, compose
// services with capabilities, OpenAPI files, migrations, env example key names,
// test roots with their frameworks, voice paths and service kinds. From those
// facts it proposes MEMORY entries, areas, environments, connectors, skills and
// test commands, and marks each against what the project already has as new,
// unchanged or conflict.
//
// Engine wraps Scan for the three modes: setup (synchronous, 60 s), on demand
// (bus scout.requested) and nightly. It saves qa_scout_runs, publishes
// scout.finished, and in nightly mode only stores proposed memory entries.
// Nothing here applies a proposal.
//
// The detection tables, including the skill recommendation rules, are data in
// tables.yaml.
package scout
