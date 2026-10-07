package skills

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// catalog is GET /v1/skills/catalog: every qa_skills row, paginated by key.
func (s *Service) catalog(w http.ResponseWriter, r *http.Request) error {
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	rows, err := s.cfg.Store.Catalog(r.Context())
	if err != nil {
		return err
	}
	page, next := pageByKey(rows, func(e CatalogEntry) string { return e.Key }, cursor, limit)
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(page, next))
}

// list is GET /v1/skills: the catalog rows the project has a pin for.
func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	project, err := s.project(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	pins, err := s.cfg.Store.Pins(r.Context(), project)
	if err != nil {
		return err
	}
	rows, err := s.cfg.Store.Catalog(r.Context())
	if err != nil {
		return err
	}
	byKey := make(map[string]CatalogEntry, len(rows))
	for _, e := range rows {
		byKey[e.Key] = e
	}
	var items []ProjectSkill
	for _, p := range pins {
		if e, ok := byKey[p.Key]; ok {
			items = append(items, projectSkill(e, p))
		}
	}
	page, next := pageByKey(items, func(p ProjectSkill) string { return p.SkillKey }, cursor, limit)
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(page, next))
}

// pageByKey slices rows, already ordered by key, after the cursor key.
func pageByKey[T any](rows []T, keyOf func(T) string, cursor string, limit int) (page []T, next string) {
	if cursor != "" {
		i, _ := slices.BinarySearchFunc(rows, cursor, func(row T, c string) int {
			switch k := keyOf(row); {
			case k <= c:
				return -1
			default:
				return 1
			}
		})
		rows = rows[i:]
	}
	if len(rows) > limit {
		return rows[:limit], keyOf(rows[limit-1])
	}
	return rows, ""
}

type patchRequest struct {
	Enabled  *bool   `json:"enabled"`
	Version  *string `json:"version"`
	Maturity *string `json:"maturity"`
}

// patch is PATCH /v1/skills/{skillKey}: enable, disable, pin a version, and
// (platform_admin) change the catalog maturity. It is idempotent and publishes
// com.forgeqa.skill.changed on every call that carries a change.
func (s *Service) patch(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	project, err := s.project(r)
	if err != nil {
		return err
	}
	claims, err := s.claims(r)
	if err != nil {
		return err
	}
	var req patchRequest
	if err := httpx.DecodeJSON(r, &req, maxJSONBody, httpx.Strict()); err != nil {
		return err
	}
	if req.Enabled == nil && req.Version == nil && req.Maturity == nil {
		return httpx.BadRequest("body must set enabled, version or maturity")
	}
	key := chi.URLParam(r, "skillKey")
	entry, ok, err := s.cfg.Store.Skill(ctx, key)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("skill not found")
	}
	if req.Version != nil && *req.Version != entry.Version {
		return apiError(http.StatusConflict, CodeUnknownVersion, "version "+*req.Version+" is not in the catalog")
	}
	if req.Maturity != nil {
		if !claims.HasRole(common.RolePlatformAdmin) {
			return httpx.Forbidden("platform_admin role required to change maturity")
		}
		if !slices.Contains(common.Maturity("").Values(), common.Maturity(*req.Maturity)) {
			return httpx.BadRequest("maturity must be proposed, experimental, approved or deprecated")
		}
	}

	pin, exists, err := s.cfg.Store.Pin(ctx, project, key)
	if err != nil {
		return err
	}
	if !exists {
		pin = Pin{ProjectID: project, Key: key, Version: entry.Version, Origin: entry.Origin, SourceDigest: entry.SourceDigest}
	}
	enabling := req.Enabled != nil && *req.Enabled && !pin.Enabled
	if req.Enabled != nil {
		pin.Enabled = *req.Enabled
	}
	if req.Version != nil {
		pin.Version = *req.Version
	}
	if req.Enabled != nil || req.Version != nil {
		if err := s.cfg.Store.SavePin(ctx, pin); err != nil {
			return err
		}
	}
	if req.Maturity != nil {
		if err := s.cfg.Store.SetMaturity(ctx, key, *req.Maturity); err != nil {
			if errors.Is(err, ErrNotFound) {
				return httpx.NotFound("skill not found")
			}
			return err
		}
		entry.Maturity = *req.Maturity
	}

	out := projectSkill(entry, pin)
	if enabling {
		if out.ApprovalID, err = s.recordCostlyApproval(r, project, claims, entry, pin); err != nil {
			return err
		}
	}
	action := patchAction(req)
	extra := map[string]any{"version": pin.Version, "enabled": pin.Enabled}
	if req.Maturity != nil {
		extra["maturity"] = *req.Maturity
	}
	if err := s.publishChanged(ctx, project, key, action, extra); err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, out)
}

func patchAction(req patchRequest) string {
	switch {
	case req.Maturity != nil && *req.Maturity == string(common.MaturityDeprecated):
		return ActionDeprecate
	case req.Maturity != nil:
		return ActionMaturity
	case req.Enabled != nil && *req.Enabled:
		return ActionEnable
	case req.Enabled != nil:
		return ActionDisable
	default:
		return ActionPin
	}
}

var costRank = map[common.CostClass]int{common.CostClassLow: 1, common.CostClassMedium: 2, common.CostClassHigh: 3}

// recordCostlyApproval records a costly_skill approval when a costClass high
// skill is enabled while skills.costCeiling is below high. An unset ceiling
// counts as medium. It returns the approval id, or "" when none is needed.
func (s *Service) recordCostlyApproval(r *http.Request, project string, claims common.Claims, e CatalogEntry, p Pin) (string, error) {
	if s.cfg.Approvals == nil || costRank[e.CostClass] < costRank[common.CostClassHigh] {
		return "", nil
	}
	ceiling := common.CostClassMedium
	if s.cfg.Config != nil {
		cfg, _, err := s.cfg.Config.Effective(r.Context(), project)
		switch {
		case err == nil && cfg.Skills != nil && cfg.Skills.CostCeiling != "":
			ceiling = cfg.Skills.CostCeiling
		case err != nil && !errors.Is(err, ports.ErrNotFound):
			logFrom(r.Context()).Warn().Err(err).Msg("skills_cost_ceiling_unreadable")
		}
	}
	if costRank[ceiling] >= costRank[common.CostClassHigh] {
		return "", nil
	}
	payload, err := json.Marshal(map[string]string{"skillKey": e.Key, "version": p.Version, "costClass": string(e.CostClass)})
	if err != nil {
		return "", err
	}
	ap, err := s.cfg.Approvals.Request(r.Context(), common.ApprovalRequest{
		ProjectID: project, Kind: common.ApprovalKindCostlySkill, Subject: e.Key, Payload: payload, RequestedBy: claims.Subject,
	})
	if err != nil {
		return "", err
	}
	return ap.ID, nil
}
