package fakes

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Library keeps assets in memory, unique per project and fingerprint.
type Library struct {
	base
	assets map[string]*common.TestAsset
	order  []string
}

var _ ports.Library = (*Library)(nil)

// NewLibrary returns an empty library.
func NewLibrary() *Library { return &Library{assets: map[string]*common.TestAsset{}} }

// Approve marks an asset approved so ForReuse offers it.
func (f *Library) Approve(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.assets[id]
	if !ok {
		return fmt.Errorf("%w: asset %s", ports.ErrNotFound, id)
	}
	a.Approval = common.AssetApprovalApproved
	return nil
}

// ForReuse implements ports.Library.
func (f *Library) ForReuse(_ context.Context, projectID string, areas []string, skillKey, acText string) ([]common.TestAsset, error) {
	unlock, err := f.begin("ForReuse", projectID, skillKey)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var out []common.TestAsset
	for _, id := range f.order {
		a := f.assets[id]
		if a.ProjectID != projectID || a.Approval != common.AssetApprovalApproved || !a.Reusable || a.Retired {
			continue
		}
		if skillKey != "" && a.SkillKey != skillKey {
			continue
		}
		if len(areas) > 0 && !pathInAreas(a.Path, areas) {
			continue
		}
		out = append(out, *a)
	}
	return out, nil
}

func pathInAreas(path string, areas []string) bool {
	for _, area := range areas {
		if strings.HasPrefix(path, strings.TrimSuffix(area, "/")) {
			return true
		}
	}
	return false
}

// Register implements ports.Library.
func (f *Library) Register(_ context.Context, asset common.TestAsset) (common.TestAsset, error) {
	unlock, err := f.begin("Register", asset.ProjectID, asset.Fingerprint)
	if err != nil {
		return common.TestAsset{}, err
	}
	defer unlock()
	if asset.ProjectID == "" || asset.Fingerprint == "" {
		return common.TestAsset{}, fmt.Errorf("%w: asset needs projectId and fingerprint", ports.ErrInvalid)
	}
	for _, id := range f.order {
		if a := f.assets[id]; a.ProjectID == asset.ProjectID && a.Fingerprint == asset.Fingerprint {
			return *a, nil
		}
	}
	asset.ID = f.id()
	asset.Approval = common.AssetApprovalCandidate
	asset.Stats = &common.AssetStats{}
	f.assets[asset.ID] = &asset
	f.order = append(f.order, asset.ID)
	return asset, nil
}

// RecordResult implements ports.Library.
func (f *Library) RecordResult(_ context.Context, assetID string, passed bool) error {
	unlock, err := f.begin("RecordResult", assetID)
	if err != nil {
		return err
	}
	defer unlock()
	a, ok := f.assets[assetID]
	if !ok {
		return fmt.Errorf("%w: asset %s", ports.ErrNotFound, assetID)
	}
	stats := *a.Stats
	stats.Uses++
	if passed {
		stats.Passes++
	} else {
		stats.Fails++
	}
	ts := f.now()
	stats.LastUsedAt = &ts
	a.Stats = &stats
	return nil
}

// Search implements ports.Library.
func (f *Library) Search(_ context.Context, projectID, query string) ([]common.TestAsset, error) {
	unlock, err := f.begin("Search", projectID, query)
	if err != nil {
		return nil, err
	}
	defer unlock()
	q := strings.ToLower(query)
	var out []common.TestAsset
	for _, id := range f.order {
		a := f.assets[id]
		if a.ProjectID != projectID {
			continue
		}
		hay := strings.ToLower(a.Name + " " + a.Path)
		if a.Provenance != nil {
			hay += " " + strings.ToLower(a.Provenance.TicketRef+" "+a.Provenance.RunID)
		}
		if strings.Contains(hay, q) {
			out = append(out, *a)
		}
	}
	return out, nil
}
