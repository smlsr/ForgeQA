package objstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// gcsChunkSize is the resumable upload chunk. The client buffers one chunk, so
// this bounds the memory of an upload (the library default is 16 MiB).
const gcsChunkSize = 4 << 20

// gcsBucket is the part of a GCS bucket the store uses. The real one wraps
// *storage.BucketHandle; tests use an in-memory one.
type gcsBucket interface {
	write(ctx context.Context, key, contentType string, r io.Reader) error
	read(ctx context.Context, key string) (io.ReadCloser, Object, error)
	attrs(ctx context.Context, key string) (Object, error)
	remove(ctx context.Context, key string) error
	list(ctx context.Context, prefix, cursor string, n int) (common.ObjectPage, error)
	sign(key string, ttl time.Duration) (string, error)
}

// GCSConfig configures the Google Cloud Storage store.
type GCSConfig struct {
	// Bucket is the evidence bucket.
	Bucket string
	// PageSize is how many keys List returns per page; zero is DefaultPageSize.
	PageSize int
	// ClientOptions are passed to storage.NewClient. With none, credentials come
	// from application default credentials.
	ClientOptions []option.ClientOption
}

// GCS is the Store of a Google Cloud Storage bucket.
type GCS struct {
	b        gcsBucket
	pageSize int
}

var _ Store = (*GCS)(nil)

// NewGCS builds the client from application default credentials.
func NewGCS(ctx context.Context, cfg GCSConfig) (*GCS, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("%w: QA_OBJSTORE_BUCKET is empty", ports.ErrInvalid)
	}
	client, err := storage.NewClient(ctx, cfg.ClientOptions...)
	if err != nil {
		return nil, fmt.Errorf("objstore gcs: %w", err)
	}
	return newGCS(realBucket{h: client.Bucket(cfg.Bucket)}, cfg.PageSize), nil
}

func newGCS(b gcsBucket, pageSize int) *GCS {
	if pageSize <= 0 {
		pageSize = DefaultPageSize
	}
	return &GCS{b: b, pageSize: pageSize}
}

// Put implements Store.
func (s *GCS) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (Object, error) {
	if err := ValidKey(key); err != nil {
		return Object{}, err
	}
	if contentType == "" {
		contentType = ContentType(key)
	}
	h := NewHasher(r)
	if err := s.b.write(ctx, key, contentType, h); err != nil {
		return Object{}, fmt.Errorf("objstore gcs: put %s: %w", key, err)
	}
	if size >= 0 && h.Size() != size {
		_ = s.b.remove(ctx, key)
		return Object{}, fmt.Errorf("%w: declared size %d, read %d", ports.ErrInvalid, size, h.Size())
	}
	return Object{Key: key, Size: h.Size(), ContentType: contentType, SHA256: h.SHA256()}, nil
}

// Get implements Store.
func (s *GCS) Get(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	if err := ValidKey(key); err != nil {
		return nil, Object{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	rc, info, err := s.b.read(ctx, key)
	if err != nil {
		return nil, Object{}, wrapGCS(err, "get", key)
	}
	return rc, info, nil
}

// Head implements Store.
func (s *GCS) Head(ctx context.Context, key string) (Object, error) {
	if err := ValidKey(key); err != nil {
		return Object{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	info, err := s.b.attrs(ctx, key)
	if err != nil {
		return Object{}, wrapGCS(err, "head", key)
	}
	return info, nil
}

// Delete implements Store. A missing key is not an error.
func (s *GCS) Delete(ctx context.Context, key string) error {
	if err := ValidKey(key); err != nil {
		return err
	}
	if err := s.b.remove(ctx, key); err != nil && !errors.Is(err, storage.ErrObjectNotExist) {
		return fmt.Errorf("objstore gcs: delete %s: %w", key, err)
	}
	return nil
}

// List implements Store. The cursor is the GCS page token.
func (s *GCS) List(ctx context.Context, prefix, cursor string) (common.ObjectPage, error) {
	page, err := s.b.list(ctx, prefix, cursor, s.pageSize)
	if err != nil {
		return common.ObjectPage{}, fmt.Errorf("objstore gcs: list %s: %w", prefix, err)
	}
	return page, nil
}

// SignedURL implements Store: a V4 signed GET URL.
func (s *GCS) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	if err := ValidKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 {
		return "", fmt.Errorf("%w: ttl must be positive", ports.ErrInvalid)
	}
	u, err := s.b.sign(key, ttl)
	if err != nil {
		return "", fmt.Errorf("objstore gcs: sign %s: %w", key, err)
	}
	return u, nil
}

func wrapGCS(err error, op, key string) error {
	if errors.Is(err, storage.ErrObjectNotExist) || errors.Is(err, ports.ErrNotFound) {
		return fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	return fmt.Errorf("objstore gcs: %s %s: %w", op, key, err)
}

type realBucket struct{ h *storage.BucketHandle }

func (b realBucket) write(ctx context.Context, key, contentType string, r io.Reader) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := b.h.Object(key).NewWriter(ctx)
	w.ChunkSize = gcsChunkSize
	w.ContentType = contentType
	if _, err := io.Copy(w, r); err != nil {
		cancel()
		_ = w.Close()
		return err
	}
	return w.Close()
}

func (b realBucket) read(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	rd, err := b.h.Object(key).NewReader(ctx)
	if err != nil {
		return nil, Object{}, err
	}
	return rd, Object{Key: key, Size: rd.Attrs.Size, ContentType: rd.Attrs.ContentType}, nil
}

func (b realBucket) attrs(ctx context.Context, key string) (Object, error) {
	a, err := b.h.Object(key).Attrs(ctx)
	if err != nil {
		return Object{}, err
	}
	return Object{Key: key, Size: a.Size, ContentType: a.ContentType}, nil
}

func (b realBucket) remove(ctx context.Context, key string) error {
	return b.h.Object(key).Delete(ctx)
}

func (b realBucket) list(ctx context.Context, prefix, cursor string, n int) (common.ObjectPage, error) {
	it := b.h.Objects(ctx, &storage.Query{Prefix: prefix})
	var attrs []*storage.ObjectAttrs
	next, err := iterator.NewPager(it, n, cursor).NextPage(&attrs)
	if err != nil {
		return common.ObjectPage{}, err
	}
	page := common.ObjectPage{Items: make([]Object, 0, len(attrs)), NextCursor: next}
	for _, a := range attrs {
		page.Items = append(page.Items, Object{Key: a.Name, Size: a.Size, ContentType: a.ContentType})
	}
	return page, nil
}

func (b realBucket) sign(key string, ttl time.Duration) (string, error) {
	return b.h.SignedURL(key, &storage.SignedURLOptions{
		Scheme:  storage.SigningSchemeV4,
		Method:  "GET",
		Expires: time.Now().Add(ttl),
	})
}
