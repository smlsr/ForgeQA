package projects

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
)

// Store is the persistence of the service. Do runs fn in one transaction scoped
// to the tenant of claims, so everything fn writes commits together or not at
// all and nothing outside the tenant is visible.
type Store interface {
	// Do runs fn in a transaction under claims' tenant. fn's error rolls back.
	Do(ctx context.Context, claims common.Claims, fn func(Tx) error) error
	// CreateTenant inserts a tenant. The caller's own tenant scope cannot hold a
	// row of a tenant that does not exist yet, so this runs under the new tenant.
	CreateTenant(ctx context.Context, t Tenant) error
}

// Tx is the work of one transaction. Every read is limited to the tenant of the
// transaction; a missing row is ErrNotFound.
type Tx interface {
	// InsertProject inserts p; a taken key in the tenant is ErrDuplicateKey.
	InsertProject(p Project) error
	// Project returns the project with that id.
	Project(id string) (Project, error)
	// ProjectByKey returns the project with that key.
	ProjectByKey(key string) (Project, error)
	// Projects returns projects in id order after cursor, at most limit+1 of
	// them. A non-nil ids restricts the result to those ids.
	Projects(ids []string, cursor string, limit int) ([]Project, error)
	// SaveProject writes name, archived and settings of p.
	SaveProject(p Project) error

	// InsertSkills inserts the base pack rows.
	InsertSkills(pins []SkillPin) error
	// InsertEnvironment inserts an environment.
	InsertEnvironment(e Environment) error
	// InsertConfigRevision inserts one configuration revision.
	InsertConfigRevision(r ConfigRevision) error

	// Members returns the members of a project ordered by subject.
	Members(projectID string) ([]Member, error)
	// Member returns one member, or false when the subject is not a member.
	Member(projectID, subject string) (Member, bool, error)
	// MemberProjectIDs returns the ids of the projects subject is a member of.
	MemberProjectIDs(subject string) ([]string, error)
	// InsertMember inserts m; a second row for the subject is ErrDuplicateMember.
	InsertMember(m Member) error
	// DeleteMember removes a member; a missing one is ErrNotFound.
	DeleteMember(projectID, subject string) error

	// Tenants returns the tenants visible to the transaction in id order after
	// cursor, at most limit+1 of them.
	Tenants(cursor string, limit int) ([]Tenant, error)

	// InsertAudit inserts an audit row in this transaction.
	InsertAudit(e audit.Entry) error
	// Audit reads audit rows of the transaction's tenant.
	Audit(f audit.Filter) ([]audit.Entry, error)
}
