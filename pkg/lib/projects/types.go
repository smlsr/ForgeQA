package projects

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

// Audit actions the service records.
const (
	ActionProjectCreated = "project.created"
	ActionProjectUpdated = "project.updated"
	ActionProjectArchive = "project.archived"
	ActionMemberAdded    = "project.member.added"
	ActionMemberRemoved  = "project.member.removed"
	ActionTenantCreated  = "tenant.created"
)

// Machine readable error codes beyond the generic httpx codes.
const (
	CodeArchived  = "archived"
	CodeLastAdmin = "last_admin"
)

// KindQA is the qa_config_revisions kind of the project configuration (qa.yaml).
const KindQA = "qa"

// DefaultEnvironment is the environment every project starts with.
const DefaultEnvironment = "local-compose"

// Defaults of a freshly cloned base pack entry until K-001 supplies the pins.
const (
	basePackVersion = "1.0.0"
	basePackOrigin  = "bundled"
)

var (
	// ErrNotFound is returned for a project, tenant or member that the caller's
	// tenant does not hold. It names nothing.
	ErrNotFound = errors.New("projects: not found")
	// ErrDuplicateKey is returned by Tx.InsertProject when the tenant already has
	// a project with that key.
	ErrDuplicateKey = errors.New("projects: project key already exists in the tenant")
	// ErrDuplicateMember is returned by Tx.InsertMember for a subject that is a
	// member already.
	ErrDuplicateMember = errors.New("projects: subject is already a member")
	// ErrDuplicateTenant is returned by Store.CreateTenant for a taken tenant id.
	ErrDuplicateTenant = errors.New("projects: tenant already exists")
)

var (
	keyPattern    = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
	tenantPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
)

// Project is a row of qa_projects as the API returns it.
type Project struct {
	ID          string          `json:"id"`
	TenantID    string          `json:"tenantId"`
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	Archived    bool            `json:"archived"`
	SCMKind     string          `json:"scmKind,omitempty"`
	TrackerKind string          `json:"trackerKind,omitempty"`
	Settings    json.RawMessage `json:"settings,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// Member is a row of qa_project_members.
type Member struct {
	ProjectID string      `json:"projectId"`
	Subject   string      `json:"subject"`
	Role      common.Role `json:"role"`
}

// Tenant is a row of qa_tenants.
type Tenant struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// SkillPin is a row of qa_project_skills.
type SkillPin struct {
	ProjectID string
	SkillKey  string
	Version   string
	Enabled   bool
	Origin    string
}

// Environment is a row of qa_environments.
type Environment struct {
	ProjectID    string
	Name         string
	Capabilities []string
}

// ConfigRevision is a row of qa_config_revisions.
type ConfigRevision struct {
	ProjectID string
	Kind      string
	Body      json.RawMessage
	Actor     string
}

// CreateInput is the body of POST /v1/projects. The tenant is never part of it.
type CreateInput struct {
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	SCMKind     string          `json:"scmKind,omitempty"`
	TrackerKind string          `json:"trackerKind,omitempty"`
	Settings    json.RawMessage `json:"settings,omitempty"`
	// IdempotencyKey is the Idempotency-Key header of the request.
	IdempotencyKey string `json:"-"`
}

// UpdateInput is the body of PUT /v1/projects/{id}. A nil field is left alone.
type UpdateInput struct {
	Name     *string         `json:"name,omitempty"`
	Settings json.RawMessage `json:"settings,omitempty"`
}

// MemberInput is the body of POST /v1/projects/{id}/members.
type MemberInput struct {
	Subject string      `json:"subject"`
	Role    common.Role `json:"role"`
}

// TenantInput is the body of POST /v1/tenants.
type TenantInput struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

// MemberRoles are the roles a project member can hold.
var MemberRoles = []common.Role{common.RoleProjectAdmin, common.RoleQa, common.RoleApprover, common.RoleViewer}

// archivedError is the 409 {code:archived} a run start gets for an archived project.
func archivedError() *httpx.Error {
	return &httpx.Error{Status: http.StatusConflict, Code: CodeArchived, Message: "the project is archived"}
}

func lastAdminError() *httpx.Error {
	return &httpx.Error{Status: http.StatusConflict, Code: CodeLastAdmin, Message: "a project needs at least one project_admin"}
}

// AssertActive returns the 409 {code:archived} error when p is archived and nil
// otherwise. Run start (A-002) calls it before it queues a run.
func AssertActive(p Project) error {
	if p.Archived {
		return archivedError()
	}
	return nil
}
