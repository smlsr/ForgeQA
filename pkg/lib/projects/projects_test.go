package projects_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
)

var (
	adminT1 = common.Claims{TenantID: "t1", Subject: "u-admin", Roles: []common.Role{common.RoleTenantAdmin}}
	qaT1    = common.Claims{TenantID: "t1", Subject: "u-qa", Roles: []common.Role{common.RoleQa}, ProjectIDs: []string{"p-hos"}}
	qaT2    = common.Claims{TenantID: "t2", Subject: "u-t2", Roles: []common.Role{common.RoleQa}, ProjectIDs: []string{"p-other"}}
	ctx     = context.Background()
)

func newService(t *testing.T, opts ...projects.Option) (*projects.Service, *dbtest.Env) {
	t.Helper()
	env := dbtest.New(t)
	return projects.New(env.DB, opts...), env
}

func httpErr(t *testing.T, err error, status int, code string) {
	t.Helper()
	var he *httpx.Error
	if !errors.As(err, &he) {
		t.Fatalf("err = %v, want *httpx.Error %d %s", err, status, code)
	}
	if he.Status != status || he.Code != code {
		t.Fatalf("err = %d %s (%s), want %d %s", he.Status, he.Code, he.Message, status, code)
	}
}

func count(t *testing.T, env *dbtest.Env, c common.Claims, model any, where string, args ...any) int64 {
	t.Helper()
	var n int64
	err := env.WithTenant(ctx, c, func(tx *gorm.DB) error {
		return tx.Model(model).Where(where, args...).Count(&n).Error
	})
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestProjects_AC1_CreateSeedsSkillsEnvironmentRevision(t *testing.T) {
	svc, env := newService(t, projects.WithBasePack([]string{"gotest-unit", "manual", "gotest-unit"}))
	p, err := svc.Create(ctx, adminT1, projects.CreateInput{Key: "DEMO", Name: "Demo"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if p.ID == "" || p.TenantID != "t1" || p.Key != "DEMO" || p.Archived {
		t.Fatalf("project = %+v", p)
	}
	if n := count(t, env, adminT1, &models.ProjectSkill{}, "project_id = ? AND enabled", p.ID); n != 2 {
		t.Fatalf("skills = %d, want the 2 distinct base pack keys", n)
	}
	if n := count(t, env, adminT1, &models.ConfigRevision{}, "project_id = ? AND kind = 'qa'", p.ID); n != 1 {
		t.Fatalf("qa revisions = %d, want 1", n)
	}
	if n := count(t, env, adminT1, &models.Environment{}, "project_id = ? AND name = 'local-compose'", p.ID); n != 1 {
		t.Fatalf("local-compose environments = %d, want 1", n)
	}
	if n := count(t, env, adminT1, &models.Audit{}, "project_id = ? AND action = 'project.created' AND actor = 'u-admin'", p.ID); n != 1 {
		t.Fatalf("project.created rows = %d, want 1", n)
	}
	var doc struct {
		Skills struct {
			BasePack []string `json:"basePack"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(p.Settings, &doc); err != nil || len(doc.Skills.BasePack) != 2 {
		t.Fatalf("settings = %s (%v), want the cloned pack recorded", p.Settings, err)
	}
}

func TestProjects_AC1_SettingsNameTheBasePack(t *testing.T) {
	svc, env := newService(t)
	p, err := svc.Create(ctx, adminT1, projects.CreateInput{
		Key: "WEB1", Name: "Web", SCMKind: "github", TrackerKind: "jira_cloud",
		Settings: json.RawMessage(`{"skills":{"basePack":["playwright-ui","manual"]}}`),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if n := count(t, env, adminT1, &models.ProjectSkill{}, "project_id = ?", p.ID); n != 2 {
		t.Fatalf("skills = %d, want the 2 named in settings", n)
	}
	if p.SCMKind == nil || *p.SCMKind != "github" || p.TrackerKind == nil || *p.TrackerKind != "jira_cloud" {
		t.Fatalf("kinds = %v %v", p.SCMKind, p.TrackerKind)
	}
}

func TestProjects_AC1_DefaultBasePackIsTheSeedPack(t *testing.T) {
	svc, env := newService(t)
	p, err := svc.Create(ctx, adminT1, projects.CreateInput{Key: "DEF1", Name: "Defaults"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if n := count(t, env, adminT1, &models.ProjectSkill{}, "project_id = ?", p.ID); n < 10 {
		t.Fatalf("skills = %d, want the default pack", n)
	}
}

func TestProjects_AC6_CreateRejectsBadInput(t *testing.T) {
	svc, _ := newService(t)
	tests := map[string]projects.CreateInput{
		"lower case key":     {Key: "demo", Name: "x"},
		"one character key":  {Key: "D", Name: "x"},
		"eleven char key":    {Key: "ABCDEFGHIJK", Name: "x"},
		"digit first":        {Key: "1ABC", Name: "x"},
		"empty name":         {Key: "DEMO", Name: "  "},
		"unknown scm":        {Key: "DEMO", Name: "x", SCMKind: "svn"},
		"unknown tracker":    {Key: "DEMO", Name: "x", TrackerKind: "trello"},
		"settings not obj":   {Key: "DEMO", Name: "x", Settings: json.RawMessage(`[1]`)},
		"pack not a list":    {Key: "DEMO", Name: "x", Settings: json.RawMessage(`{"skills":{"basePack":"gotest-unit"}}`)},
		"schema violation":   {Key: "DEMO", Name: "x", Settings: json.RawMessage(`{"clarification":{"mode":"nope"}}`)},
		"skills not object":  {Key: "DEMO", Name: "x", Settings: json.RawMessage(`{"skills":3}`)},
		"pack entry not str": {Key: "DEMO", Name: "x", Settings: json.RawMessage(`{"skills":{"basePack":[1]}}`)},
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := svc.Create(ctx, adminT1, in)
			httpErr(t, err, http.StatusUnprocessableEntity, httpx.CodeUnprocessable)
		})
	}
}

func TestProjects_AC6_DuplicateKeyIs409OnlyInsideTheTenant(t *testing.T) {
	svc, _ := newService(t)
	if _, err := svc.Create(ctx, adminT1, projects.CreateInput{Key: "DEMO", Name: "one"}); err != nil {
		t.Fatalf("first: %v", err)
	}
	_, err := svc.Create(ctx, adminT1, projects.CreateInput{Key: "DEMO", Name: "two"})
	httpErr(t, err, http.StatusConflict, httpx.CodeConflict)

	adminT2 := common.Claims{TenantID: "t2", Subject: "u-a2", Roles: []common.Role{common.RoleTenantAdmin}}
	if _, err := svc.Create(ctx, adminT2, projects.CreateInput{Key: "DEMO", Name: "other tenant"}); err != nil {
		t.Fatalf("same key in another tenant: %v", err)
	}
}

func TestProjects_AC6_FailedCreateLeavesNothingBehind(t *testing.T) {
	svc, env := newService(t, projects.WithBasePack([]string{"gotest-unit"}))
	_, err := svc.Create(ctx, adminT1, projects.CreateInput{Key: "HOS", Name: "dup of seeded"})
	httpErr(t, err, http.StatusConflict, httpx.CodeConflict)
	if n := count(t, env, adminT1, &models.Audit{}, "action = 'project.created'"); n != 0 {
		t.Fatalf("audit rows after a failed create = %d", n)
	}
}

func TestProjects_AC6_CreateInSubTenantStaysInIt(t *testing.T) {
	svc, env := newService(t)
	c := adminT1
	c.SubTenantID = "s1"
	p, err := svc.Create(ctx, c, projects.CreateInput{Key: "SUB1", Name: "Sub"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if n := count(t, env, c, &models.Project{}, "id = ? AND subtenant_id = 's1'", p.ID); n != 1 {
		t.Fatalf("project not stored in the sub-tenant")
	}
}

func TestProjects_AC3_ListShowsOnlyProjectsOfTheCallerTenantAndMembership(t *testing.T) {
	svc, _ := newService(t)
	list := func(c common.Claims) []string {
		t.Helper()
		got, next, err := svc.List(ctx, c, projects.Page{Limit: 50})
		if err != nil || next != "" {
			t.Fatalf("List: next=%q err=%v", next, err)
		}
		var keys []string
		for _, p := range got {
			keys = append(keys, p.Key)
		}
		return keys
	}
	eq := func(got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	}
	eq(list(qaT2), "OTH")
	eq(list(qaT1), "HOS")
	eq(list(adminT1), "HOS", "LOOM")

	nobody := common.Claims{TenantID: "t1", Subject: "u-new", Roles: []common.Role{common.RoleViewer}}
	eq(list(nobody))
	if _, err := svc.AddMember(ctx, adminT1, "p-loom", "u-new", "viewer"); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	eq(list(nobody), "LOOM")
}

func TestProjects_AC6_ListPagesByKey(t *testing.T) {
	svc, _ := newService(t)
	for _, k := range []string{"AAA", "BBB", "CCC"} {
		if _, err := svc.Create(ctx, adminT1, projects.CreateInput{Key: k, Name: k, Settings: json.RawMessage(`{"skills":{"basePack":[]}}`)}); err != nil {
			t.Fatalf("Create %s: %v", k, err)
		}
	}
	var keys []string
	cursor := ""
	for i := 0; i < 6; i++ {
		page, next, err := svc.List(ctx, adminT1, projects.Page{Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		for _, p := range page {
			keys = append(keys, p.Key)
		}
		if next == "" {
			break
		}
		cursor = next
	}
	want := []string{"AAA", "BBB", "CCC", "HOS", "LOOM"}
	if len(keys) != len(want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys = %v, want %v", keys, want)
		}
	}
	_, _, err := svc.List(ctx, adminT1, projects.Page{Limit: 2, Cursor: "%%"})
	httpErr(t, err, http.StatusBadRequest, httpx.CodeBadRequest)
}

func TestProjects_AC3_GetOfAnotherTenantIs404(t *testing.T) {
	svc, _ := newService(t)
	_, err := svc.Get(ctx, qaT2, "p-hos")
	httpErr(t, err, http.StatusNotFound, httpx.CodeNotFound)
	_, err = svc.Get(ctx, qaT1, "p-nope")
	httpErr(t, err, http.StatusNotFound, httpx.CodeNotFound)
	p, err := svc.Get(ctx, qaT1, "p-hos")
	if err != nil || p.Key != "HOS" {
		t.Fatalf("Get own: %+v %v", p, err)
	}
}

func TestProjects_AC6_UpdateChangesNameAndWritesARevisionForSettings(t *testing.T) {
	svc, env := newService(t)
	name := "Humanify"
	p, err := svc.Update(ctx, adminT1, "p-hos", projects.UpdateInput{Name: &name})
	if err != nil || p.Name != "Humanify" {
		t.Fatalf("rename: %+v %v", p, err)
	}
	if n := count(t, env, adminT1, &models.ConfigRevision{}, "project_id = 'p-hos' AND kind = 'qa'"); n != 0 {
		t.Fatalf("a rename wrote %d revisions", n)
	}

	p, err = svc.Update(ctx, adminT1, "p-hos", projects.UpdateInput{Settings: json.RawMessage(`{"pipeline":{"planApproval":true},"skills":{"basePack":["manual"]}}`)})
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if string(p.Settings) == "" {
		t.Fatalf("settings missing from the answer")
	}
	p, err = svc.Update(ctx, adminT1, "p-hos", projects.UpdateInput{Settings: json.RawMessage(`{"pipeline":{"planApproval":false}}`)})
	if err != nil || strings.Contains(string(p.Settings), "basePack") {
		t.Fatalf("an update must not inject the default pack: %s (%v)", p.Settings, err)
	}
	if n := count(t, env, adminT1, &models.ConfigRevision{}, "project_id = 'p-hos' AND kind = 'qa'"); n != 2 {
		t.Fatalf("qa revisions = %d, want 2", n)
	}
	if n := count(t, env, adminT1, &models.Audit{}, "project_id = 'p-hos' AND action = 'project.updated'"); n != 3 {
		t.Fatalf("project.updated rows = %d, want 3", n)
	}
}

func TestProjects_AC6_UpdateRejectsBadInput(t *testing.T) {
	svc, env := newService(t)
	empty := " "
	for name, in := range map[string]projects.UpdateInput{
		"nothing":    {},
		"blank name": {Name: &empty},
		"bad schema": {Settings: json.RawMessage(`{"clarification":{"mode":"nope"}}`)},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svc.Update(ctx, adminT1, "p-hos", in)
			httpErr(t, err, http.StatusUnprocessableEntity, httpx.CodeUnprocessable)
		})
	}
	n := "x"
	_, err := svc.Update(ctx, qaT2, "p-hos", projects.UpdateInput{Name: &n})
	httpErr(t, err, http.StatusNotFound, httpx.CodeNotFound)
	if c := count(t, env, adminT1, &models.Audit{}, "action = 'project.updated'"); c != 0 {
		t.Fatalf("refused updates wrote %d audit rows", c)
	}
}

func TestProjects_AC4_ArchiveIsIdempotentAndAuditedOnce(t *testing.T) {
	svc, env := newService(t)
	for i := 0; i < 2; i++ {
		p, err := svc.Archive(ctx, adminT1, "p-hos")
		if err != nil || !p.Archived {
			t.Fatalf("archive %d: %+v %v", i, p, err)
		}
	}
	if n := count(t, env, adminT1, &models.Audit{}, "project_id = 'p-hos' AND action = 'project.archived'"); n != 1 {
		t.Fatalf("project.archived rows = %d, want 1", n)
	}
	_, err := svc.Archive(ctx, qaT2, "p-hos")
	httpErr(t, err, http.StatusNotFound, httpx.CodeNotFound)
}

func TestProjects_AC4_AssertActiveRejectsArchived(t *testing.T) {
	svc, env := newService(t)
	check := func(id string) error {
		return env.WithTenant(ctx, adminT1, func(tx *gorm.DB) error { return projects.AssertActive(tx, id) })
	}
	if err := check("p-hos"); err != nil {
		t.Fatalf("active project: %v", err)
	}
	if _, err := svc.Archive(ctx, adminT1, "p-hos"); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	err := check("p-hos")
	httpErr(t, err, http.StatusConflict, projects.CodeArchived)
	httpErr(t, check("p-nope"), http.StatusNotFound, httpx.CodeNotFound)
	if err := check("p-loom"); err != nil {
		t.Fatalf("other project: %v", err)
	}
}

func TestProjects_AC4_LastProjectAdminCannotBeRemoved(t *testing.T) {
	svc, _ := newService(t)
	if _, err := svc.AddMember(ctx, adminT1, "p-hos", "u-pa", "project_admin"); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if _, err := svc.AddMember(ctx, adminT1, "p-hos", "u-q", "qa"); err != nil {
		t.Fatalf("AddMember qa: %v", err)
	}
	httpErr(t, svc.RemoveMember(ctx, adminT1, "p-hos", "u-pa"), http.StatusConflict, projects.CodeLastAdmin)
	if err := svc.RemoveMember(ctx, adminT1, "p-hos", "u-q"); err != nil {
		t.Fatalf("a qa member can leave: %v", err)
	}
	if _, err := svc.AddMember(ctx, adminT1, "p-hos", "u-pb", "project_admin"); err != nil {
		t.Fatalf("second admin: %v", err)
	}
	if err := svc.RemoveMember(ctx, adminT1, "p-hos", "u-pa"); err != nil {
		t.Fatalf("with two admins one may leave: %v", err)
	}
	httpErr(t, svc.RemoveMember(ctx, adminT1, "p-hos", "u-pb"), http.StatusConflict, projects.CodeLastAdmin)
}

func TestProjects_AC6_MembersAddListRemoveAndRefuse(t *testing.T) {
	svc, env := newService(t)
	m, err := svc.AddMember(ctx, adminT1, "p-hos", " u-viewer ", "viewer")
	if err != nil || m.Subject != "u-viewer" || m.Role != "viewer" || m.ProjectID != "p-hos" {
		t.Fatalf("AddMember: %+v %v", m, err)
	}
	_, err = svc.AddMember(ctx, adminT1, "p-hos", "u-viewer", "qa")
	httpErr(t, err, http.StatusConflict, httpx.CodeConflict)
	_, err = svc.AddMember(ctx, adminT1, "p-hos", "u-x", "tenant_admin")
	httpErr(t, err, http.StatusUnprocessableEntity, httpx.CodeUnprocessable)
	_, err = svc.AddMember(ctx, adminT1, "p-hos", "", "qa")
	httpErr(t, err, http.StatusUnprocessableEntity, httpx.CodeUnprocessable)
	_, err = svc.AddMember(ctx, qaT2, "p-hos", "u-x", "qa")
	httpErr(t, err, http.StatusNotFound, httpx.CodeNotFound)
	if _, err := svc.AddMember(ctx, adminT1, "p-hos", "a-first", "qa"); err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	page, next, err := svc.ListMembers(ctx, adminT1, "p-hos", projects.Page{Limit: 1})
	if err != nil || len(page) != 1 || page[0].Subject != "a-first" || next == "" {
		t.Fatalf("first page: %+v next=%q err=%v", page, next, err)
	}
	page, next, err = svc.ListMembers(ctx, adminT1, "p-hos", projects.Page{Limit: 1, Cursor: next})
	if err != nil || len(page) != 1 || page[0].Subject != "u-viewer" || next != "" {
		t.Fatalf("second page: %+v next=%q err=%v", page, next, err)
	}
	_, _, err = svc.ListMembers(ctx, qaT2, "p-hos", projects.Page{Limit: 5})
	httpErr(t, err, http.StatusNotFound, httpx.CodeNotFound)

	httpErr(t, svc.RemoveMember(ctx, adminT1, "p-hos", "u-ghost"), http.StatusNotFound, httpx.CodeNotFound)
	httpErr(t, svc.RemoveMember(ctx, qaT2, "p-hos", "u-viewer"), http.StatusNotFound, httpx.CodeNotFound)
	if err := svc.RemoveMember(ctx, adminT1, "p-hos", "u-viewer"); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	for action, want := range map[string]int64{"project.member_added": 2, "project.member_removed": 1} {
		if n := count(t, env, adminT1, &models.Audit{}, "project_id = 'p-hos' AND action = ?", action); n != want {
			t.Fatalf("%s rows = %d, want %d", action, n, want)
		}
	}
}

func TestProjects_AC5_TenantsCreateListAndRefuse(t *testing.T) {
	svc, env := newService(t)
	platform := common.Claims{TenantID: "t1", Subject: "u-root", Roles: []common.Role{common.RolePlatformAdmin}}

	tn, err := svc.CreateTenant(ctx, platform, projects.TenantInput{ID: "t3", Name: " Third "})
	if err != nil || tn.ID != "t3" || tn.Name != "Third" {
		t.Fatalf("CreateTenant: %+v %v", tn, err)
	}
	generated, err := svc.CreateTenant(ctx, platform, projects.TenantInput{Name: "Generated"})
	if err != nil || generated.ID == "" {
		t.Fatalf("generated id: %+v %v", generated, err)
	}
	_, err = svc.CreateTenant(ctx, platform, projects.TenantInput{ID: "t3", Name: "again"})
	httpErr(t, err, http.StatusConflict, httpx.CodeConflict)
	_, err = svc.CreateTenant(ctx, platform, projects.TenantInput{ID: "t2", Name: "taken by the seed"})
	httpErr(t, err, http.StatusConflict, httpx.CodeConflict)
	_, err = svc.CreateTenant(ctx, platform, projects.TenantInput{ID: "Bad Id", Name: "x"})
	httpErr(t, err, http.StatusUnprocessableEntity, httpx.CodeUnprocessable)
	_, err = svc.CreateTenant(ctx, platform, projects.TenantInput{ID: "t4", Name: ""})
	httpErr(t, err, http.StatusUnprocessableEntity, httpx.CodeUnprocessable)

	own, err := svc.ListTenants(ctx, platform)
	if err != nil || len(own) != 1 || own[0].ID != "t1" {
		t.Fatalf("ListTenants = %+v %v, want only the caller's tenant", own, err)
	}

	newScope := common.Claims{TenantID: "t3", Subject: "u-root"}
	if n := count(t, env, newScope, &models.Audit{}, "action = ? AND actor = 'u-root'", projects.ActionTenantCreated); n != 1 {
		t.Fatalf("tenant.created rows in the new tenant = %d, want 1", n)
	}
}
