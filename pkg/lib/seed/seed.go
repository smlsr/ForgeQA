package seed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// LogicalModels are the eight logical model names every platform route covers (db/migrations/004_full_pipeline.sql).
var LogicalModels = []string{
	"qa-planner", "qa-judge", "qa-author", "qa-analyst",
	"qa-voice-writer", "qa-researcher", "qa-explorer", "qa-embed",
}

// ProviderMock is the provider of every seeded platform route.
const ProviderMock = "mock"

// Options tunes Run.
type Options struct {
	// Minimal seeds the first tenant, its first project and the tenant admins only.
	Minimal bool
	// FixturesDir is fixtures/data; empty searches for it (see FindFixturesDir).
	FixturesDir string
	// BasePack overrides the skills every project gets; empty means DefaultBasePack.
	BasePack []string
}

// Tables are the tables Run writes, in dependency order.
var Tables = []string{
	"qa_tenants", "qa_projects", "qa_project_members", "qa_model_routes", "qa_project_skills",
	"qa_environments", "qa_test_assets", "qa_runs", "qa_stage_results", "qa_run_cases", "qa_verdicts",
}

// Report is the number of rows Run wrote per table, by upsert (inserted or updated).
type Report map[string]int

var seededAt = time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)

// Run upserts the development data in one transaction.
func Run(ctx context.Context, g *gorm.DB, opts Options) (Report, error) {
	dir, err := FindFixturesDir(opts.FixturesDir)
	if err != nil {
		return nil, err
	}
	fx, err := loadFixtures(dir)
	if err != nil {
		return nil, err
	}
	pack := opts.BasePack
	if len(pack) == 0 {
		pack = DefaultBasePack
	}
	rep := Report{}
	err = g.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		s := &seeder{tx: tx, rep: rep, fx: fx, pack: pack}
		return s.run(opts.Minimal)
	})
	if err != nil {
		return nil, err
	}
	return rep, nil
}

// RowCounts returns the row count of every table Run writes.
func RowCounts(ctx context.Context, g *gorm.DB) (map[string]int64, error) {
	out := make(map[string]int64, len(Tables))
	for _, t := range Tables {
		var n int64
		if err := g.WithContext(ctx).Table(t).Count(&n).Error; err != nil {
			return nil, fmt.Errorf("seed: count %s: %w", t, err)
		}
		out[t] = n
	}
	return out, nil
}

type seeder struct {
	tx   *gorm.DB
	rep  Report
	fx   fixtures
	pack []string
}

func (s *seeder) put(table string, rows any, n int) error {
	if n == 0 {
		return nil
	}
	if err := s.tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(rows).Error; err != nil {
		return fmt.Errorf("seed: %s: %w", table, err)
	}
	s.rep[table] += n
	return nil
}

