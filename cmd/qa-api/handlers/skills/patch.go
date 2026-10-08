package skills

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type patchRequest struct {
	Enabled  *bool   `json:"enabled"`
	Version  *string `json:"version"`
	Maturity *string `json:"maturity"`
}

type conflictBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// patch answers PATCH /v1/skills/{skillKey}: enable, disable, pin a version of
// the skill for the project, or (platform_admin) deprecate it for everyone.
// Repeating a request leaves the same state.
func (s *Service) patch(w http.ResponseWriter, r *http.Request) error {
	projectID, err := s.project(r)
	if err != nil {
		return err
	}
	key := chi.URLParam(r, "skillKey")
	var req patchRequest
	if err := httpx.DecodeJSON(r, &req, maxPatchBytes, httpx.Strict()); err != nil {
		return err
	}
	if req.Enabled == nil && req.Version == nil && req.Maturity == nil {
		return httpx.BadRequest("body needs enabled, version or maturity")
	}
	ctx := r.Context()
	rows, err := s.Store.CatalogRows(ctx, projectID, key)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return httpx.NotFound("skill not found")
	}

	if req.Maturity != nil {
		if err := s.deprecate(r, projectID, key, rows, *req.Maturity); err != nil {
			return err
		}
		if req.Enabled == nil && req.Version == nil {
			return s.writePin(w, r, projectID, key)
		}
		if rows, err = s.Store.CatalogRows(ctx, projectID, key); err != nil {
			return err
		}
	}
	if req.Enabled == nil && req.Version == nil {
		return httpx.BadRequest("body needs enabled or version")
	}

	pins, err := s.Store.Pins(ctx, projectID)
	if err != nil {
		return err
	}
	var pin Pin
	havePin := false
	for _, p := range pins {
		if p.Key == key {
			pin, havePin = p, true
		}
	}

	version := pin.Version
	if req.Version != nil {
		version = *req.Version
	}
	if version == "" {
		latestRow, _ := latest(rows)
		version = latestRow.Version
	}
	row, ok := findVersion(rows, key, version)
	if !ok {
		return respond(w, http.StatusConflict, conflictBody{Code: CodeUnknownVersion, Message: "version " + version + " is not in the catalog"})
	}

	wasEnabled := havePin && pin.Enabled
	pin = Pin{Key: key, Version: version, Enabled: wasEnabled, Origin: row.Origin, SourceDigest: row.SourceDigest}
	action := ActionPin
	if req.Enabled != nil {
		pin.Enabled = *req.Enabled
		action = ActionDisable
		if pin.Enabled {
			action = ActionEnable
		}
	}

	approvalID := ""
	if pin.Enabled && !wasEnabled {
		if approvalID, err = s.requestCostApproval(r, projectID, row); err != nil {
			return err
		}
	}
	if err := s.Store.SavePin(ctx, projectID, pin); err != nil {
		return err
	}
	if err := s.publish(r, projectID, key, action, version); err != nil {
		return err
	}
	out := projectSkill(pin, row)
	out.ApprovalID = approvalID
	return httpx.WriteJSON(w, http.StatusOK, out)
}

// deprecate applies {maturity:"deprecated"}. Maturity is a platform-wide fact,
// so it needs platform_admin, and deprecated is the only value a request may set.
func (s *Service) deprecate(r *http.Request, projectID, key string, rows []CatalogEntry, maturity string) error {
	if !isPlatformAdmin(r) {
		return httpx.Forbidden("platform_admin role required to change maturity")
	}
	if maturity != string(common.MaturityDeprecated) {
		return httpx.BadRequest("maturity can only be set to deprecated")
	}
	if err := s.Store.SetMaturity(r.Context(), key, common.MaturityDeprecated); err != nil {
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound("skill not found")
		}
		return err
	}
	latestRow, _ := latest(rows)
	return s.publish(r, projectID, key, ActionDeprecate, latestRow.Version)
}

// writePin answers with the project's pin of key, or an unpinned view when the
// project has none.
func (s *Service) writePin(w http.ResponseWriter, r *http.Request, projectID, key string) error {
	row, err := s.resolveRow(r, key, "")
	if err != nil {
		return err
	}
	pins, err := s.Store.Pins(r.Context(), projectID)
	if err != nil {
		return err
	}
	for _, p := range pins {
		if p.Key == key {
			return httpx.WriteJSON(w, http.StatusOK, projectSkill(p, row))
		}
	}
	return httpx.WriteJSON(w, http.StatusOK, projectSkill(Pin{Key: key, Version: row.Version, Origin: row.Origin}, row))
}

// requestCostApproval records a costly_skill approval when the skill is
// costClass high and the project's skills.costCeiling is below high. The pin
// is applied either way; the approval is the record an approver works from.
func (s *Service) requestCostApproval(r *http.Request, projectID string, row CatalogEntry) (string, error) {
	if row.Manifest.Applicability.CostClass != common.CostClassHigh || s.Approvals == nil {
		return "", nil
	}
	ceiling := defaultCostCeiling
	if s.Config != nil {
		cfg, _, err := s.Config.Effective(r.Context(), projectID)
		switch {
		case err == nil:
			if cfg.Skills != nil && cfg.Skills.CostCeiling != "" {
				ceiling = cfg.Skills.CostCeiling
			}
		case errors.Is(err, ports.ErrNotFound):
		default:
			return "", err
		}
	}
	if ceiling == common.CostClassHigh {
		return "", nil
	}
	a, err := s.Approvals.Request(r.Context(), common.ApprovalRequest{
		ProjectID:   projectID,
		Kind:        common.ApprovalKindCostlySkill,
		Subject:     row.Key,
		RequestedBy: subject(r),
	})
	if err != nil {
		return "", err
	}
	return a.ID, nil
}
