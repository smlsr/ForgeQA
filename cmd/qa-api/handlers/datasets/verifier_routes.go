package datasets

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"sort"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Audit actions written by the verifier routes.
const (
	// ActionVerifierApproved is the audit action of an approval.
	ActionVerifierApproved = "verifier.approved"
	// ActionVerifierDeleted is the audit action of a deletion.
	ActionVerifierDeleted = "verifier.deleted"
)

// Error codes of the verifier routes.
const (
	// CodeInvalidManifest answers a path or manifest that cannot be registered.
	CodeInvalidManifest = "invalid_manifest"
	// CodeRepoUnavailable answers a project that has no repository connector.
	CodeRepoUnavailable = "repo_unavailable"
)

// verifierView is one registered verifier on the wire.
type verifierView struct {
	ID          string                  `json:"id"`
	Name        string                  `json:"name"`
	Path        string                  `json:"path"`
	Manifest    common.VerifierManifest `json:"manifest"`
	Fingerprint string                  `json:"fingerprint"`
	Approved    bool                    `json:"approved"`
}

func verifierViewOf(v Verifier) verifierView {
	m := v.Manifest
	m.Fingerprint = v.Fingerprint
	m.Approved = v.Approved
	return verifierView{ID: v.ID, Name: v.Name, Path: v.Path, Manifest: m, Fingerprint: v.Fingerprint, Approved: v.Approved}
}

type registerVerifierRequest struct {
	Path string `json:"path"`
}

type approveVerifierRequest struct {
	Fingerprint string `json:"fingerprint"`
}

// registerVerifier is POST /v1/verifiers {path}. Registering a verifier again
// updates its row; the approval survives only when the folder is unchanged.
func (h *handlers) registerVerifier(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		s, err := requestScope(r)
		if err != nil {
			return err
		}
		var body registerVerifierRequest
		if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
			return err
		}
		if h.cfg.Repo == nil {
			return repoUnavailable(w)
		}
		scm, ref, err := h.cfg.Repo(r.Context(), s.projectID)
		if err != nil || scm == nil {
			return repoUnavailable(w)
		}
		manifest, err := readVerifier(r.Context(), scm, ref, body.Path)
		switch {
		case errors.Is(err, errInvalidManifest):
			httpx.WriteError(w, http.StatusUnprocessableEntity, CodeInvalidManifest, err.Error())
			return nil
		case errors.Is(err, ports.ErrNotFound):
			return httpx.NotFound("verifier manifest not found at " + body.Path)
		case err != nil:
			return err
		}
		stored, err := h.cfg.Verifiers.Upsert(r.Context(), Verifier{
			ProjectID: s.projectID, Name: manifest.Name, Path: body.Path, Manifest: manifest, Fingerprint: manifest.Fingerprint,
		})
		if err != nil {
			return err
		}
		return reply(w, http.StatusCreated, verifierViewOf(stored))
	})(w, r)
}

func repoUnavailable(w http.ResponseWriter) error {
	httpx.WriteError(w, http.StatusUnprocessableEntity, CodeRepoUnavailable, "the project has no repository connector to read the verifier from")
	return nil
}

// listVerifiers is GET /v1/verifiers, ordered by name; the cursor is the last name.
func (h *handlers) listVerifiers(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		s, err := requestScope(r)
		if err != nil {
			return err
		}
		limit, cursor, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		rows, err := h.cfg.Verifiers.List(r.Context(), s.projectID)
		if err != nil {
			return err
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
		start := sort.Search(len(rows), func(i int) bool { return cursor == "" || rows[i].Name > cursor })
		end := min(start+limit, len(rows))
		items := make([]verifierView, 0, end-start)
		for _, v := range rows[start:end] {
			items = append(items, verifierViewOf(v))
		}
		next := ""
		if end < len(rows) {
			next = rows[end-1].Name
		}
		return reply(w, http.StatusOK, httpx.PageResponse(items, next))
	})(w, r)
}

// approveVerifier is POST /v1/verifiers/{id}/approve. The body is optional:
// {"fingerprint": "..."} names the folder the approver reviewed, and a
// verifier registered with a different fingerprint is refused with 409.
func (h *handlers) approveVerifier(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		s, err := requestScope(r)
		if err != nil {
			return err
		}
		var body approveVerifierRequest
		raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
		if err != nil {
			return httpx.BadRequest("request body could not be read")
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			r.Body = io.NopCloser(bytes.NewReader(raw))
			if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
				return err
			}
		}
		v, err := h.verifier(r, s)
		if err != nil {
			return err
		}
		if body.Fingerprint != "" && body.Fingerprint != v.Fingerprint {
			return httpx.Conflict("the verifier changed since it was reviewed; register it again and review the new fingerprint")
		}
		v, err = h.cfg.Verifiers.Approve(r.Context(), s.projectID, v.ID)
		if err != nil {
			return notFoundAs(err, "verifier not found")
		}
		h.audit(r, s, ActionVerifierApproved, v)
		return reply(w, http.StatusOK, verifierViewOf(v))
	})(w, r)
}

// deleteVerifier is DELETE /v1/verifiers/{id}: 204, or 409 while a run case
// references the verifier.
func (h *handlers) deleteVerifier(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		s, err := requestScope(r)
		if err != nil {
			return err
		}
		v, err := h.verifier(r, s)
		if err != nil {
			return err
		}
		used, err := h.cfg.Usage.Referenced(r.Context(), s.projectID, v.ID)
		if err != nil {
			return err
		}
		if used {
			return httpx.Conflict("the verifier is referenced by run cases and cannot be deleted")
		}
		if err := h.cfg.Verifiers.Delete(r.Context(), s.projectID, v.ID); err != nil {
			return notFoundAs(err, "verifier not found")
		}
		h.audit(r, s, ActionVerifierDeleted, v)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})(w, r)
}

// verifier loads the verifier named by {id} in the caller's project.
func (h *handlers) verifier(r *http.Request, s scope) (Verifier, error) {
	v, err := h.cfg.Verifiers.Get(r.Context(), s.projectID, chi.URLParam(r, "id"))
	if err != nil {
		return Verifier{}, notFoundAs(err, "verifier not found")
	}
	return v, nil
}

func notFoundAs(err error, msg string) error {
	if errors.Is(err, ports.ErrNotFound) {
		return httpx.NotFound(msg)
	}
	return err
}

// audit records what a person did to a verifier. A failure is logged and does
// not undo the change.
func (h *handlers) audit(r *http.Request, s scope, action string, v Verifier) {
	if h.cfg.Auditor == nil {
		return
	}
	claims, _ := auth.ClaimsFrom(r.Context())
	err := h.cfg.Auditor.Record(r.Context(), auth.AuditEvent{
		TenantID:    s.tenantID,
		SubTenantID: claims.SubTenantID,
		ProjectID:   s.projectID,
		Actor:       claims.Subject,
		Action:      action,
		Payload:     map[string]any{"verifierId": v.ID, "name": v.Name, "fingerprint": v.Fingerprint},
	})
	if err != nil {
		l := log.FromCtx(r.Context())
		l.Error().Err(err).Str("action", action).Msg("verifier_audit_failed")
	}
}
