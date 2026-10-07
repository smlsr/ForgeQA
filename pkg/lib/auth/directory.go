package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// ProjectInfo is what Project needs to know about a project.
type ProjectInfo struct {
	// ID is the project id.
	ID string
	// TenantID is the tenant that owns the project.
	TenantID string
	// SubtenantID is the sub-tenant of the project, or "" for the whole tenant.
	SubtenantID string
}

// Directory answers the two questions Project asks about a project. It is the
// seam between the middleware and the database.
type Directory interface {
	// LookupProject returns the project with that id in any tenant, and false
	// when none exists. The middleware, not the directory, compares tenants.
	LookupProject(ctx context.Context, projectID string) (ProjectInfo, bool, error)
	// IsMember reports whether claims.Subject has a row in qa_project_members
	// for the project.
	IsMember(ctx context.Context, claims common.Claims, projectID string) (bool, error)
}

// MemoryDirectory is a Directory over fixed data, for local runs without a
// database and for tests.
type MemoryDirectory struct {
	mu       sync.RWMutex
	projects map[string]ProjectInfo
	members  map[string]map[string]bool
}

// NewMemoryDirectory returns a directory holding projects.
func NewMemoryDirectory(projects ...ProjectInfo) *MemoryDirectory {
	d := &MemoryDirectory{projects: map[string]ProjectInfo{}, members: map[string]map[string]bool{}}
	for _, p := range projects {
		d.projects[p.ID] = p
	}
	return d
}

// NewMemoryDirectoryFromSeed reads the projects of a seed-projects.json file
// ({"projects":[{"id","tenantId",...}]}).
func NewMemoryDirectoryFromSeed(path string) (*MemoryDirectory, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("auth: seed projects: %w", err)
	}
	var seed struct {
		Projects []struct {
			ID       string `json:"id"`
			TenantID string `json:"tenantId"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(raw, &seed); err != nil {
		return nil, fmt.Errorf("auth: seed projects %s: %w", path, err)
	}
	d := NewMemoryDirectory()
	for _, p := range seed.Projects {
		d.projects[p.ID] = ProjectInfo{ID: p.ID, TenantID: p.TenantID}
	}
	return d, nil
}

// AddMember records that subject is a member of projectID.
func (d *MemoryDirectory) AddMember(projectID, subject string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.members[projectID] == nil {
		d.members[projectID] = map[string]bool{}
	}
	d.members[projectID][subject] = true
}

// LookupProject implements Directory.
func (d *MemoryDirectory) LookupProject(_ context.Context, projectID string) (ProjectInfo, bool, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	p, ok := d.projects[projectID]
	return p, ok, nil
}

// IsMember implements Directory.
func (d *MemoryDirectory) IsMember(_ context.Context, claims common.Claims, projectID string) (bool, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.members[projectID][claims.Subject], nil
}

// DBDirectory is the Directory over qa_projects and qa_project_members.
type DBDirectory struct {
	db *db.DB
}

// NewDBDirectory returns a Directory that reads through d.
func NewDBDirectory(d *db.DB) *DBDirectory { return &DBDirectory{db: d} }

// LookupProject reads the project row with db.WithSystem, which finds the
// project in any tenant by id and then runs under that tenant's policies.
func (d *DBDirectory) LookupProject(ctx context.Context, projectID string) (ProjectInfo, bool, error) {
	var info ProjectInfo
	err := d.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var p models.Project
		if err := tx.Where("id = ?", projectID).Take(&p).Error; err != nil {
			return err
		}
		info = ProjectInfo{ID: p.ID, TenantID: p.TenantID}
		if p.SubtenantID != nil {
			info.SubtenantID = *p.SubtenantID
		}
		return nil
	})
	switch {
	case errors.Is(err, db.ErrProjectNotFound):
		return ProjectInfo{}, false, nil
	case err != nil:
		return ProjectInfo{}, false, fmt.Errorf("auth: look up project: %w", err)
	}
	return info, true, nil
}

// IsMember reads qa_project_members under the caller's tenant.
func (d *DBDirectory) IsMember(ctx context.Context, claims common.Claims, projectID string) (bool, error) {
	var n int64
	err := d.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return tx.Model(&models.ProjectMember{}).
			Where("project_id = ? AND subject = ?", projectID, claims.Subject).Count(&n).Error
	})
	if err != nil {
		return false, fmt.Errorf("auth: look up membership: %w", err)
	}
	return n > 0, nil
}
