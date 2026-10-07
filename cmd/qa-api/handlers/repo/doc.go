// Package repo holds the repository routes of qa-api.
//
//	GET  /v1/repo/tree?ref=&path=&repo=     entries under a folder
//	GET  /v1/repo/file?ref=&path=&repo=     content (<= 1 MiB), binary flag, language guess
//	GET  /v1/repo/blame?ref=&path=&repo=    commit and author per line
//	GET  /v1/repo/prs?repo=                 open pull requests with the forge-qa check status
//	GET  /v1/repo/pr/{id}?repo=             one pull request: files and forge-qa comments
//	GET  /v1/repo/search?q=&repo=           code search, at most 200 hits
//	POST /v1/repo/propose                   open a PR that adds or changes test-path files
//
// Every route reads the project from the request context, where the auth
// middleware put it, and the repository from the Resolver: the repo named by
// ?repo=, otherwise the first repository of the project. Reads are cached for
// 60 seconds per (project, repo, operation, ref, path). A path that matches a
// mask glob is never returned. A propose path that the policy engine does not
// allow for writing is refused with 422 outside_write_scope before any branch
// exists.
package repo
