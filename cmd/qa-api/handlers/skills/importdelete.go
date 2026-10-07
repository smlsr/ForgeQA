package skills

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type importGit struct {
	GitURL string `json:"gitUrl"`
	Ref    string `json:"ref"`
}

type invalidManifestBody struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Errors  []Violation `json:"errors"`
}

type referencedBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Counts  Refs   `json:"counts"`
}

// importSkill is POST /v1/skills/import. The body is a multipart upload with
// one zip part named "file", or JSON {gitUrl, ref}. The folder is validated
// against schemas/skill.json; a valid one becomes a qa_skills row with
// origin imported and maturity proposed. Enabling it in a project is a PATCH.
func (s *Service) importSkill(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	project, err := s.project(r)
	if err != nil {
		return err
	}
	folder, err := s.readImport(w, r)
	if err != nil {
		return err
	}
	manifest, violations := Validate(folder)
	if len(violations) > 0 {
		return writeBody(w, http.StatusUnprocessableEntity, invalidManifestBody{Code: httpx.CodeUnprocessable, Message: "skill.yaml is not a valid skill manifest", Errors: violations})
	}
	manifest.Maturity = common.MaturityProposed
	digest := folder.Digest()

	existing, found, err := s.cfg.Store.Skill(ctx, manifest.Key)
	if err != nil {
		return err
	}
	if found {
		return duplicateError(existing, digest)
	}
	if err := s.storeFiles(r, manifest.Key, digest, folder); err != nil {
		return err
	}
	entry := entryFromManifest(manifest, OriginImported, digest, project)
	if err := s.cfg.Store.InsertSkill(ctx, entry); err != nil {
		if errors.Is(err, ErrDuplicate) {
			return apiError(http.StatusConflict, CodeDuplicate, "a skill with key "+manifest.Key+" already exists")
		}
		return err
	}
	if err := s.publishChanged(ctx, project, entry.Key, ActionImport, map[string]any{"version": entry.Version}); err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusCreated, entry)
}

func duplicateError(existing CatalogEntry, digest string) error {
	if existing.SourceDigest == digest {
		return apiError(http.StatusConflict, CodeDuplicate, "this exact skill folder is already in the catalog")
	}
	return apiError(http.StatusConflict, CodeDuplicate, "a skill with key "+existing.Key+" already exists at version "+existing.Version)
}

func (s *Service) readImport(w http.ResponseWriter, r *http.Request) (Folder, error) {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch mt {
	case "multipart/form-data":
		return readUpload(w, r)
	case "application/json":
		var req importGit
		if err := httpx.DecodeJSON(r, &req, maxJSONBody, httpx.Strict()); err != nil {
			return Folder{}, err
		}
		if s.cfg.Git == nil {
			return Folder{}, apiError(http.StatusNotImplemented, "git_import_unavailable", "git import is not configured on this server")
		}
		if _, err := checkGitURL(req.GitURL, req.Ref); err != nil {
			return Folder{}, httpx.BadRequest(err.Error())
		}
		f, err := s.cfg.Git.Fetch(r.Context(), req.GitURL, req.Ref)
		switch {
		case errors.Is(err, errTooLarge):
			return Folder{}, httpx.E(httpx.CodePayloadTooLarge, errTooLarge.Error())
		case errors.Is(err, errUnsafePath):
			return Folder{}, httpx.BadRequest(errUnsafePath.Error())
		case err != nil:
			logFrom(r.Context()).Warn().Err(err).Msg("skill_git_import_failed")
			return Folder{}, apiError(http.StatusBadGateway, "git_fetch_failed", "the repository could not be fetched")
		}
		return f, nil
	}
	return Folder{}, httpx.BadRequest("send multipart/form-data with a zip in the file part, or JSON {gitUrl, ref}")
}

func readUpload(w http.ResponseWriter, r *http.Request) (Folder, error) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxImportBytes+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		return Folder{}, httpx.BadRequest("the multipart body is malformed")
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return Folder{}, httpx.BadRequest("the multipart body has no file part")
		}
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return Folder{}, httpx.E(httpx.CodePayloadTooLarge, errTooLarge.Error())
			}
			return Folder{}, httpx.BadRequest("the multipart body is malformed")
		}
		if part.FormName() != "file" {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, MaxImportBytes+1))
		if err != nil {
			return Folder{}, httpx.BadRequest("the upload could not be read")
		}
		if len(data) > MaxImportBytes {
			return Folder{}, httpx.E(httpx.CodePayloadTooLarge, errTooLarge.Error())
		}
		f, err := ReadZip(data)
		switch {
		case errors.Is(err, errTooLarge):
			return Folder{}, httpx.E(httpx.CodePayloadTooLarge, errTooLarge.Error())
		case err != nil:
			return Folder{}, httpx.BadRequest(err.Error())
		}
		return f, nil
	}
}

func objectPrefix(key, digest string) string { return "skills/" + key + "/" + digest + "/" }

func (s *Service) storeFiles(r *http.Request, key, digest string, f Folder) error {
	if s.cfg.Objects == nil {
		return nil
	}
	for name, data := range f.Files {
		if _, err := s.cfg.Objects.Put(r.Context(), objectPrefix(key, digest)+name, strings.NewReader(string(data)), int64(len(data)), "application/octet-stream"); err != nil {
			return err
		}
	}
	return nil
}

// remove is DELETE /v1/skills/{skillKey}: only imported and learned skills that
// nothing references. A bundled skill is 409 bundled, a referenced one is 409
// referenced with the counts of run cases, test assets and enabled pins.
func (s *Service) remove(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	project, err := s.project(r)
	if err != nil {
		return err
	}
	key := chi.URLParam(r, "skillKey")
	entry, ok, err := s.cfg.Store.Skill(ctx, key)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("skill not found")
	}
	if entry.Origin == OriginBundled {
		return apiError(http.StatusConflict, CodeBundled, "a bundled skill cannot be deleted; deprecate it with PATCH maturity")
	}
	refs, err := s.cfg.Store.References(ctx, key)
	if err != nil {
		return err
	}
	if refs.Total() > 0 {
		return writeBody(w, http.StatusConflict, referencedBody{Code: CodeReferenced, Message: "the skill is still referenced; remove the references first", Counts: refs})
	}
	if err := s.cfg.Store.DeleteSkill(ctx, key); err != nil {
		return err
	}
	s.dropFiles(r, entry)
	if err := s.publishChanged(ctx, project, key, ActionDelete, map[string]any{"version": entry.Version}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// dropFiles removes the stored folder of an imported skill. A failure is
// logged and leaves orphan objects, never a half-deleted skill.
func (s *Service) dropFiles(r *http.Request, e CatalogEntry) {
	if s.cfg.Objects == nil || e.SourceDigest == "" {
		return
	}
	prefix := objectPrefix(e.Key, e.SourceDigest)
	cursor := ""
	for {
		page, err := s.cfg.Objects.List(r.Context(), prefix, cursor)
		if err != nil && !errors.Is(err, ports.ErrNotFound) {
			logFrom(r.Context()).Warn().Err(err).Str("skill_key", e.Key).Msg("skill_files_cleanup_failed")
			return
		}
		for _, o := range page.Items {
			if err := s.cfg.Objects.Delete(r.Context(), o.Key); err != nil {
				logFrom(r.Context()).Warn().Err(err).Str("skill_key", e.Key).Msg("skill_files_cleanup_failed")
				return
			}
		}
		if page.NextCursor == "" {
			return
		}
		cursor = page.NextCursor
	}
}
