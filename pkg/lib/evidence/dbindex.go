package evidence

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ClaimsFunc reads the verified claims of the caller from ctx, as auth.ClaimsFrom does.
type ClaimsFunc func(ctx context.Context) (common.Claims, bool)

// DBIndex is the Postgres Index over qa_artifacts. A call with claims on ctx
// runs in db.WithTenant; a call without (worker and poller code) runs in
// db.WithSystem for the project it names. Row level security scopes both.
type DBIndex struct {
	db     *db.DB
	claims ClaimsFunc
}

var _ Index = (*DBIndex)(nil)

// NewDBIndex returns an Index over d. claims may be nil for a process without
// callers, such as the worker.
func NewDBIndex(d *db.DB, claims ClaimsFunc) *DBIndex { return &DBIndex{db: d, claims: claims} }

func (x *DBIndex) scoped(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	if x.claims != nil {
		if c, ok := x.claims(ctx); ok && c.TenantID != "" {
			return x.db.WithTenant(ctx, c, fn)
		}
	}
	if projectID == "" {
		return errors.New("evidence: no claims on the context and no project to scope the query")
	}
	return x.db.WithSystem(ctx, projectID, fn)
}

type artifactRow struct {
	ID        string    `gorm:"column:id"`
	RunID     string    `gorm:"column:run_id"`
	ProjectID string    `gorm:"column:project_id"`
	Kind      string    `gorm:"column:kind"`
	ObjectKey string    `gorm:"column:object_key"`
	SHA256    *string   `gorm:"column:sha256"`
	Bytes     *int64    `gorm:"column:bytes"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (r artifactRow) artifact() Artifact {
	a := Artifact{ID: r.ID, RunID: r.RunID, ProjectID: r.ProjectID, Kind: r.Kind, Key: r.ObjectKey, CreatedAt: r.CreatedAt}
	if r.SHA256 != nil {
		a.SHA256 = *r.SHA256
	}
	if r.Bytes != nil {
		a.Bytes = *r.Bytes
	}
	return a
}

const artifactSelect = `SELECT a.id, a.run_id, r.project_id, a.kind, a.object_key, a.sha256, a.bytes, a.created_at
FROM qa_artifacts a JOIN qa_runs r ON r.id = a.run_id`

func artifacts(rows []artifactRow) []Artifact {
	out := make([]Artifact, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.artifact())
	}
	return out
}

// Tenant implements Index.
func (x *DBIndex) Tenant(ctx context.Context, projectID string) (string, error) {
	var tenants []string
	err := x.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Raw("SELECT tenant_id FROM qa_projects WHERE id = ?", projectID).Scan(&tenants).Error
	})
	if err != nil {
		return "", err
	}
	if len(tenants) == 0 {
		return "", fmt.Errorf("%w: project %s", ports.ErrNotFound, projectID)
	}
	return tenants[0], nil
}

// Insert implements Index. The unique index on (run_id, object_key) makes a
// second Save of the same name an update of the first row.
func (x *DBIndex) Insert(ctx context.Context, a Artifact) (Artifact, error) {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	var rows []artifactRow
	err := x.scoped(ctx, a.ProjectID, func(tx *gorm.DB) error {
		return tx.Raw(`INSERT INTO qa_artifacts (id, run_id, kind, object_key, sha256, bytes, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (run_id, object_key) DO UPDATE SET kind = EXCLUDED.kind, sha256 = EXCLUDED.sha256, bytes = EXCLUDED.bytes
RETURNING id, run_id, kind, object_key, sha256, bytes, created_at`,
			a.ID, a.RunID, a.Kind, a.Key, a.SHA256, a.Bytes, a.CreatedAt).Scan(&rows).Error
	})
	if err != nil {
		return Artifact{}, err
	}
	if len(rows) == 0 {
		return Artifact{}, fmt.Errorf("evidence: insert of %s returned no row", a.Key)
	}
	out := rows[0].artifact()
	out.ProjectID = a.ProjectID
	return out, nil
}

// Get implements Index.
func (x *DBIndex) Get(ctx context.Context, id string) (Artifact, error) {
	var rows []artifactRow
	err := x.scoped(ctx, "", func(tx *gorm.DB) error {
		return tx.Raw(artifactSelect+" WHERE a.id = ?", id).Scan(&rows).Error
	})
	if err != nil {
		return Artifact{}, err
	}
	if len(rows) == 0 {
		return Artifact{}, fmt.Errorf("%w: artifact %s", ports.ErrNotFound, id)
	}
	return rows[0].artifact(), nil
}

// RunProject implements Index.
func (x *DBIndex) RunProject(ctx context.Context, runID string) (string, error) {
	var projects []string
	err := x.scoped(ctx, "", func(tx *gorm.DB) error {
		return tx.Raw("SELECT project_id FROM qa_runs WHERE id = ?", runID).Scan(&projects).Error
	})
	if err != nil {
		return "", err
	}
	if len(projects) == 0 {
		return "", fmt.Errorf("%w: run %s", ports.ErrNotFound, runID)
	}
	return projects[0], nil
}

// ByRun implements Index.
func (x *DBIndex) ByRun(ctx context.Context, runID, kind string) ([]Artifact, error) {
	var rows []artifactRow
	err := x.scoped(ctx, "", func(tx *gorm.DB) error {
		return tx.Raw(artifactSelect+" WHERE a.run_id = ? AND (? = '' OR a.kind = ?) ORDER BY a.id", runID, kind, kind).Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	return artifacts(rows), nil
}

// Expired implements Index.
func (x *DBIndex) Expired(ctx context.Context, projectID string, before time.Time, afterID string, limit int) ([]Artifact, error) {
	var rows []artifactRow
	err := x.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Raw(artifactSelect+` WHERE r.project_id = ? AND a.created_at < ? AND a.id > ?
AND NOT EXISTS (SELECT 1 FROM qa_test_assets t
  WHERE t.object_key = a.object_key AND t.approval = 'approved' AND NOT t.retired)
AND NOT EXISTS (SELECT 1 FROM qa_manual_evidence e
  JOIN qa_manual_reviews mr ON mr.id = e.review_id
  JOIN qa_manual_queue q ON q.id = mr.queue_id
  WHERE e.object_key = a.object_key AND q.state = 'accepted')
ORDER BY a.id LIMIT ?`, projectID, before, afterID, limit).Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	return artifacts(rows), nil
}

// ProjectTTLDays implements Index: qa_projects.settings -> evidence.ttlDays.
func (x *DBIndex) ProjectTTLDays(ctx context.Context, projectID string) (int, bool, error) {
	var raw []struct {
		TTL *string `gorm:"column:ttl"`
	}
	err := x.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Raw("SELECT settings #>> '{evidence,ttlDays}' AS ttl FROM qa_projects WHERE id = ?", projectID).Scan(&raw).Error
	})
	if err != nil || len(raw) == 0 || raw[0].TTL == nil {
		return 0, false, err
	}
	days, convErr := strconv.Atoi(*raw[0].TTL)
	if convErr != nil || days < 1 {
		return 0, false, nil
	}
	return days, true, nil
}

// Delete implements Index.
func (x *DBIndex) Delete(ctx context.Context, a Artifact) error {
	return x.scoped(ctx, a.ProjectID, func(tx *gorm.DB) error {
		return tx.Exec("DELETE FROM qa_artifacts WHERE id = ?", a.ID).Error
	})
}
