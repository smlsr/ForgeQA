// Package localfs is the SCM connector for a repository on the local disk: a
// working copy or a bare repository, given as a path or a file:// URL. Fixtures,
// air-gapped projects and the promotion flow use it where Bitbucket, GitHub or
// GitLab would be.
//
// Files, blame, search and diffs are read with git. There is no hosting service
// behind it, so pull requests, their comments and commit statuses are JSON files
// in a .forge-qa folder at the root of the repository, where a fixture can read
// and assert them. Webhooks are not supported: the poller reads the repository.
package localfs
