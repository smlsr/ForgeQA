package s11dispose

import (
	"context"
	"fmt"
	"path"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// AssetSource reads the body of a test file the run authored, so S11 can
// fingerprint it. The default reads it from the SCM at the run's commit or branch.
type AssetSource interface {
	Content(ctx context.Context, run common.Run, filePath string) ([]byte, error)
}

type scmSource struct{ scm ports.Scm }

func (s scmSource) Content(ctx context.Context, run common.Run, filePath string) ([]byte, error) {
	if run.Ref == nil || (run.Ref.Commit == "" && run.Ref.Branch == "") {
		return nil, fmt.Errorf("%w: run %s has no commit or branch to read %s from", ports.ErrNotFound, run.ID, filePath)
	}
	ref := run.Ref.Commit
	if ref == "" {
		ref = run.Ref.Branch
	}
	return s.scm.GetFile(ctx, ref, filePath)
}

// authored is a test file S08 wrote or amended, with what it proves.
type authored struct {
	path     string
	skillKey string
	acIDs    []string
}

// authoredFiles pairs every test S08 added or amended with the plan case that
// asked for it (same path), which says the skill and the criteria. A file no
// case names falls back to the skill and criteria of the cases the plan marked
// new or amend; a plan with none leaves it out and says so in skipped.
func authoredFiles(s08 common.AuthoringResult, plan common.PlanOutput) (files []authored, skipped []string) {
	paths := append(append([]string(nil), s08.TestsAdded...), s08.TestsAmended...)
	sort.Strings(paths)
	var fallbackSkill string
	var fallbackACs []string
	for _, c := range plan.Plan.Cases {
		if c.Decision != common.DecisionNew && c.Decision != common.DecisionAmend {
			continue
		}
		if fallbackSkill == "" {
			fallbackSkill = c.SkillKey
		}
		fallbackACs = union(fallbackACs, c.ACIDs)
	}
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		a := authored{path: p}
		for _, c := range plan.Plan.Cases {
			if c.Path == p {
				if a.skillKey == "" {
					a.skillKey = c.SkillKey
				}
				a.acIDs = union(a.acIDs, c.ACIDs)
			}
		}
		if a.skillKey == "" {
			a.skillKey, a.acIDs = fallbackSkill, fallbackACs
		}
		if a.skillKey == "" {
			skipped = append(skipped, p)
			continue
		}
		files = append(files, a)
	}
	return files, skipped
}

func union(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, x := range b {
		if !contains(out, x) {
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// registerAssets registers the authored files as library candidates with
// provenance {runId, ticketRef, stepsRev, acIds} and records the criteria they
// prove in the inventory. A file that cannot be read or registered is reported
// in the warnings and never fails the run: the verdict is already final.
func (s *Stage) registerAssets(ctx context.Context, rc registerContext) (warnings []string) {
	if len(rc.files) == 0 {
		return nil
	}
	lib := rc.library
	if lib == nil {
		return []string{"assets not registered: no library port"}
	}
	for _, f := range rc.files {
		body, err := rc.source.Content(ctx, rc.run, f.path)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("asset %s not registered: %v", f.path, err))
			continue
		}
		asset := common.TestAsset{
			ProjectID: rc.run.ProjectID, SkillKey: f.skillKey, Path: f.path, Name: path.Base(f.path),
			Fingerprint: library.Fingerprint(body), Origin: common.AssetOriginRun, Kind: common.AssetKindTest,
			Approval: common.AssetApprovalCandidate, Reusable: true,
			Provenance: &common.AssetProvenance{RunID: rc.run.ID, TicketRef: rc.run.TicketRef, StepsRev: rc.stepsRev, ACIDs: f.acIDs},
		}
		if _, err := lib.Register(ctx, asset); err != nil {
			warnings = append(warnings, fmt.Sprintf("asset %s not registered: %v", f.path, err))
			continue
		}
		if err := s.deps.Store.LinkACs(ctx, rc.run.ProjectID, ACLink{Path: f.path, TicketRef: rc.run.TicketRef, ACIDs: f.acIDs}); err != nil {
			warnings = append(warnings, err.Error())
		}
	}
	return warnings
}

type registerContext struct {
	run      common.Run
	files    []authored
	stepsRev int
	library  ports.Library
	source   AssetSource
}
