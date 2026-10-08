package evidence

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/objstore"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	qaotel "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

// ManualKind is the artifact kind of manual-review evidence.
const ManualKind = "manual"

const maxKindLen = 64

// Service is the evidence store: ports.Evidence over an object store and an index.
type Service struct {
	// Store holds the bytes.
	Store ports.ObjectStore
	// Index holds the rows.
	Index Index
	// Now is the clock of CreatedAt; nil is time.Now.
	Now func() time.Time
	// NewID makes artifact ids; nil makes ULIDs.
	NewID func() string
}

var _ ports.Evidence = (*Service)(nil)

// New returns a Service over store and index.
func New(store ports.ObjectStore, index Index) *Service {
	return &Service{Store: store, Index: index}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) newID() string {
	if s.NewID != nil {
		return s.NewID()
	}
	return ids.New()
}

func checkRun(run common.Run) error {
	if run.ID == "" {
		return fmt.Errorf("%w: run id is required", ports.ErrInvalid)
	}
	if run.Pass < 1 {
		return fmt.Errorf("%w: run pass must be 1 or more", ports.ErrInvalid)
	}
	if err := validSegment("project id", run.ProjectID); err != nil {
		return err
	}
	return validSegment("ticket ref", run.TicketRef)
}

// Save implements ports.Evidence. The reader is streamed to the store through
// a SHA-256 and a byte counter, so memory use does not depend on its size. The
// key is qa/{tenant}/{project}/{ticket}/pass{N}/{name}; name may name
// sub-folders (traces/a.zip). Saving the same name again replaces the object.
func (s *Service) Save(ctx context.Context, run common.Run, kind, name string, r io.Reader) (common.ArtifactRef, error) {
	if err := checkRun(run); err != nil {
		return common.ArtifactRef{}, err
	}
	if err := validName("name", name); err != nil {
		return common.ArtifactRef{}, err
	}
	tenant, err := s.tenantOf(ctx, run)
	if err != nil {
		return common.ArtifactRef{}, err
	}
	return s.store(ctx, run, tenant, kind, Key(tenant, run.ProjectID, run.TicketRef, run.Pass, name), name, r)
}

// SaveManual implements ports.Evidence. The key is the run's prefix followed by
// manual/{reviewId}/{evidenceId}/{filename}; the artifact kind is "manual".
func (s *Service) SaveManual(ctx context.Context, run common.Run, reviewID, evidenceID, filename string, r io.Reader) (common.ArtifactRef, error) {
	if err := checkRun(run); err != nil {
		return common.ArtifactRef{}, err
	}
	for what, v := range map[string]string{"review id": reviewID, "evidence id": evidenceID, "filename": filename} {
		if err := validSegment(what, v); err != nil {
			return common.ArtifactRef{}, err
		}
	}
	tenant, err := s.tenantOf(ctx, run)
	if err != nil {
		return common.ArtifactRef{}, err
	}
	key := ManualKey(tenant, run.ProjectID, run.TicketRef, run.Pass, reviewID, evidenceID, filename)
	return s.store(ctx, run, tenant, ManualKind, key, filename, r)
}

func (s *Service) tenantOf(ctx context.Context, run common.Run) (string, error) {
	tenant, err := s.Index.Tenant(ctx, run.ProjectID)
	if err != nil {
		return "", fmt.Errorf("evidence: tenant of project %s: %w", run.ProjectID, err)
	}
	if err := validSegment("tenant id", tenant); err != nil {
		return "", err
	}
	return tenant, nil
}

func (s *Service) store(ctx context.Context, run common.Run, tenant, kind, key, name string, r io.Reader) (common.ArtifactRef, error) {
	kind = strings.TrimSpace(kind)
	if kind == "" || len(kind) > maxKindLen {
		return common.ArtifactRef{}, fmt.Errorf("%w: kind is required and at most %d bytes", ports.ErrInvalid, maxKindLen)
	}
	h := objstore.NewHasher(r)
	info, err := s.Store.Put(ctx, key, h, -1, objstore.ContentType(name))
	if err != nil {
		return common.ArtifactRef{}, fmt.Errorf("evidence: store %s: %w", key, err)
	}
	if info.SHA256 != "" && info.SHA256 != h.SHA256() {
		_ = s.Store.Delete(ctx, key)
		return common.ArtifactRef{}, fmt.Errorf("evidence: store %s: stored digest differs from the streamed digest", key)
	}
	stored, err := s.Index.Insert(ctx, Artifact{
		ID: s.newID(), RunID: run.ID, ProjectID: run.ProjectID, Kind: kind, Key: key,
		SHA256: h.SHA256(), Bytes: h.Size(), CreatedAt: s.now(),
	})
	if err != nil {
		_ = s.Store.Delete(ctx, key)
		return common.ArtifactRef{}, fmt.Errorf("evidence: index %s: %w", key, err)
	}
	qaotel.Counter("forgeqa_evidence_bytes_total").Add(ctx, h.Size(), qaotel.Labels{"kind": kind})
	l := log.FromCtx(log.WithReq(ctx, "", tenant, run.ProjectID, run.ID, ""))
	l.Info().Str("kind", kind).Str("artifact_id", stored.ID).Str("object_key", key).Int64("bytes", h.Size()).Msg("evidence_saved")
	return common.ArtifactRef{ID: stored.ID, Kind: kind, Key: key, SHA256: stored.SHA256, Bytes: stored.Bytes}, nil
}

// Open implements ports.Evidence. A ref whose object is gone, or whose key is
// outside the evidence scheme, is ports.ErrNotFound.
func (s *Service) Open(ctx context.Context, ref common.ArtifactRef) (io.ReadCloser, error) {
	if !strings.HasPrefix(ref.Key, Prefix) {
		return nil, fmt.Errorf("%w: artifact %q", ports.ErrNotFound, ref.Key)
	}
	rc, _, err := s.Store.Get(ctx, ref.Key)
	return rc, err
}
