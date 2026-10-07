package library

import (
	"context"
	"fmt"
	"math"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Port returns the engine as ports.Library, the interface the rest of the
// worker consumes. The port is narrower than the engine: Register takes an
// asset whose fingerprint the caller already computed (no content), RecordResult
// takes a pass/fail flag, ForReuse returns approved assets only and Search
// matches name, path and provenance text.
func (l *Library) Port() ports.Library { return port{l} }

type port struct{ l *Library }

var _ ports.Library = port{}

// ForReuse implements ports.Library.
func (p port) ForReuse(ctx context.Context, projectID string, areas []string, skillKey, acText string) ([]common.TestAsset, error) {
	matches, err := p.l.ForReuse(ctx, projectID, areas, skillKey, acText)
	if err != nil {
		return nil, err
	}
	var out []common.TestAsset
	for _, m := range matches {
		if !m.Candidate {
			out = append(out, m.Asset)
		}
	}
	return out, nil
}

// Register implements ports.Library. A fingerprint the project already holds
// returns the stored asset.
func (p port) Register(ctx context.Context, asset common.TestAsset) (common.TestAsset, error) {
	if asset.ProjectID == "" || asset.Fingerprint == "" || asset.SkillKey == "" || asset.Path == "" || asset.Name == "" {
		return common.TestAsset{}, invalid("asset needs projectId, skillKey, path, name and fingerprint")
	}
	if asset.Kind == "" {
		asset.Kind = common.AssetKindTest
	}
	if !asset.Kind.Valid() {
		return common.TestAsset{}, invalid("asset kind %q is not a declared kind", asset.Kind)
	}
	recs, err := p.l.deps.Store.List(ctx, asset.ProjectID)
	if err != nil {
		return common.TestAsset{}, fmt.Errorf("library: list assets: %w", err)
	}
	for _, r := range recs {
		if r.Asset.Fingerprint == asset.Fingerprint {
			return r.Asset, nil
		}
	}
	run := Run{ProjectID: asset.ProjectID}
	in := Asset{Kind: asset.Kind, SkillKey: asset.SkillKey, Path: asset.Path, Name: asset.Name, ObjectKey: asset.ObjectKey, Origin: asset.Origin}
	if pv := asset.Provenance; pv != nil {
		run.RunID, run.TicketRef, run.StepsRev = pv.RunID, pv.TicketRef, pv.StepsRev
		in.ACIDs = pv.ACIDs
	}
	reg, err := p.l.register(ctx, run, in, asset.Fingerprint, "")
	return reg.Asset, err
}

// RecordResult implements ports.Library.
func (p port) RecordResult(ctx context.Context, assetID string, passed bool) error {
	status := common.TestStatusFail
	if passed {
		status = common.TestStatusPass
	}
	_, err := p.l.RecordResult(ctx, assetID, status, false)
	return err
}

// Search implements ports.Library.
func (p port) Search(ctx context.Context, projectID, query string) ([]common.TestAsset, error) {
	matches, err := p.l.Search(ctx, projectID, Query{ACText: query, Limit: math.MaxInt32})
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(query)
	var out []common.TestAsset
	for _, m := range matches {
		a := m.Asset
		hay := strings.ToLower(a.Name + " " + a.Path)
		if a.Provenance != nil {
			hay += " " + strings.ToLower(a.Provenance.TicketRef+" "+a.Provenance.RunID+" "+strings.Join(a.Provenance.ACIDs, " "))
		}
		if strings.Contains(hay, needle) {
			out = append(out, a)
		}
	}
	return out, nil
}
