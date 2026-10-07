package models

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Work names what a model call is for. common.ModelRequest carries the run and
// the stage; the project, ticket, pull request and skill ride on the context so
// the port signature stays frozen.
type Work struct {
	// ProjectID is the project the spend belongs to. Empty falls back to the
	// project_id of the request log fields.
	ProjectID string
	// TicketRef and PRRef are copied to the ledger row.
	TicketRef string
	PRRef     string
	// SkillKey is set when a skill, not a stage, makes the call.
	SkillKey string
}

type workKey struct{}

// WithWork returns ctx carrying w.
func WithWork(ctx context.Context, w Work) context.Context {
	return context.WithValue(ctx, workKey{}, w)
}

// WorkFrom returns the Work on ctx, with ProjectID filled from the request log
// fields when the Work carries none.
func WorkFrom(ctx context.Context) Work {
	w, _ := ctx.Value(workKey{}).(Work)
	if w.ProjectID == "" {
		w.ProjectID = log.ReqFields(ctx).ProjectID
	}
	return w
}
