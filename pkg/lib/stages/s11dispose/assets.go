package s11dispose

import (
	"context"
	"fmt"
	"path"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// UnclassifiedSkill is the skill key of an authored test that no S06 plan case names.
const UnclassifiedSkill = "unclassified"

// AssetResult is one authored test the stage registered.
type AssetResult struct {
	Path    string `json:"path"`
	AssetID string `json:"assetId"`
	Version int    `json:"version"`
	Created bool   `json:"created"`
	Changed bool   `json:"changed"`
}

type scmContent struct{ scm ports.Scm }

func (c scmContent) Content(ctx context.Context, run common.Run, p string) ([]byte, error) {
	if run.Ref == nil || (run.Ref.Branch == "" && run.Ref.Commit == "") {
		return nil, fmt.Errorf("%w: run %s has no branch or commit to read %s from", ports.ErrInvalid, run.ID, p)
	}
	ref := run.Ref.Branch
	if ref == "" {
		ref = run.Ref.Commit
	}
	return c.scm.GetFile(ctx, ref, p)
}

// registerAssets registers the tests S08 added as library candidates and
// links them to their criteria in the inventory. A test that cannot be read or
// registered is reported in the second result and never fails the run.
func (s *Stage) registerAssets(ctx context.Context, rc *pipeline.RunContext, run common.Run) ([]AssetResult, []string) {
	var authored common.AuthoringResult
	if err := rc.DecodeOutput(common.StageS08, &authored); err != nil || len(authored.TestsAdded) == 0 {
		return nil, nil
	}
	var plan common.PlanOutput
	_ = rc.DecodeOutput(common.StageS06, &plan)
	acTexts := map[string]string{}
	if rc.Ticket != nil {
		for _, ac := range rc.Ticket.AcceptanceCriteria {
			acTexts[ac.ID] = ac.Text
		}
	}
	src := s.cfg.Content
	if src == nil && rc.Adapters.Scm != nil {
		src = scmContent{rc.Adapters.Scm}
	}

	var (
		results []AssetResult
		errs    []string
		links   []TestLink
		seen    = map[string]bool{}
	)
	for _, p := range authored.TestsAdded {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		skill, acIDs := caseFor(plan.Plan.Cases, p)
		links = append(links, TestLink{Path: p, ACIDs: acIDs})
		if s.cfg.Assets == nil {
			continue
		}
		if src == nil {
			errs = append(errs, p+": no content source")
			continue
		}
		body, err := src.Content(ctx, run, p)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: read: %v", p, err))
			continue
		}
		var texts []string
		for _, id := range acIDs {
			if t := acTexts[id]; t != "" {
				texts = append(texts, t)
			}
		}
		reg, err := s.cfg.Assets.Register(ctx,
			library.Run{ProjectID: run.ProjectID, RunID: run.ID, TicketRef: run.TicketRef, StepsRev: plan.Steps.Revision},
			library.Asset{Kind: common.AssetKindTest, SkillKey: skill, Path: p, Name: path.Base(p), Content: body, ACIDs: acIDs, ACTexts: texts},
		)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: register: %v", p, err))
			if reg.Asset.ID == "" {
				continue
			}
		}
		results = append(results, AssetResult{Path: p, AssetID: reg.Asset.ID, Version: reg.Version, Created: reg.Created, Changed: reg.Changed})
	}
	if s.cfg.Inventory != nil && len(links) > 0 {
		if err := s.cfg.Inventory.MapTests(ctx, run.ProjectID, run.TicketRef, links); err != nil {
			errs = append(errs, "inventory: "+err.Error())
		}
	}
	for _, e := range errs {
		rc.Logger.Warn().Str("detail", e).Msg("authored test not fully registered")
	}
	return results, errs
}

// caseFor returns the skill and the criteria of the S06 cases that write p.
func caseFor(cases []common.TestCase, p string) (string, []string) {
	skill := ""
	var acIDs []string
	seen := map[string]bool{}
	for _, c := range cases {
		if c.Path != p {
			continue
		}
		if skill == "" {
			skill = c.SkillKey
		}
		for _, id := range c.ACIDs {
			if !seen[id] {
				seen[id] = true
				acIDs = append(acIDs, id)
			}
		}
	}
	if skill == "" {
		skill = UnclassifiedSkill
	}
	return skill, acIDs
}
