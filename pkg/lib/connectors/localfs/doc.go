// Package localfs is the local_fs source-control connector: a ports.Scm over a
// repository on disk, addressed by a path or a file:// URL. Reads go through
// git. Pull requests, comments and commit statuses have no host to live on, so
// they are JSON files under .forge-qa/ in the repository, where a fixture can
// read them back. Webhooks are not supported; the poller reads the repository.
package localfs
