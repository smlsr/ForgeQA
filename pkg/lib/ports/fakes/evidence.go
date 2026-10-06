package fakes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DefaultTenant is the tenant segment of keys written by a fake Evidence.
const DefaultTenant = "tenant"

// Evidence stores artifacts in an ObjectStore under the documented key layout.
type Evidence struct {
	base
	store  ports.ObjectStore
	tenant string
}

var _ ports.Evidence = (*Evidence)(nil)

// NewEvidence returns an Evidence over a new fake ObjectStore.
func NewEvidence() *Evidence { return NewEvidenceOn(NewObjectStore()) }

// NewEvidenceOn returns an Evidence over store.
func NewEvidenceOn(store ports.ObjectStore) *Evidence {
	return &Evidence{store: store, tenant: DefaultTenant}
}

func (f *Evidence) runKey(run common.Run) string {
	return fmt.Sprintf("qa/%s/%s/%s/pass%d", f.tenant, run.ProjectID, run.TicketRef, run.Pass)
}

func (f *Evidence) put(ctx context.Context, key, kind string, r io.Reader) (common.ArtifactRef, error) {
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		return common.ArtifactRef{}, err
	}
	sum := sha256.Sum256(buf.Bytes())
	if _, err := f.store.Put(ctx, key, bytes.NewReader(buf.Bytes()), int64(buf.Len()), "application/octet-stream"); err != nil {
		return common.ArtifactRef{}, err
	}
	f.mu.Lock()
	id := f.id()
	f.mu.Unlock()
	return common.ArtifactRef{ID: id, Kind: kind, Key: key, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(buf.Len())}, nil
}

// Save implements ports.Evidence.
func (f *Evidence) Save(ctx context.Context, run common.Run, kind, name string, r io.Reader) (common.ArtifactRef, error) {
	unlock, err := f.begin("Save", run.ID, kind, name)
	if err != nil {
		return common.ArtifactRef{}, err
	}
	unlock()
	if name == "" {
		return common.ArtifactRef{}, fmt.Errorf("%w: name is required", ports.ErrInvalid)
	}
	return f.put(ctx, f.runKey(run)+"/"+name, kind, r)
}

// SaveManual implements ports.Evidence.
func (f *Evidence) SaveManual(ctx context.Context, run common.Run, reviewID, evidenceID, filename string, r io.Reader) (common.ArtifactRef, error) {
	unlock, err := f.begin("SaveManual", run.ID, reviewID, evidenceID, filename)
	if err != nil {
		return common.ArtifactRef{}, err
	}
	unlock()
	if reviewID == "" || evidenceID == "" || filename == "" {
		return common.ArtifactRef{}, fmt.Errorf("%w: reviewId, evidenceId and filename are required", ports.ErrInvalid)
	}
	return f.put(ctx, fmt.Sprintf("%s/manual/%s/%s/%s", f.runKey(run), reviewID, evidenceID, filename), "manual", r)
}

// Open implements ports.Evidence.
func (f *Evidence) Open(ctx context.Context, ref common.ArtifactRef) (io.ReadCloser, error) {
	unlock, err := f.begin("Open", ref.Key)
	if err != nil {
		return nil, err
	}
	unlock()
	rc, _, err := f.store.Get(ctx, ref.Key)
	return rc, err
}
