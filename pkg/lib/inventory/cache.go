package inventory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	cacheContentType = "application/json"
	latestName       = "latest"
)

// CacheKey is the object-store key of the index of a commit.
func CacheKey(tenantID, projectID, commit string) string {
	return fmt.Sprintf("qa/%s/%s/inventory/%s.json", tenantID, projectID, url.PathEscape(commit))
}

func latestKey(tenantID, projectID string) string { return CacheKey(tenantID, projectID, latestName) }

type latestPointer struct {
	Commit string `json:"commit"`
}

func (b *Builder) readJSON(ctx context.Context, key string, v any) (bool, error) {
	if b.cfg.Cache == nil {
		return false, nil
	}
	rc, _, err := b.cfg.Cache.Get(ctx, key)
	if errors.Is(err, ports.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer rc.Close()
	raw, err := io.ReadAll(rc)
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		b.log(ctx).Warn().Str("key", key).Err(err).Msg("inventory cache entry is unreadable, ignored")
		return false, nil
	}
	return true, nil
}

func (b *Builder) writeJSON(ctx context.Context, key string, v any) error {
	if b.cfg.Cache == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = b.cfg.Cache.Put(ctx, key, bytes.NewReader(raw), int64(len(raw)), cacheContentType)
	return err
}

// loadIndex reads the cached index of a commit.
func (b *Builder) loadIndex(ctx context.Context, p Project, commit string) (*Index, error) {
	var idx Index
	ok, err := b.readJSON(ctx, CacheKey(p.TenantID, p.ID, commit), &idx)
	if err != nil || !ok {
		return nil, err
	}
	return &idx, nil
}

// loadLatest reads the index of the last commit that was indexed.
func (b *Builder) loadLatest(ctx context.Context, p Project) (*Index, error) {
	var ptr latestPointer
	ok, err := b.readJSON(ctx, latestKey(p.TenantID, p.ID), &ptr)
	if err != nil || !ok || ptr.Commit == "" {
		return nil, err
	}
	return b.loadIndex(ctx, p, ptr.Commit)
}

func (b *Builder) saveIndex(ctx context.Context, p Project, idx Index) error {
	if err := b.writeJSON(ctx, CacheKey(p.TenantID, p.ID, idx.Commit), idx); err != nil {
		return fmt.Errorf("inventory: cache index of %s: %w", idx.Commit, err)
	}
	if err := b.writeJSON(ctx, latestKey(p.TenantID, p.ID), latestPointer{Commit: idx.Commit}); err != nil {
		return fmt.Errorf("inventory: cache latest pointer: %w", err)
	}
	return nil
}
