package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Skills serves a manifest map and scripted suite results.
type Skills struct {
	base
	manifests map[string]map[string]common.SkillManifest
	results   map[string]common.SuiteResult
}

var _ ports.Skills = (*Skills)(nil)

// NewSkills returns a catalog with no manifests.
func NewSkills() *Skills {
	return &Skills{manifests: map[string]map[string]common.SkillManifest{}, results: map[string]common.SuiteResult{}}
}

// Enable pins manifest for projectID.
func (f *Skills) Enable(projectID string, m common.SkillManifest) *Skills {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.manifests[projectID] == nil {
		f.manifests[projectID] = map[string]common.SkillManifest{}
	}
	f.manifests[projectID][m.Key] = m
	return f
}

// OnExecute scripts the suite result Execute and SelfTest return for a skill key.
func (f *Skills) OnExecute(skillKey string, r common.SuiteResult) *Skills {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.SkillKey = skillKey
	f.results[skillKey] = r
	return f
}

// ForProject implements ports.Skills.
func (f *Skills) ForProject(_ context.Context, projectID string) ([]common.SkillManifest, error) {
	unlock, err := f.begin("ForProject", projectID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	out := make([]common.SkillManifest, 0, len(f.manifests[projectID]))
	for _, m := range f.manifests[projectID] {
		out = append(out, m)
	}
	sortManifests(out)
	return out, nil
}

func sortManifests(ms []common.SkillManifest) {
	for i := 1; i < len(ms); i++ {
		for j := i; j > 0 && ms[j].Key < ms[j-1].Key; j-- {
			ms[j], ms[j-1] = ms[j-1], ms[j]
		}
	}
}

// Enabled implements ports.Skills.
func (f *Skills) Enabled(_ context.Context, projectID, key string) (bool, error) {
	unlock, err := f.begin("Enabled", projectID, key)
	if err != nil {
		return false, err
	}
	defer unlock()
	_, ok := f.manifests[projectID][key]
	return ok, nil
}

// Author implements ports.Skills.
func (f *Skills) Author(_ context.Context, skill common.SkillManifest, c common.TestCase) (common.TestAuthoringTicket, error) {
	unlock, err := f.begin("Author", skill.Key, c.ID)
	if err != nil {
		return common.TestAuthoringTicket{}, err
	}
	defer unlock()
	return common.TestAuthoringTicket{
		ID:        f.id(),
		Inputs:    append([]string(nil), c.Steps...),
		Outputs:   append([]string(nil), c.Expected...),
		ACs:       append([]string(nil), c.ACIDs...),
		Tests:     []string{c.ID},
		SkillKeys: []string{skill.Key},
	}, nil
}

func (f *Skills) result(skill common.SkillManifest) common.SuiteResult {
	if r, ok := f.results[skill.Key]; ok {
		return r
	}
	return common.SuiteResult{SkillKey: skill.Key, Status: common.TestStatusPass}
}

// Execute implements ports.Skills.
func (f *Skills) Execute(_ context.Context, session ports.Session, skill common.SkillManifest, params map[string]string) (common.SuiteResult, error) {
	unlock, err := f.begin("Execute", skill.Key)
	if err != nil {
		return common.SuiteResult{}, err
	}
	defer unlock()
	if session == nil {
		return common.SuiteResult{}, fmt.Errorf("%w: Execute needs a session", ports.ErrInvalid)
	}
	return f.result(skill), nil
}

// SelfTest implements ports.Skills.
func (f *Skills) SelfTest(_ context.Context, skill common.SkillManifest) (common.SuiteResult, error) {
	unlock, err := f.begin("SelfTest", skill.Key)
	if err != nil {
		return common.SuiteResult{}, err
	}
	defer unlock()
	return f.result(skill), nil
}
