// Package git runs the git CLI for FORGE-QA: cloning a project repository with a
// short-lived token, creating the qa/* branch, committing with Forge trailers,
// pushing only branches the product may write, and diffing with rename
// detection. Client implements ports.Git, so the pipeline, the sandbox clone step
// and the promotion flow consume the port and never this package directly.
//
// Credentials never appear in a URL, an argument, a log line or the clone's
// config. A token travels in a credential.helper=store file (mode 0600, in a 0700
// directory) that exists only while one git command runs. Cache keeps one clone
// per project and repository under QA_REPO_CACHE_DIR and evicts the least
// recently used ones when the directory outgrows its size limit.
package git
