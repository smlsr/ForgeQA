package repo

import (
	"net/http"
	"strings"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// CodeOutsideWriteScope is the error code of a proposal that touches a path the
// policy does not allow to be written.
const CodeOutsideWriteScope = "outside_write_scope"

// TrailerForgeTicket is the commit trailer that carries the ticket reference.
const TrailerForgeTicket = "Forge-Ticket"

const (
	maxProposeBody = 8 << 20
	maxTicketRef   = 64
)

// ProposeRequest is the body of POST /v1/repo/propose.
type ProposeRequest struct {
	Paths     []File `json:"paths"`
	Message   string `json:"message"`
	Base      string `json:"base,omitempty"`
	TicketRef string `json:"ticketRef,omitempty"`
}

// ProposeResponse is the body of a 201 from POST /v1/repo/propose.
type ProposeResponse struct {
	PRURL  string `json:"prUrl"`
	PRID   string `json:"prId,omitempty"`
	Branch string `json:"branch"`
	SHA    string `json:"sha,omitempty"`
}

type scopeError struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Path    string   `json:"path"`
	Reasons []string `json:"reasons,omitempty"`
}

func (h *handler) propose(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scope(r)
	if err != nil {
		return err
	}
	var req ProposeRequest
	if err := httpx.DecodeJSON(r, &req, maxProposeBody, httpx.Strict()); err != nil {
		return err
	}
	if err := validateProposal(req); err != nil {
		return err
	}
	denial, err := h.checkScope(r, s, req)
	if err != nil {
		return err
	}
	if denial != nil {
		return httpx.WriteJSON(w, http.StatusUnprocessableEntity, denial)
	}
	if s.repo.Writer == nil {
		return errUnavailable
	}

	base := req.Base
	if base == "" {
		base = s.repo.DefaultBranch
	}
	branch := ProposeBranchPrefix + h.cfg.NewID()
	ctx := r.Context()
	if err := s.repo.Scm.CreateBranch(ctx, branch, base); err != nil {
		return scmError(ctx, "branch", err)
	}
	var trailers map[string]string
	if req.TicketRef != "" {
		trailers = map[string]string{TrailerForgeTicket: req.TicketRef}
	}
	sha, err := s.repo.Writer.Commit(ctx, branch, req.Paths, req.Message, trailers)
	if err != nil {
		return scmError(ctx, "commit", err)
	}
	title, body, _ := strings.Cut(req.Message, "\n")
	pr, err := s.repo.Scm.OpenPR(ctx, branch, base, title, strings.TrimSpace(body))
	if err != nil {
		return scmError(ctx, "pull request", err)
	}
	h.cache.forget(s.project)

	l := log.FromCtx(ctx)
	l.Info().Str("repo", s.repo.Name).Str("branch", branch).Int("files", len(req.Paths)).Msg("repo_proposed")
	return httpx.WriteJSON(w, http.StatusCreated, ProposeResponse{PRURL: pr.URL, PRID: pr.ID, Branch: branch, SHA: sha})
}

// validateProposal checks the shape and the size of a proposal.
func validateProposal(req ProposeRequest) error {
	if len(req.Paths) == 0 {
		return httpx.BadRequest("paths must list at least one file")
	}
	if strings.TrimSpace(req.Message) == "" {
		return httpx.BadRequest("message is required")
	}
	if len(req.TicketRef) > maxTicketRef || strings.ContainsFunc(req.TicketRef, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return httpx.BadRequest("ticketRef must be a single token of at most 64 characters")
	}
	total := 0
	for _, f := range req.Paths {
		total += len(f.Content)
	}
	if total > MaxProposeBytes {
		return httpx.E(httpx.CodePayloadTooLarge, "the proposal is larger than 2 MiB")
	}
	return nil
}

// checkScope asks the policy about every path before anything is written. The
// first path that is not allowed gives the 422 body; a policy that cannot
// answer fails the request, because a write is never allowed by default.
func (h *handler) checkScope(r *http.Request, s scope, req ProposeRequest) (*scopeError, error) {
	seen := map[string]bool{}
	for i, f := range req.Paths {
		if seen[f.Path] {
			return nil, httpx.BadRequest("paths lists " + f.Path + " twice")
		}
		seen[f.Path] = true
		clean, err := cleanPath(f.Path)
		if err != nil || clean == "" || clean != f.Path {
			return outside(f.Path, "path is not a clean relative file path"), nil
		}
		if s.repo.Policy == nil {
			return outside(f.Path, "no write scope is configured"), nil
		}
		dec, err := s.repo.Policy.Evaluate(r.Context(), common.PolicyInput{
			Kind: "write",
			Path: f.Path,
			Run:  common.PolicyRun{ProjectID: s.project, TicketRef: req.TicketRef},
		})
		if err != nil {
			l := log.FromCtx(r.Context())
			l.Error().Err(err).Int("index", i).Msg("repo_policy_failed")
			return nil, httpx.Internal("write scope could not be evaluated")
		}
		if !dec.Allow {
			return outside(f.Path, "the path is outside the write scope of this project").withReasons(dec.Reasons), nil
		}
	}
	return nil, nil
}

func outside(path, message string) *scopeError {
	return &scopeError{Code: CodeOutsideWriteScope, Message: message, Path: path}
}

func (e *scopeError) withReasons(reasons []string) *scopeError {
	e.Reasons = reasons
	return e
}
