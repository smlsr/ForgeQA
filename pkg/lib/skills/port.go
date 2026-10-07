package skills

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Port adapts a Registry and a Runtime to ports.Skills.
type Port struct {
	Registry *Registry
	Runtime  *Runtime
}

var _ ports.Skills = (*Port)(nil)

// NewPort returns the ports.Skills implementation over reg and rt.
func NewPort(reg *Registry, rt *Runtime) *Port { return &Port{Registry: reg, Runtime: rt} }

// ForProject implements ports.Skills.
func (p *Port) ForProject(ctx context.Context, projectID string) ([]common.SkillManifest, error) {
	return p.Registry.ForProject(ctx, projectID)
}

// Enabled implements ports.Skills.
func (p *Port) Enabled(ctx context.Context, projectID, key string) (bool, error) {
	return p.Registry.Enabled(ctx, projectID, key)
}

// Author implements ports.Skills. It renders the skill's templates for the
// case in the skill's first language that has output paths and returns the
// work order: the files to read, the paths to write and the done criteria.
func (p *Port) Author(ctx context.Context, skill common.SkillManifest, c common.TestCase) (common.TestAuthoringTicket, error) {
	lang := ""
	for _, l := range skill.Languages {
		if len(skill.OutputPaths[l]) > 0 {
			lang = l
			break
		}
	}
	mat, err := p.Runtime.Author(ctx, skill, c, lang)
	if err != nil {
		return common.TestAuthoringTicket{}, err
	}
	scope := ScopeFrom(ctx)
	inputs := []string{FileSkillMD}
	for _, t := range mat.TemplatesRendered {
		inputs = append(inputs, t.Name)
	}
	for _, e := range mat.Examples {
		inputs = append(inputs, e.Name)
	}
	return common.TestAuthoringTicket{
		RunID: scope.RunID, TicketRef: scope.TicketRef,
		Inputs:    inputs,
		Outputs:   mat.OutputPaths,
		ACs:       []string{fmt.Sprintf("case %s has a test in %s", c.ID, strings.Join(mat.OutputPaths, ", ")), "integrity passes", "suite is green"},
		Tests:     []string{c.ID},
		SkillKeys: []string{skill.Key},
	}, nil
}

// Execute implements ports.Skills.
func (p *Port) Execute(ctx context.Context, session ports.Session, skill common.SkillManifest, params map[string]string) (common.SuiteResult, error) {
	return p.Runtime.Execute(ctx, session, skill, params)
}

// SelfTest implements ports.Skills.
func (p *Port) SelfTest(ctx context.Context, skill common.SkillManifest) (common.SuiteResult, error) {
	return p.Runtime.SelfTest(ctx, skill)
}
