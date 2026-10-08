package s09execute

import (
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// group is one cell of the execution matrix: the cases of one skill in one environment.
type group struct {
	skillKey string
	envName  string
	skill    common.SkillManifest
	env      common.Environment
	envFound bool
	cases    []common.TestCase

	// A group with a verdict decided while the matrix is built never starts a sandbox.
	status common.TestStatus
	reason string
	hint   string
}

func (g *group) decided() bool { return g.status != "" }

func (g *group) caseIDs() []string {
	ids := make([]string, 0, len(g.cases))
	for _, c := range g.cases {
		ids = append(ids, c.ID)
	}
	return ids
}

// matrix is the ordered list of groups and the risks found while building it.
type matrix struct {
	groups []*group
	risks  []Risk
}

// buildMatrix groups cases by skill and environment, in the order they first
// appear. A case that no runner executes (no skill, or the manual skill) is
// left to the manual queue. A group that must not run is decided here: an
// unknown skill or environment, a missing capability, and a load test against
// an environment that does not allow load.
func buildMatrix(cases []common.TestCase, catalog map[string]common.SkillManifest, envs []common.Environment, planEnvs []string) matrix {
	var m matrix
	index := map[string]*group{}
	for _, c := range cases {
		if c.SkillKey == "" || c.SkillKey == "manual" || c.Kind == common.TestKindManual {
			continue
		}
		envName := c.Environment
		if envName == "" && len(planEnvs) > 0 {
			envName = planEnvs[0]
		}
		if envName == "" && len(envs) > 0 {
			envName = envs[0].Name
		}
		k := c.SkillKey + "\x00" + envName
		g, ok := index[k]
		if !ok {
			g = &group{skillKey: c.SkillKey, envName: envName}
			index[k] = g
			m.groups = append(m.groups, g)
		}
		g.cases = append(g.cases, c)
	}
	for _, g := range m.groups {
		decide(g, catalog, envs, &m)
	}
	return m
}

func decide(g *group, catalog map[string]common.SkillManifest, envs []common.Environment, m *matrix) {
	sk, ok := catalog[g.skillKey]
	if !ok {
		g.status, g.reason = common.TestStatusError, ReasonSkillNotFound
		return
	}
	g.skill = sk
	if i := slices.IndexFunc(envs, func(e common.Environment) bool { return e.Name == g.envName }); i >= 0 {
		g.env, g.envFound = envs[i], true
	}
	if isLoad(sk) && !(g.envFound && g.env.AllowLoad) {
		g.status, g.reason = common.TestStatusSkipped, ReasonLoadNotAllowed
		for _, c := range g.cases {
			for _, ac := range c.ACIDs {
				m.risks = append(m.risks, Risk{
					ACID: ac, CaseID: c.ID, SkillKey: g.skillKey, Reason: ReasonLoadNotAllowed,
					Note: fmt.Sprintf("RISK: %s is a load case (%s) and environment %q does not allow load, so %s is not proven by it",
						c.ID, g.skillKey, g.envName, ac),
				})
			}
		}
		return
	}
	if g.envName != "" && !g.envFound {
		g.status, g.reason, g.hint = common.TestStatusError, ReasonEnvironmentUnknown, HintEnvironment
		return
	}
	var missing []string
	for _, need := range sk.Requires.Env {
		if !slices.Contains(g.env.Capabilities, need) {
			missing = append(missing, need)
		}
	}
	if len(missing) > 0 {
		g.status, g.hint = common.TestStatusError, HintEnvironment
		g.reason = ReasonCapabilityMissing + ": " + strings.Join(missing, ",")
	}
}

// isLoad reports whether a skill generates load: it proves performance or runs k6.
func isLoad(s common.SkillManifest) bool {
	return s.Execution.Runner == common.RunnerK6 || slices.Contains(s.Proves, common.TestKindPerf)
}
