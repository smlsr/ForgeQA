// Package git runs the git CLI for FORGE-QA: shallow clones with a short-lived
// token, branches, commits that carry the Forge trailers, pushes limited to
// qa/* and feature/* branches, rename-aware diffs and self-commit detection. It
// also offers the read helpers the local_fs connector needs and a size-bounded
// repository cache.
//
// Client implements ports.Git. Everything else in the package is reached through
// the Client or the Cache.
package git
