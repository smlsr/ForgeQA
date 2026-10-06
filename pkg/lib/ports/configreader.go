package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ConfigReader merges every configuration layer for a project.
type ConfigReader interface {
	// Effective returns the merged project configuration and, per dotted key, the
	// layer that supplied it. An unknown project returns ErrNotFound.
	Effective(ctx context.Context, projectID string) (common.ProjectConfig, common.ConfigSources, error)
}
