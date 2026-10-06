package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type projectConfig struct {
	cfg     common.ProjectConfig
	sources common.ConfigSources
}

// ConfigReader returns static per-project configuration.
type ConfigReader struct {
	base
	projects map[string]projectConfig
}

var _ ports.ConfigReader = (*ConfigReader)(nil)

// NewConfigReader returns a reader that knows no project.
func NewConfigReader() *ConfigReader { return &ConfigReader{projects: map[string]projectConfig{}} }

// Set stores the configuration and sources of a project.
func (f *ConfigReader) Set(projectID string, cfg common.ProjectConfig, sources common.ConfigSources) *ConfigReader {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.projects[projectID] = projectConfig{cfg: cfg, sources: sources}
	return f
}

// Effective implements ports.ConfigReader.
func (f *ConfigReader) Effective(_ context.Context, projectID string) (common.ProjectConfig, common.ConfigSources, error) {
	unlock, err := f.begin("Effective", projectID)
	if err != nil {
		return common.ProjectConfig{}, nil, err
	}
	defer unlock()
	if projectID == "" {
		return common.ProjectConfig{}, nil, fmt.Errorf("%w: project id is required", ports.ErrInvalid)
	}
	p, ok := f.projects[projectID]
	if !ok {
		return common.ProjectConfig{}, nil, fmt.Errorf("%w: project %s", ports.ErrNotFound, projectID)
	}
	return p.cfg, p.sources, nil
}
