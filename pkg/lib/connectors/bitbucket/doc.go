// Package bitbucket implements the source-control connectors for Bitbucket
// Cloud (kind "bitbucket", REST 2.0) and Bitbucket Data Center (kind
// "bitbucket_dc", REST 1.0).
//
// Both adapters satisfy ports.Scm and add what the frozen port cannot carry:
// GetPRDetail (files and forge-qa comments), VerifyWebhook (head sha, branch and
// ticket key), Poll (pull requests changed since a watermark) and the optional
// reviewers of OpenPR. Register binds both kinds in a connectors.Registry.
package bitbucket
