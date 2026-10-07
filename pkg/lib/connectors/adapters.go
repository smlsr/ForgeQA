package connectors

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TrackerAdapter is the issue tracker every connector implements (Jira Cloud,
// Jira DC, Jira Rovo MCP, the logging no-op, a mock).
type TrackerAdapter = ports.Tracker

// ScmAdapter is the source-control host every connector implements (Bitbucket,
// GitHub, GitLab, a local folder, a mock). Pushing a commit goes through the git
// port, not through the host adapter.
type ScmAdapter = ports.Scm

// Prober is what a connector kind outside the tracker and SCM roles
// (object_store, model_router, otel, slack, teams) offers the framework. Its
// owning ticket implements it; the framework only stores the result.
type Prober interface {
	// Probe checks authentication with a minimal read.
	Probe(ctx context.Context) (common.ConnectorProbe, error)
}

// Role is the part a connector kind plays for the pipeline.
type Role string

// Declared roles.
const (
	RoleTracker Role = "tracker"
	RoleScm     Role = "scm"
	RoleOther   Role = "other"
)

// Kinds that the mock connectors register under. They are not values of
// common.ConnectorKind: qa_connectors.kind is free text and the mocks exist for
// tests and local runs only.
const (
	KindMockTracker = "mock_tracker"
	KindMockScm     = "mock_scm"
)

// RoleOf returns the role of a built-in connector kind. Unknown kinds are
// RoleOther.
func RoleOf(kind string) Role {
	switch common.ConnectorKind(kind) {
	case common.ConnectorJiraCloud, common.ConnectorJiraDc, common.ConnectorJiraRovoMcp:
		return RoleTracker
	case common.ConnectorBitbucket, common.ConnectorBitbucketDc, common.ConnectorGithub, common.ConnectorGitlab, common.ConnectorLocalFs:
		return RoleScm
	}
	switch kind {
	case KindMockTracker:
		return RoleTracker
	case KindMockScm:
		return RoleScm
	}
	return RoleOther
}
