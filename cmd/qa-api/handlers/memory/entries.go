package memory

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	memlib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
)

type addRequest struct {
	Section string `json:"section"`
	Body    string `json:"body"`
}

type updateRequest struct {
	Section *string `json:"section"`
	Body    *string `json:"body"`
}

type decisionRequest struct {
	Decision string `json:"decision"`
}

type importResponse struct {
	Proposals []common.MemoryEntry `json:"proposals"`
	Unchanged int                  `json:"unchanged"`
	Warnings  []string             `json:"warnings"`
}

type syncRequest struct {
	Direction string `json:"direction"`
}

// listEntries answers GET /v1/memory/entries?section=&status=&limit=&cursor=.
// Entries come oldest id first; the cursor is the id of the last entry of the
// previous page.
func (a *api) listEntries(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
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
		if section, err = common.ParseMemorySection(raw); err != nil {
			return httpx.BadRequest("unknown section")
		}
	}
	var status common.MemoryStatus
	if raw := q.Get("status"); raw != "" {
		if status, err = common.ParseMemoryStatus(raw); err != nil {
			return httpx.BadRequest("unknown status")
		}
	}
	all, err := a.cfg.Entries.List(r.Context(), c.project)
	if err != nil {
		return mapErr(err)
	}
	var items []common.MemoryEntry
	next := ""
	for _, e := range all {
		if (cursor != "" && e.ID <= cursor) || (section != "" && e.Section != section) || (status != "" && e.Status != status) {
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

// addEntry answers POST /v1/memory/entries: a person adds an active entry with
// confidence 1.0. A caller who only holds qa may add to the editable sections.
func (a *api) addEntry(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	var in addRequest
	if err := httpx.DecodeJSON(r, &in, maxJSONBytes, httpx.Strict()); err != nil {
		return err
	}
	section := common.MemorySection(in.Section)
	if !validSection(section) {
		return apiError(http.StatusUnprocessableEntity, codeBadSection, "section is not a memory section")
	}
	if strings.TrimSpace(in.Body) == "" {
		return httpx.Unprocessable("body is required")
	}
	if !a.mayWrite(c, section) {
		return restricted(section)
	}
	entry, err := a.cfg.Entries.Add(r.Context(), c.project, section, in.Body, c.claims.Subject)
	if err != nil {
		return mapErr(err)
	}
	return httpx.WriteJSON(w, http.StatusCreated, entry)
}

// updateEntry answers PUT /v1/memory/entries/{id}: change body, section or
// both; the version rises by one.
func (a *api) updateEntry(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	var in updateRequest
	if err := httpx.DecodeJSON(r, &in, maxJSONBytes, httpx.Strict()); err != nil {
		return err
	}
	if in.Section == nil && in.Body == nil {
		return httpx.Unprocessable("section or body is required")
	}
	if in.Section != nil && !validSection(common.MemorySection(*in.Section)) {
		return apiError(http.StatusUnprocessableEntity, codeBadSection, "section is not a memory section")
	}
	if in.Body != nil && strings.TrimSpace(*in.Body) == "" {
		return httpx.Unprocessable("body must not be empty")
	}
	cur, err := a.entry(r, c)
	if err != nil {
		return err
	}
	if !a.mayWrite(c, cur.Section) {
		return restricted(cur.Section)
	}
	section := cur.Section
	if in.Section != nil {
		section = common.MemorySection(*in.Section)
		if !a.mayWrite(c, section) {
			return restricted(section)
		}
	}
	body := cur.Body
	if in.Body != nil {
		body = *in.Body
	}
	entry, err := a.cfg.Entries.Update(r.Context(), c.project, cur.ID, section, body)
	if err != nil {
		return mapErr(err)
	}
	return httpx.WriteJSON(w, http.StatusOK, entry)
}

// retireEntry answers DELETE /v1/memory/entries/{id}: the entry is retired,
// not removed, and the call can be repeated.
func (a *api) retireEntry(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	cur, err := a.entry(r, c)
	if err != nil {
		return err
	}
	if !a.mayWrite(c, cur.Section) {
		return restricted(cur.Section)
	}
	if _, err := a.cfg.Entries.Retire(r.Context(), cur.ID, c.claims.Subject); err != nil {
		return mapErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// decideEntry answers POST /v1/memory/entries/{id}/confirm {decision}: confirm
// makes a proposed or stale entry active with confidence 1.0; reject retires a
// proposed one. Both publish com.forgeqa.memory.confirmed through the engine.
func (a *api) decideEntry(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	if !c.decider() {
		return httpx.Forbidden("your role may not confirm or reject memory entries")
	}
	var in decisionRequest
	if err := httpx.DecodeJSON(r, &in, maxJSONBytes, httpx.Strict()); err != nil {
		return err
	}
	if in.Decision != "confirm" && in.Decision != "reject" {
		return apiError(http.StatusUnprocessableEntity, codeBadDecision, "decision must be confirm or reject")
	}
	cur, err := a.entry(r, c)
	if err != nil {
		return err
	}
	var entry common.MemoryEntry
	switch {
	case in.Decision == "confirm" && cur.Status == common.MemoryStatusRetired:
		return apiError(http.StatusConflict, codeRetired, "a retired entry cannot be confirmed")
	case in.Decision == "confirm":
		entry, err = a.cfg.Entries.Confirm(r.Context(), cur.ID, c.claims.Subject)
	case cur.Status != common.MemoryStatusProposed:
		return apiError(http.StatusConflict, codeNotProposed, "only a proposed entry can be rejected")
	default:
		entry, err = a.cfg.Entries.Reject(r.Context(), cur.ID, c.claims.Subject)
	}
	if err != nil {
		return mapErr(err)
	}
	return httpx.WriteJSON(w, http.StatusOK, entry)
}

// render answers GET /v1/memory/render with the active entries as MEMORY.md,
// sections in the fixed order of the memory spec.
func (a *api) render(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	md, err := a.cfg.Entries.Render(r.Context(), c.project)
	if err != nil {
		return mapErr(err)
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, md)
	return nil
}

// importMarkdown answers POST /v1/memory/import: the text/markdown body is
// parsed and every bullet under a recognised section becomes a proposal.
// Headings that are not memory sections come back in warnings.
func (a *api) importMarkdown(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	if !c.decider() {
		return httpx.Forbidden("your role may not import memory")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxMarkdownBytes+1))
	if err != nil {
		return httpx.BadRequest("request body could not be read")
	}
	if len(raw) > maxMarkdownBytes {
		return httpx.E(httpx.CodePayloadTooLarge, "request body is too large")
	}
	if strings.TrimSpace(string(raw)) == "" {
		return httpx.BadRequest("request body is required")
	}
	res, err := a.cfg.Entries.Import(r.Context(), c.project, string(raw))
	if err != nil {
		return mapErr(err)
	}
	out := importResponse{Proposals: res.Proposals, Unchanged: res.Unchanged, Warnings: res.Warnings}
	if out.Proposals == nil {
		out.Proposals = []common.MemoryEntry{}
	}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	return httpx.WriteJSON(w, http.StatusAccepted, out)
}

// sync answers POST /v1/memory/sync {direction: push|pull}: pull imports the
// repository's MEMORY.md as proposals, push opens the pull request that
// updates it. A project whose memory.sync does not allow it gets 409.
func (a *api) sync(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	if !c.decider() {
		return httpx.Forbidden("your role may not sync memory")
	}
	var in syncRequest
	if err := httpx.DecodeJSON(r, &in, maxJSONBytes, httpx.Strict()); err != nil {
		return err
	}
	if in.Direction != "push" && in.Direction != "pull" {
		return httpx.Unprocessable("direction must be push or pull")
	}
	res, err := a.cfg.Entries.Sync(r.Context(), c.project, in.Direction)
	switch {
	case errors.Is(err, memlib.ErrSyncOff):
		return apiError(http.StatusConflict, codeSyncOff, "memory.sync of this project does not allow "+in.Direction)
	case errors.Is(err, memlib.ErrNoRepo):
		return apiError(http.StatusConflict, codeNoRepo, "the project has no repository connector for memory sync")
	case err != nil:
		return mapErr(err)
	}
	return httpx.WriteJSON(w, http.StatusAccepted, res)
}

// entry loads the {id} entry and hides one that belongs to another project.
func (a *api) entry(r *http.Request, c caller) (common.MemoryEntry, error) {
	e, err := a.cfg.Entries.Get(r.Context(), c.project, pathID(r))
	if err != nil {
		return common.MemoryEntry{}, mapErr(err)
	}
	return e, nil
}
