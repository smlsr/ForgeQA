package s06plan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Saved is the plan of a run as the stage keeps it between the run that
// generated it and the run that resumes after the approval.
type Saved struct {
	Output        Output `json:"output"`
	CostUsdMicros int64  `json:"costUsdMicros,omitempty"`
	// ApprovalID names the plan approval once it was requested.
	ApprovalID string `json:"approvalId,omitempty"`
	// Mode is the run mode the plan was generated in.
	Mode common.RunMode `json:"mode,omitempty"`
	// Done is true once the bundle file, the case rows and the tracker writes were made.
	Done bool `json:"done,omitempty"`
}

// PlanStore keeps the generated plan of a run. The runner stores no output for
// a parked stage, so without it a resumed run would plan again.
type PlanStore interface {
	// Load returns the saved plan, or nil when the run has none.
	Load(ctx context.Context, projectID, runID string) (*Saved, error)
	// Save replaces the saved plan of the run.
	Save(ctx context.Context, projectID, runID string, s Saved) error
}

// CaseStore writes the plan to qa_run_cases.
type CaseStore interface {
	// SaveCases records the skill and decision of every criterion's cases. It
	// is idempotent: a second call with the same rows changes nothing.
	SaveCases(ctx context.Context, projectID, runID string, rows []CaseRow) error
}

// MemStore is an in-memory PlanStore and CaseStore for tests.
type MemStore struct {
	mu    sync.Mutex
	plans map[string]Saved
	cases map[string][]CaseRow
	saves int
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{plans: map[string]Saved{}, cases: map[string][]CaseRow{}}
}

// Load implements PlanStore.
func (m *MemStore) Load(_ context.Context, _, runID string) (*Saved, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.plans[runID]
	if !ok {
		return nil, nil
	}
	return &s, nil
}

// Save implements PlanStore.
func (m *MemStore) Save(_ context.Context, _, runID string, s Saved) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.plans[runID] = s
	m.saves++
	return nil
}

// SaveCases implements CaseStore.
func (m *MemStore) SaveCases(_ context.Context, _, runID string, rows []CaseRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cases[runID] = append([]CaseRow(nil), rows...)
	return nil
}

// Cases returns the rows saved for a run.
func (m *MemStore) Cases(runID string) []CaseRow {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]CaseRow(nil), m.cases[runID]...)
}

// Plan returns the saved plan of a run.
func (m *MemStore) Plan(runID string) (Saved, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.plans[runID]
	return s, ok
}

// ObjectPlanStore is a PlanStore over the object store.
type ObjectPlanStore struct{ Objects ports.ObjectStore }

func planKey(projectID, runID string) string {
	return "qa/" + projectID + "/" + runID + "/s06-plan.json"
}

// Load implements PlanStore.
func (s ObjectPlanStore) Load(ctx context.Context, projectID, runID string) (*Saved, error) {
	r, _, err := s.Objects.Get(ctx, planKey(projectID, runID))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("s06plan: load saved plan of run %s: %w", runID, err)
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("s06plan: read saved plan of run %s: %w", runID, err)
	}
	var out Saved
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("s06plan: decode saved plan of run %s: %w", runID, err)
	}
	return &out, nil
}

// Save implements PlanStore.
func (s ObjectPlanStore) Save(ctx context.Context, projectID, runID string, v Saved) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("s06plan: marshal saved plan of run %s: %w", runID, err)
	}
	if _, err := s.Objects.Put(ctx, planKey(projectID, runID), bytes.NewReader(raw), int64(len(raw)), "application/json"); err != nil {
		return fmt.Errorf("s06plan: save plan of run %s: %w", runID, err)
	}
	return nil
}

// GormCaseStore is the CaseStore over qa_run_cases. Every call runs inside
// db.WithSystem for the project, so row level security scopes it to the tenant.
type GormCaseStore struct{ db *db.DB }

// NewGormCaseStore returns a CaseStore over d.
func NewGormCaseStore(d *db.DB) *GormCaseStore { return &GormCaseStore{db: d} }

type caseKey struct{ ac, skill string }

// SaveCases implements CaseStore. qa_run_cases has one row per criterion and
// skill: the row S05 left without a skill takes the first skill of its
// criterion, other skills get their own row, and rows of an earlier plan that
// no longer apply and have no result yet are removed.
func (s *GormCaseStore) SaveCases(ctx context.Context, projectID, runID string, rows []CaseRow) error {
	want := map[caseKey]CaseRow{}
	for _, r := range rows {
		k := caseKey{r.ACID, r.SkillKey}
		if _, ok := want[k]; !ok {
			want[k] = r
		}
	}
	keys := make([]caseKey, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].ac != keys[j].ac {
			return keys[i].ac < keys[j].ac
		}
		return keys[i].skill < keys[j].skill
	})

	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var owned int64
		if err := tx.Model(&models.Run{}).Where("project_id = ? AND id = ?", projectID, runID).Count(&owned).Error; err != nil {
			return err
		}
		if owned == 0 {
			return fmt.Errorf("%w: run %s", ports.ErrNotFound, runID)
		}
		var existing []models.RunCase
		if err := tx.Where("run_id = ?", runID).Find(&existing).Error; err != nil {
			return err
		}
		byKey := map[caseKey]*models.RunCase{}
		bare := map[string]*models.RunCase{}
		for i := range existing {
			e := &existing[i]
			skill := ""
			if e.SkillKey != nil {
				skill = *e.SkillKey
			}
			byKey[caseKey{e.ACID, skill}] = e
			if skill == "" {
				bare[e.ACID] = e
			}
		}
		kept := map[string]bool{}
		planned := map[string]bool{}
		for _, k := range keys {
			planned[k.ac] = true
			row := byKey[k]
			if row == nil && k.skill != "" {
				if row = bare[k.ac]; row != nil {
					delete(bare, k.ac)
				}
			}
			create := row == nil
			if create {
				row = &models.RunCase{ID: ids.New(), RunID: runID, ACID: k.ac}
			}
			fill(row, want[k])
			save := tx.Save
			if create {
				save = tx.Create
			}
			if err := save(row).Error; err != nil {
				return err
			}
			kept[row.ID] = true
		}
		for _, e := range existing {
			if planned[e.ACID] && !kept[e.ID] && e.Status == nil {
				if err := tx.Delete(&models.RunCase{}, "id = ?", e.ID).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("s06plan: save cases of run %s: %w", runID, err)
	}
	return nil
}

func fill(row *models.RunCase, r CaseRow) {
	row.SkillKey, row.AssetID, row.Decision = nil, nil, nil
	if r.SkillKey != "" {
		v := r.SkillKey
		row.SkillKey = &v
	}
	if r.AssetID != "" {
		v := r.AssetID
		row.AssetID = &v
	}
	if r.Decision != "" {
		v := string(r.Decision)
		row.Decision = &v
	}
}

var (
	_ PlanStore = (*MemStore)(nil)
	_ CaseStore = (*MemStore)(nil)
	_ PlanStore = ObjectPlanStore{}
	_ CaseStore = (*GormCaseStore)(nil)
)
