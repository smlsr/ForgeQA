package learn

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verifiers"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

var _ verifiers.Learner = (*Engine)(nil)

// VerifierUsed implements verifiers.Learner (W-031). It records the verifier as
// a sighting of the run and reads the verifier folder through Deps.Folder when
// one is set. A failing learner never fails the run, so errors are logged and
// dropped.
func (e *Engine) VerifierUsed(ctx context.Context, u verifiers.Usage) {
	v := VerifierSighting{
		ProjectID: u.Run.ProjectID,
		RunID:     u.Run.RunID,
		Language:  u.Manifest.Language,
		Entry:     u.Manifest.Entry,
		Manifest:  u.Manifest.Common(),
	}
	if e.d.Folder != nil && u.Manifest.Dir != "" {
		files, err := e.d.Folder(ctx, v.ProjectID, v.RunID, u.Manifest.Dir)
		if err != nil {
			e.warn(ctx, "read verifier folder", err, v)
		}
		v.Files = files
	}
	if err := e.RecordVerifier(ctx, v); err != nil {
		e.warn(ctx, "record verifier", err, v)
	}
}

func (e *Engine) warn(ctx context.Context, msg string, err error, v VerifierSighting) {
	l := qalog.FromCtx(ctx)
	l.Warn().Err(err).Str("module", "learn").Str("project_id", v.ProjectID).Str("run_id", v.RunID).
		Str("verifier", v.Manifest.Name).Msg("learn: " + msg)
}
