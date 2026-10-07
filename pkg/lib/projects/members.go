package projects

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

const maxSubjectLen = 255

// MemberRoles are the roles a member row may hold.
var MemberRoles = []common.Role{common.RoleProjectAdmin, common.RoleQa, common.RoleApprover, common.RoleViewer}

// Member is one row of qa_project_members as the API returns it.
type Member struct {
	// ProjectID is the project the member belongs to.
	ProjectID string `json:"projectId"`
	// Subject is the token subject of the member.
	Subject string `json:"subject"`
	// Role is the member's role in the project.
	Role string `json:"role"`
}

func validMemberRole(role string) bool {
	for _, r := range MemberRoles {
		if string(r) == role {
			return true
		}
	}
	return false
}

// ListMembers returns one page of the members of a project ordered by subject,
// and the cursor of the next page. A project the caller's tenant cannot see is 404.
func (s *Service) ListMembers(ctx context.Context, claims common.Claims, projectID string, page Page) ([]Member, string, error) {
	after, err := decodeKeyCursor(page.Cursor)
	if err != nil {
		return nil, "", err
	}
	var rows []models.ProjectMember
	err = s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		if _, err := loadProject(tx, projectID, false); err != nil {
			return err
		}
		q := tx.Where("project_id = ?", projectID)
		if after != "" {
			q = q.Where("subject > ?", after)
		}
		return q.Order("subject ASC").Limit(page.Limit + 1).Find(&rows).Error
	})
	if err != nil {
		return nil, "", wrapList("members", err)
	}
	next := ""
	if len(rows) > page.Limit {
		rows = rows[:page.Limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(rows[len(rows)-1].Subject))
	}
	out := make([]Member, len(rows))
	for i, r := range rows {
		out[i] = Member{ProjectID: r.ProjectID, Subject: r.Subject, Role: r.Role}
	}
	return out, next, nil
}

// AddMember gives subject a role in a project and records project.member_added.
// An unknown role or an empty subject is 422; a subject that is a member already
// is 409.
func (s *Service) AddMember(ctx context.Context, claims common.Claims, projectID, subject, role string) (Member, error) {
	subject = strings.TrimSpace(subject)
	switch {
	case subject == "" || utf8.RuneCountInString(subject) > maxSubjectLen:
		return Member{}, httpx.Unprocessable(fmt.Sprintf("subject is required and at most %d characters", maxSubjectLen))
	case !validMemberRole(role):
		return Member{}, httpx.Unprocessable("role must be one of project_admin, qa, approver, viewer")
	}
	row := models.ProjectMember{ID: ids.New(), ProjectID: projectID, Subject: subject, Role: role}
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		if _, err := loadProject(tx, projectID, true); err != nil {
			return err
		}
		if err := tx.Create(&row).Error; err != nil {
			if uniqueViolation(err) {
				return httpx.Conflict("the subject is a member of the project already")
			}
			return fmt.Errorf("projects: add member: %w", err)
		}
		return audit.Record(auditCtx(ctx, tx, claims, projectID), ActionMemberAdded, map[string]any{"subject": subject, "role": role})
	})
	if err != nil {
		return Member{}, err
	}
	return Member{ProjectID: projectID, Subject: subject, Role: role}, nil
}

// RemoveMember deletes the membership of subject and records
// project.member_removed. A subject that is not a member is 404. Removing the
// only project_admin is 409 with the code last_admin; the project row is locked
// while the admins are counted, so two removals cannot both pass.
func (s *Service) RemoveMember(ctx context.Context, claims common.Claims, projectID, subject string) error {
	return s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		if _, err := loadProject(tx, projectID, true); err != nil {
			return err
		}
		var row models.ProjectMember
		err := tx.Where("project_id = ? AND subject = ?", projectID, subject).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("member not found")
		}
		if err != nil {
			return fmt.Errorf("projects: find member: %w", err)
		}
		if row.Role == string(common.RoleProjectAdmin) {
			var admins int64
			err := tx.Model(&models.ProjectMember{}).
				Where("project_id = ? AND role = ?", projectID, common.RoleProjectAdmin).Count(&admins).Error
			if err != nil {
				return fmt.Errorf("projects: count admins: %w", err)
			}
			if admins <= 1 {
				return ErrLastAdmin()
			}
		}
		if err := tx.Delete(&models.ProjectMember{}, "id = ?", row.ID).Error; err != nil {
			return fmt.Errorf("projects: remove member: %w", err)
		}
		return audit.Record(auditCtx(ctx, tx, claims, projectID), ActionMemberRemoved, map[string]any{"subject": subject, "role": row.Role})
	})
}

func wrapList(what string, err error) error {
	var he *httpx.Error
	if errors.As(err, &he) {
		return err
	}
	return fmt.Errorf("projects: list %s: %w", what, err)
}
