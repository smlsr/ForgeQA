package datasets

import (
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Audit actions written by this area.
const (
	// ActionVerifierApproved is the audit action of an approval.
	ActionVerifierApproved = "verifier.approved"
	// ActionVerifierDeleted is the audit action of a delete.
	ActionVerifierDeleted = "verifier.deleted"
)

// verifierView is the wire form of one registered verifier.
type verifierView struct {
	ID          string                  `json:"id"`
	Name        string                  `json:"name"`
	Path        string                  `json:"path"`
	Manifest    common.VerifierManifest `json:"manifest"`
	Fingerprint string                  `json:"fingerprint"`
	Approved    bool                    `json:"approved"`
}

func verifierViewOf(rec VerifierRecord) verifierView {
	rec.Manifest.Approved = rec.Approved
	return verifierView{ID: rec.ID, Name: rec.Name, Path: rec.Path, Manifest: rec.Manifest, Fingerprint: rec.Fingerprint, Approved: rec.Approved}
}

type registerVerifierRequest struct {
	Path string `json:"path"`
	Ref  string `json:"ref"`
}

// listVerifiers answers GET /v1/verifiers, ordered by name.
func (a *api) listVerifiers(w http.ResponseWriter, r *http.Request) error {
	_, project, err := a.caller(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	after := ""
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return httpx.BadRequest("cursor is not valid")
		}
		after = string(raw)
	}
	recs, err := a.Verifiers.List(r.Context(), project)
	if err != nil {
		return mapError(err)
	}
	items := make([]verifierView, 0, min(limit, len(recs)))
	next := ""
	for _, rec := range recs {
		if cursor != "" && rec.Name <= after {
			continue
		}
		if len(items) == limit {
			next = base64.RawURLEncoding.EncodeToString([]byte(items[limit-1].Name))
			break
		}
		items = append(items, verifierViewOf(rec))
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

// registerVerifier answers POST /v1/verifiers {path}: it reads
// tests/tools/<name>/verifier.json and its folder from the repository, checks
// the manifest against schemas/verifier-manifest.json and stores it with the
// folder fingerprint. A new or changed verifier is unapproved; registering the
// same folder again keeps its approval.
func (a *api) registerVerifier(w http.ResponseWriter, r *http.Request) error {
	_, project, err := a.caller(r)
	if err != nil {
		return err
	}
	var req registerVerifierRequest
	if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	dir, name, err := folderOf(req.Path)
	if err != nil {
		return err
	}
	ref := req.Ref
	if ref == "" {
		ref = a.Ref
	}
	raw, err := a.Scm.GetFile(r.Context(), ref, req.Path)
	if errors.Is(err, ports.ErrNotFound) {
		return unprocessable(CodeManifestNotFound, "no verifier manifest at "+req.Path)
	}
	if err != nil {
		return mapError(err)
	}
	cm, err := readManifest(raw, name)
	if err != nil {
		return err
	}
	fp, err := a.fingerprintOf(r.Context(), ref, dir, raw, cm)
	if err != nil {
		return mapError(err)
	}
	cm.Fingerprint = fp
	rec, err := a.Verifiers.Upsert(r.Context(), VerifierRecord{
		ProjectID: project, Name: name, Path: req.Path, Manifest: cm, Fingerprint: fp,
	})
	if err != nil {
		return mapError(err)
	}
	l := log.FromCtx(r.Context())
	l.Info().Str("verifier", name).Bool("approved", rec.Approved).Msg("verifier_registered")
	return httpx.WriteJSON(w, http.StatusCreated, verifierViewOf(rec))
}

// approveVerifier answers POST /v1/verifiers/{id}/approve. It writes an audit
// row the first time; approving an approved verifier is a 200 with no new row.
func (a *api) approveVerifier(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := a.caller(r)
	if err != nil {
		return err
	}
	rec, err := a.Verifiers.Get(r.Context(), project, chi.URLParam(r, "id"))
	if err != nil {
		return mapError(err)
	}
	if !rec.Approved {
		if rec, err = a.Verifiers.Approve(r.Context(), project, rec.ID); err != nil {
			return mapError(err)
		}
		a.audit(r, claims, project, ActionVerifierApproved, rec)
	}
	return httpx.WriteJSON(w, http.StatusOK, verifierViewOf(rec))
}

// deleteVerifier answers DELETE /v1/verifiers/{id}: 204, or 409 while a run
// case references the verifier.
func (a *api) deleteVerifier(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := a.caller(r)
	if err != nil {
		return err
	}
	rec, err := a.Verifiers.Get(r.Context(), project, chi.URLParam(r, "id"))
	if err != nil {
		return mapError(err)
	}
	if a.Cases != nil {
		used, err := a.Cases.VerifierInUse(r.Context(), project, rec)
		if err != nil {
			return err
		}
		if used {
			return httpx.Conflict("verifier " + rec.Name + " is referenced by run cases")
		}
	}
	if err := a.Verifiers.Delete(r.Context(), project, rec.ID); err != nil {
		return mapError(err)
	}
	a.audit(r, claims, project, ActionVerifierDeleted, rec)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// audit records one audit row. A failing auditor is logged: the change it
// describes has already happened.
func (a *api) audit(r *http.Request, claims common.Claims, project, action string, rec VerifierRecord) {
	if a.Audit == nil {
		return
	}
	err := a.Audit.Record(r.Context(), auth.AuditEvent{
		TenantID: claims.TenantID, SubTenantID: claims.SubTenantID, ProjectID: project, Actor: claims.Subject, Action: action,
		Payload: map[string]any{"verifierId": rec.ID, "name": rec.Name, "fingerprint": rec.Fingerprint},
	})
	if err != nil {
		l := log.FromCtx(r.Context())
		l.Error().Err(err).Str("action", action).Msg("audit_record_failed")
	}
}