func (s *seeder) run(minimal bool) error {
	tenants, projects := s.selectTenantsAndProjects(minimal)
	if err := s.seedMasters(tenants, projects); err != nil {
		return err
	}
	if err := s.seedMembers(projects, minimal); err != nil {
		return err
	}
	if minimal {
		return nil
	}
	for _, step := range []func(projects []string) error{
		s.seedRoutes, s.seedSkills, s.seedEnvironments, s.seedAsset, s.seedRuns,
	} {
		if err := step(projects); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) selectTenantsAndProjects(minimal bool) (tenants map[string]bool, projects []string) {
	tenants = map[string]bool{}
	for i, t := range s.fx.seed.Tenants {
		if minimal && i > 0 {
			break
		}
		tenants[t.ID] = true
	}
	for _, p := range s.fx.seed.Projects {
		if !tenants[p.TenantID] {
			continue
		}
		if minimal && len(projects) > 0 {
			break
		}
		projects = append(projects, p.ID)
	}
	return tenants, projects
}

func (s *seeder) seedMasters(tenants map[string]bool, projects []string) error {
	var ts []models.Tenant
	for _, t := range s.fx.seed.Tenants {
		if tenants[t.ID] {
			ts = append(ts, models.Tenant{ID: t.ID, Name: t.Name})
		}
	}
	if err := s.put("qa_tenants", &ts, len(ts)); err != nil {
		return err
	}
	var ps []models.Project
	for _, p := range s.fx.seed.Projects {
		if slices.Contains(projects, p.ID) {
			ps = append(ps, models.Project{ID: p.ID, TenantID: p.TenantID, Key: p.Key, Name: p.Name, Archived: p.Archived})
		}
	}
	return s.put("qa_projects", &ps, len(ps))
}

// seedMembers adds one member per fixture token and project. A token with no project ids (a tenant admin) is a member of every seeded project of its tenant. Expired tokens get no row.
func (s *seeder) seedMembers(projects []string, adminsOnly bool) error {
	tenantOf := map[string]string{}
	for _, p := range s.fx.seed.Projects {
		tenantOf[p.ID] = p.TenantID
	}
	seen := map[string]bool{}
	var rows []models.ProjectMember
	for _, tok := range s.fx.tokens.Tokens {
		if tok.Expired || len(tok.Roles) == 0 || (adminsOnly && tok.Roles[0] != string(common.RoleTenantAdmin)) {
			continue
		}
		targets := tok.ProjectIDs
		if len(targets) == 0 {
			for _, p := range projects {
				if tenantOf[p] == tok.TenantID {
					targets = append(targets, p)
				}
			}
		}
		for _, p := range targets {
			id := "pm-" + p + "-" + tok.Subject
			if !slices.Contains(projects, p) || seen[id] {
				continue
			}
			seen[id] = true
			rows = append(rows, models.ProjectMember{ID: id, ProjectID: p, Subject: tok.Subject, Role: tok.Roles[0]})
		}
	}
	return s.put("qa_project_members", &rows, len(rows))
}

func (s *seeder) seedRoutes([]string) error {
	rows := make([]models.ModelRoute, 0, len(LogicalModels))
	zero := int64(0)
	for _, l := range LogicalModels {
		rows = append(rows, models.ModelRoute{
			ID: "mr-" + l, Logical: l, Provider: ProviderMock, Model: "mock-" + l,
			PriceInMicrosPer1k: &zero, PriceOutMicrosPer1k: &zero,
		})
	}
	return s.put("qa_model_routes", &rows, len(rows))
}

func (s *seeder) seedSkills(projects []string) error {
	var rows []models.ProjectSkill
	for _, p := range projects {
		for _, k := range s.pack {
			rows = append(rows, models.ProjectSkill{ID: "ps-" + p + "-" + k, ProjectID: p, SkillKey: k, Version: "1.0.0", Enabled: true, Origin: "bundled"})
		}
	}
	return s.put("qa_project_skills", &rows, len(rows))
}

func (s *seeder) seedEnvironments(projects []string) error {
	caps, _ := json.Marshal([]string{"docker", "redis", "db", "browser"})
	base, health, seedCmd := "http://localhost:8085", "http://localhost:8085/healthz", "make seed"
	var rows []models.Environment
	for _, p := range projects {
		rows = append(rows, models.Environment{
			ID: "env-" + p + "-local-compose", ProjectID: p, Name: "local-compose", BaseURL: &base,
			Capabilities: caps, Healthcheck: &health, SeedCommand: &seedCmd,
		})
	}
	return s.put("qa_environments", &rows, len(rows))
}

const (
	assetProject = "p-hos"
	assetID      = "ta-p-hos-gotest-unit-1"
	assetPath    = "fixtures/qa/go-service/service_test.go"
	assetName    = "TestService_AC1_OrderIsStored"
)

func (s *seeder) seedAsset(projects []string) error {
	if !slices.Contains(projects, assetProject) {
		return nil
	}
	sum := sha256.Sum256([]byte(assetPath + "#" + assetName))
	rows := []models.TestAsset{{
		ID: assetID, ProjectID: assetProject, SkillKey: "gotest-unit", Path: assetPath, Name: assetName,
		Fingerprint: hex.EncodeToString(sum[:]), Origin: "authored", Reusable: true, Approval: "approved",
	}}
	return s.put("qa_test_assets", &rows, 1)
}

func (s *seeder) seedRuns(projects []string) error {
	for _, r := range s.fx.runs {
		if !slices.Contains(projects, r.ProjectID) {
			continue
		}
		if err := s.seedRun(r); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) seedRun(r runFile) error {
	mode := r.Mode
	if mode == "" {
		mode = "fresh"
	}
	ended := seededAt.Add(10 * time.Minute)
	run := []models.Run{{
		ID: r.ID, ProjectID: r.ProjectID, TicketRef: r.TicketRef, Pass: r.Pass, Mode: mode, Status: r.Status,
		Trigger: "manual", StartedAt: seededAt, EndedAt: &ended, Caller: "cli", Ref: datatypes.JSON(`{}`),
	}}
	if err := s.put("qa_runs", &run, 1); err != nil {
		return err
	}
	verdict := map[string]any{"runId": r.ID, "projectId": r.ProjectID, "ticketRef": r.TicketRef, "pass": r.Pass, "overall": r.Overall}
	outputs := []struct {
		stage string
		out   map[string]any
	}{
		{"S00", map[string]any{"runId": r.ID, "ticketRef": r.TicketRef, "source": "api", "pass": r.Pass, "mode": mode}},
		{"S01", map[string]any{"passed": true, "score": 1}},
		{"S02", map[string]any{"passed": true, "mean": 4.2}},
		{"S10", verdict},
	}
	stages := make([]models.StageResult, 0, len(outputs))
	for i, o := range outputs {
		raw, err := json.Marshal(o.out)
		if err != nil {
			return err
		}
		start := seededAt.Add(time.Duration(i) * time.Minute)
		end := start.Add(time.Minute)
		stages = append(stages, models.StageResult{ID: "sr-" + r.ID + "-" + o.stage, RunID: r.ID, Stage: o.stage, Status: "pass", Output: raw, StartedAt: start, EndedAt: &end})
	}
	if err := s.put("qa_stage_results", &stages, len(stages)); err != nil {
		return err
	}
	var cases []models.RunCase
	for _, c := range r.Cases {
		c := c
		rc := models.RunCase{ID: "rc-" + r.ID + "-" + c.ACID, RunID: r.ID, ACID: c.ACID, SkillKey: &c.SkillKey, Status: &c.Status}
		if r.ProjectID == assetProject && c.ACID == "AC-1" && c.SkillKey == "gotest-unit" {
			id := assetID
			rc.AssetID = &id
		}
		cases = append(cases, rc)
	}
	if err := s.put("qa_run_cases", &cases, len(cases)); err != nil {
		return err
	}
	raw, err := json.Marshal(verdict)
	if err != nil {
		return err
	}
	v := []models.Verdict{{ID: "vd-" + r.ID, RunID: r.ID, Overall: r.Overall, Payload: raw}}
	return s.put("qa_verdicts", &v, 1)
}
