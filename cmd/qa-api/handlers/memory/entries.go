package memory

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	libmemory "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	maxEntryBody   = 64 << 10
	maxImportBytes = 1 << 20
)

// listEntries answers GET /v1/memory/entries?section=&status=&limit=&cursor=.
// Entries come oldest id first; the cursor is the id of the last entry of the
// previous page.
func (h *handler) listEntries(w http.ResponseWriter, r *http.Request) error {
	_, project, err := h.caller(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	var section common.MemorySection
	if raw := q.Get("section"); raw != "" {
		if section = common.MemorySection(raw); !section.Valid() {
			return httpx.BadRequest("section is not a memory section")
		}
	}
	var status common.MemoryStatus
	if raw := q.Get("status"); raw != "" {
		if status = common.MemoryStatus(raw); !status.Valid() {
			return httpx.BadRequest("status must be active, proposed, stale or retired")
		}
	}
	all, err := h.Entries.List(r.Context(), project)
	if err != nil {
		return err
	}
	items := make([]common.MemoryEntry, 0, limit)
	next := ""
	for _, e := range all {
		if cursor != "" && e.ID <= cursor {
			continue
		}
		if (section != "" && e.Section != section) || (status != "" && e.Status != status) {
			continue
		}
		if len(items) == limit {
			next = items[len(items)-1].ID
			break
		}
		items = append(items, e)
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

type entryBody struct {
	Section *string `json:"section"`
	Body    *string `json:"body"`
}

func parseSection(raw string) (common.MemorySection, error) {
	s := common.MemorySection(raw)
	if !s.Valid() {
		return "", httpx.Unprocessable("section is not a memory section")
	}
	return s, nil
}

// createEntry answers POST /v1/memory/entries: a person's fact, active at
// confidence 1.0. A qa caller may only write memory.qaEditableSections.
func (h *handler) createEntry(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := h.caller(r)
	if err != nil {
		return err
	}
	var in entryBody
	if err := httpx.DecodeJSON(r, &in, maxEntryBody, httpx.Strict()); err != nil {
		return err
	}
	if in.Section == nil || in.Body == nil || strings.TrimSpace(*in.Body) == "" {
		return httpx.Unprocessable("section and body are required")
	}
	section, err := parseSection(*in.Section)
	if err != nil {
		return err
	}
	if err := h.allowSection(r.Context(), claims, project, section); err != nil {
		return err
	}
	entry, err := h.Memory.Add(r.Context(), project, section, *in.Body, claims.Subject)
	if err != nil {
		return apiError(err)
	}
	return httpx.WriteJSON(w, http.StatusCreated, entry)
}

// entryOf loads the entry named by the path and refuses one that belongs to
// another project with the same 404 an unknown id gets.
func (h *handler) entryOf(r *http.Request, project string) (common.MemoryEntry, error) {
	entry, err := h.Entries.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return entry, httpx.NotFound("memory entry not found")
		}
		return entry, err
	}
	if entry.ProjectID != project {
		return entry, httpx.NotFound("memory entry not found")
	}
	return entry, nil
}

// updateEntry answers PUT /v1/memory/entries/{id}: edits body and/or section
// and bumps the version. Status and confidence stay as they are, and a retired
// entry cannot be edited.
func (h *handler) updateEntry(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := h.caller(r)
	if err != nil {
		return err
	}
	var in entryBody
	if err := httpx.DecodeJSON(r, &in, maxEntryBody, httpx.Strict()); err != nil {
		return err
	}
	if in.Section == nil && in.Body == nil {
		return httpx.Unprocessable("body or section is required")
	}
	entry, err := h.entryOf(r, project)
	if err != nil {
		return err
	}
	if entry.Status == common.MemoryStatusRetired {
		return httpx.Conflict("a retired entry cannot be edited")
	}
	if err := h.allowSection(r.Context(), claims, project, entry.Section); err != nil {
		return err
	}
	if in.Section != nil {
		section, err := parseSection(*in.Section)
		if err != nil {
			return err
		}
		if err := h.allowSection(r.Context(), claims, project, section); err != nil {
			return err
		}
		entry.Section = section
	}
	if in.Body != nil {
		if strings.TrimSpace(*in.Body) == "" {
			return httpx.Unprocessable("body must not be empty")
		}
		entry.Body = strings.TrimSpace(*in.Body)
	}
	entry.Version++
	stamp := common.NewTimestamp(h.Clock.Now().UTC())
	entry.UpdatedAt = &stamp
	if err := h.Entries.Save(r.Context(), entry); err != nil {
		return err
	}
	h.Memory.Invalidate(project)
	return httpx.WriteJSON(w, http.StatusOK, entry)
}

// retireEntry answers DELETE /v1/memory/entries/{id}: a soft delete. The entry
// is retired, never removed, and retiring it twice is not an error.
func (h *handler) retireEntry(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := h.caller(r)
	if err != nil {
		return err
	}
	entry, err := h.entryOf(r, project)
	if err != nil {
		return err
	}
	if err := h.allowSection(r.Context(), claims, project, entry.Section); err != nil {
		return err
	}
	if _, err := h.Memory.Retire(r.Context(), entry.ID, claims.Subject); err != nil {
		return apiError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

const (
	decisionConfirm = "confirm"
	decisionReject  = "reject"
)

// decideEntry answers POST /v1/memory/entries/{id}/confirm {decision}.
// confirm activates a proposed (or stale) entry at confidence 1.0; reject
// retires a proposed one. The engine publishes com.forgeqa.memory.confirmed.
func (h *handler) decideEntry(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := h.caller(r)
	if err != nil {
		return err
	}
	var in struct {
		Decision string `json:"decision"`
	}
	if err := httpx.DecodeJSON(r, &in, 1<<10, httpx.Strict()); err != nil {
		return err
	}
	if in.Decision != decisionConfirm && in.Decision != decisionReject {
		return httpx.Unprocessable("decision must be confirm or reject")
	}
	entry, err := h.entryOf(r, project)
	if err != nil {
		return err
	}
	var out common.MemoryEntry
	switch in.Decision {
	case decisionConfirm:
		if entry.Status == common.MemoryStatusRetired {
			return httpx.Conflict("a retired entry cannot be confirmed; add the fact again")
		}
		out, err = h.Memory.Confirm(r.Context(), entry.ID, claims.Subject)
	default:
		if entry.Status != common.MemoryStatusProposed {
			return httpx.Conflict("only a proposed entry can be rejected; retire an accepted one")
		}
		out, err = h.Memory.Reject(r.Context(), entry.ID, claims.Subject)
	}
	if err != nil {
		return apiError(err)
	}
	return httpx.WriteJSON(w, http.StatusOK, out)
}

// render answers GET /v1/memory/render with the active entries as MEMORY.md.
func (h *handler) render(w http.ResponseWriter, r *http.Request) error {
	_, project, err := h.caller(r)
	if err != nil {
		return err
	}
	md, err := h.Memory.Render(r.Context(), project)
	if err != nil {
		return apiError(err)
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, md)
	return nil
}

type importResponse struct {
	Proposals []common.MemoryEntry `json:"proposals"`
	Unchanged int                  `json:"unchanged"`
	Warnings  []string             `json:"warnings"`
}

func importBody(res libmemory.ImportResult) importResponse {
	out := importResponse{Proposals: res.Proposals, Unchanged: res.Unchanged, Warnings: res.Warnings}
	if out.Proposals == nil {
		out.Proposals = []common.MemoryEntry{}
	}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	return out
}

// importMemory answers POST /v1/memory/import. The body is a MEMORY.md
// (text/markdown); every bullet under a recognised section becomes a proposal
// and what could not be read comes back in warnings.
func (h *handler) importMemory(w http.ResponseWriter, r *http.Request) error {
	_, project, err := h.caller(r)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxImportBytes+1))
	if err != nil {
		return httpx.BadRequest("request body could not be read")
	}
	if len(raw) > maxImportBytes {
		return httpx.E(httpx.CodePayloadTooLarge, "request body is too large")
	}
	if strings.TrimSpace(string(raw)) == "" {
		return httpx.BadRequest("request body is required")
	}
	res, err := h.Memory.Import(r.Context(), project, string(raw), "upload")
	if err != nil {
		return apiError(err)
	}
	l := log.FromCtx(r.Context())
	l.Info().Str("module", "memory").Int("proposed", len(res.Proposals)).Int("unchanged", res.Unchanged).Int("warnings", len(res.Warnings)).Msg("memory_imported")
	return httpx.WriteJSON(w, http.StatusAccepted, importBody(res))
}

// syncMemory answers POST /v1/memory/sync {direction}: pull imports the
// repository's MEMORY.md as proposals, push opens or updates the pull request
// that carries the rendered file. memory.sync decides which is allowed; a
// project that does not allow it gets 409.
func (h *handler) syncMemory(w http.ResponseWriter, r *http.Request) error {
	_, project, err := h.caller(r)
	if err != nil {
		return err
	}
	var in struct {
		Direction string `json:"direction"`
	}
	if err := httpx.DecodeJSON(r, &in, 1<<10, httpx.Strict()); err != nil {
		return err
	}
	switch in.Direction {
	case "pull":
		res, err := h.Memory.SyncFromRepo(r.Context(), project, "")
		if err != nil {
			return syncError(err)
		}
		return httpx.WriteJSON(w, http.StatusAccepted, struct {
			Direction string `json:"direction"`
			importResponse
		}{"pull", importBody(res)})
	case "push":
		pr, err := h.Memory.PushToRepo(r.Context(), project, "")
		if errors.Is(err, libmemory.ErrUpToDate) {
			return httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"direction": "push", "upToDate": true})
		}
		if err != nil {
			return syncError(err)
		}
		return httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"direction": "push", "upToDate": false, "pullRequest": pr})
	}
	return httpx.Unprocessable("direction must be push or pull")
}

func syncError(err error) error {
	switch {
	case errors.Is(err, libmemory.ErrSyncOff):
		return httpx.Conflict("memory.sync does not allow this direction for the project")
	case errors.Is(err, libmemory.ErrNoRepo):
		return httpx.Conflict("the project has no repository connected")
	case errors.Is(err, libmemory.ErrOutsideFile):
		return httpx.Conflict(fmt.Sprintf("the sync branch changes files other than %s", libmemory.RepoMemoryPath))
	}
	return apiError(err)
}
