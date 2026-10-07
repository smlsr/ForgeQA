package config

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Loadable is what Reader reads from: an Engine or a Loader.
type Loadable interface {
	Effective(ctx context.Context, projectID string) (Config, Sources, error)
}

// Reader implements ports.ConfigReader on top of the engine.
type Reader struct{ From Loadable }

var _ ports.ConfigReader = Reader{}

// LoaderSource adapts a Loader to Loadable.
type LoaderSource struct{ *Loader }

// Effective implements Loadable with the cache.
func (s LoaderSource) Effective(ctx context.Context, projectID string) (Config, Sources, error) {
	return s.Load(ctx, projectID)
}

// Effective implements ports.ConfigReader. The sources are the qa keys without
// the "qa." prefix, for example manualQueue.slaHours.
func (r Reader) Effective(ctx context.Context, projectID string) (common.ProjectConfig, common.ConfigSources, error) {
	cfg, sources, err := r.From.Effective(ctx, projectID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return common.ProjectConfig{}, nil, fmt.Errorf("%w: project %s", ports.ErrNotFound, projectID)
		}
		if errors.Is(err, ErrInvalid) {
			return common.ProjectConfig{}, nil, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
		}
		return common.ProjectConfig{}, nil, err
	}
	qa, err := cfg.QA()
	if err != nil {
		return common.ProjectConfig{}, nil, err
	}
	out := common.ConfigSources{}
	for k, v := range sources {
		if rest, ok := strings.CutPrefix(k, string(KindQA)+"."); ok {
			out[rest] = v
		}
	}
	return qa, out, nil
}
