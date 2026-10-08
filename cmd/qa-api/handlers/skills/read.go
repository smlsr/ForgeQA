package skills

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

// catalog answers GET /v1/skills/catalog: every qa_skills row visible to the
// caller, one item per key and version.
func (s *Service) catalog(w http.ResponseWriter, r *http.Request) error {
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	rows, err := s.Store.CatalogRows(r.Context(), auth.ProjectFrom(r.Context()), "")
	if err != nil {
		return err
	}
	page, next, err := paginate(rows, func(e CatalogEntry) string { return e.Key + "@" + e.Version }, limit, cursor)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(page, next))
}

// list answers GET /v1/skills: the catalog rows the project has pinned, at the
// pinned version, with the enabled flag.
func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	projectID, err := s.project(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	pins, err := s.Store.Pins(r.Context(), projectID)
	if err != nil {
		return err
	}
	rows, err := s.Store.CatalogRows(r.Context(), projectID, "")
	if err != nil {
		return err
	}
	items := make([]ProjectSkill, 0, len(pins))
	for _, p := range pins {
		if row, ok := findVersion(rows, p.Key, p.Version); ok {
			items = append(items, projectSkill(p, row))
		}
	}
	page, next, err := paginate(items, func(p ProjectSkill) string { return p.SkillKey }, limit, cursor)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(page, next))
}

func findVersion(rows []CatalogEntry, key, version string) (CatalogEntry, bool) {
	for _, e := range rows {
		if e.Key == key && e.Version == version {
			return e, true
		}
	}
	return CatalogEntry{}, false
}

func projectSkill(p Pin, row CatalogEntry) ProjectSkill {
	return ProjectSkill{
		SkillKey: p.Key, Version: p.Version, Enabled: p.Enabled, Origin: p.Origin,
		Maturity: row.Maturity, Title: row.Title,
	}
}

type manifestBody struct {
	Key       string `json:"key"`
	Version   string `json:"version"`
	SkillYAML string `json:"skillYaml"`
	SkillMD   string `json:"skillMd"`
}

// manifest answers GET /v1/skills/{skillKey}/manifest with the text of
// skill.yaml and SKILL.md at the version the project pins, or the latest
// version, or ?version=.
func (s *Service) manifest(w http.ResponseWriter, r *http.Request) error {
	row, err := s.resolveRow(r, chi.URLParam(r, "skillKey"), r.URL.Query().Get("version"))
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, manifestBody{Key: row.Key, Version: row.Version, SkillYAML: row.SkillYAML, SkillMD: row.SkillMD})
}

// resolveRow finds the catalog row a request means: the explicit version, else
// the project's pin, else the latest. An unknown key or version is a 404.
func (s *Service) resolveRow(r *http.Request, key, version string) (CatalogEntry, error) {
	projectID := auth.ProjectFrom(r.Context())
	rows, err := s.Store.CatalogRows(r.Context(), projectID, key)
	if err != nil {
		return CatalogEntry{}, err
	}
	if len(rows) == 0 {
		return CatalogEntry{}, httpx.NotFound("skill not found")
	}
	if version == "" && projectID != "" {
		pins, err := s.Store.Pins(r.Context(), projectID)
		if err != nil {
			return CatalogEntry{}, err
		}
		for _, p := range pins {
			if p.Key == key {
				version = p.Version
			}
		}
	}
	if version == "" {
		row, _ := latest(rows)
		return row, nil
	}
	row, ok := findVersion(rows, key, version)
	if !ok {
		return CatalogEntry{}, httpx.NotFound("skill version not found")
	}
	return row, nil
}
