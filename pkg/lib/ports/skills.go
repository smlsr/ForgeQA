package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Skills is the skill catalog and runner. Skills are data; code never names one.
type Skills interface {
	// ForProject returns the manifests pinned or enabled for the project.
	ForProject(ctx context.Context, projectID string) ([]common.SkillManifest, error)
	// Enabled reports whether the project may use the skill. An unknown key is false, not an error.
	Enabled(ctx context.Context, projectID, key string) (bool, error)
	// Author turns a test case into the authoring ticket for skill.
	Author(ctx context.Context, skill common.SkillManifest, c common.TestCase) (common.TestAuthoringTicket, error)
	// Execute runs the skill's tests in the session and returns the suite result.
	Execute(ctx context.Context, session Session, skill common.SkillManifest, params map[string]string) (common.SuiteResult, error)
	// SelfTest runs the skill's own selftest and returns its result.
	SelfTest(ctx context.Context, skill common.SkillManifest) (common.SuiteResult, error)
}
