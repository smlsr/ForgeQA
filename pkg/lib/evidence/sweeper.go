package evidence

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	// EnvTTLDays is QA_EVIDENCE_TTL_DAYS.
	EnvTTLDays = "QA_EVIDENCE_TTL_DAYS"
	// DefaultTTLDays is how long evidence is kept when nothing says otherwise.
	DefaultTTLDays = 90

	day            = 24 * time.Hour
	sweepBatchSize = 200
)

// TTLDaysFromEnv reads QA_EVIDENCE_TTL_DAYS. Unset is DefaultTTLDays; a value
// that is not a positive integer is an error.
func TTLDaysFromEnv(getenv func(string) string) (int, error) {
	raw := strings.TrimSpace(getenv(EnvTTLDays))
	if raw == "" {
		return DefaultTTLDays, nil
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 1 {
		return 0, fmt.Errorf("%s=%q is not a positive number of days", EnvTTLDays, raw)
	}
	return days, nil
}

// Sweeper deletes evidence past its time to live, object first and row second,
// so a failed object delete leaves the row for the next run. An artifact that
// an approved library asset or an accepted manual review references is kept
// (the Index leaves it out of Expired).
type Sweeper struct {
	// Store holds the objects.
	Store ports.ObjectStore
	// Index holds the rows.
	Index Index
	// Projects lists the projects to sweep.
	Projects func(ctx context.Context) ([]string, error)
	// DefaultTTLDays applies to a project without an override; zero is 90.
	DefaultTTLDays int
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// BatchSize is how many rows one query takes; zero is 200.
	BatchSize int
}

// SweepResult is what one Run did.
type SweepResult struct {
	// Projects is how many projects were swept.
	Projects int
	// Deleted is how many artifacts were removed from the store and the index.
	Deleted int
	// Bytes is the total size of the deleted artifacts.
	Bytes int64
	// Failed is how many artifacts could not be deleted; they stay for the next run.
	Failed int
}

// Run sweeps every project once. It returns the first error that stopped a
// project's sweep after finishing the others; per-artifact failures only count
// in Failed.
func (s *Sweeper) Run(ctx context.Context) (SweepResult, error) {
	var res SweepResult
	projects, err := s.Projects(ctx)
	if err != nil {
		return res, fmt.Errorf("evidence sweep: list projects: %w", err)
	}
	var firstErr error
	for _, p := range projects {
		if err := s.sweepProject(ctx, p, &res); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return res, err
			}
			if firstErr == nil {
				firstErr = fmt.Errorf("evidence sweep: project %s: %w", p, err)
			}
			continue
		}
		res.Projects++
	}
	return res, firstErr
}

func (s *Sweeper) ttlDays(ctx context.Context, projectID string) (int, error) {
	days, ok, err := s.Index.ProjectTTLDays(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if ok && days >= 1 {
		return days, nil
	}
	if s.DefaultTTLDays >= 1 {
		return s.DefaultTTLDays, nil
	}
	return DefaultTTLDays, nil
}

func (s *Sweeper) sweepProject(ctx context.Context, projectID string, res *SweepResult) error {
	days, err := s.ttlDays(ctx, projectID)
	if err != nil {
		return err
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	cutoff := now().Add(-time.Duration(days) * day)
	batch := s.BatchSize
	if batch <= 0 {
		batch = sweepBatchSize
	}
	l := log.FromCtx(log.WithReq(ctx, "", "", projectID, "", ""))
	after := ""
	for {
		page, err := s.Index.Expired(ctx, projectID, cutoff, after, batch)
		if err != nil {
			return err
		}
		for _, a := range page {
			after = a.ID
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := s.Store.Delete(ctx, a.Key); err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return err
				}
				res.Failed++
				l.Warn().Err(err).Str("artifact_id", a.ID).Str("object_key", a.Key).Msg("evidence_sweep_delete_failed")
				continue
			}
			if err := s.Index.Delete(ctx, a); err != nil {
				res.Failed++
				l.Warn().Err(err).Str("artifact_id", a.ID).Msg("evidence_sweep_index_failed")
				continue
			}
			res.Deleted++
			res.Bytes += a.Bytes
		}
		if len(page) < batch {
			return nil
		}
	}
}
