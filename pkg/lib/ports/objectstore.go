package ports

import (
	"context"
	"io"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ObjectStore is the S3-API object store (s3, gcs or a local folder).
type ObjectStore interface {
	// Put stores r under key and returns what was stored. size is -1 when unknown.
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (common.ObjectInfo, error)
	// Get opens the object. A missing key returns ErrNotFound.
	Get(ctx context.Context, key string) (io.ReadCloser, common.ObjectInfo, error)
	// Head describes the object without reading it. A missing key returns ErrNotFound.
	Head(ctx context.Context, key string) (common.ObjectInfo, error)
	// Delete removes the object. Deleting a missing key is not an error.
	Delete(ctx context.Context, key string) error
	// List returns one page of keys under prefix; pass the previous NextCursor to continue.
	List(ctx context.Context, prefix, cursor string) (common.ObjectPage, error)
	// SignedURL returns a URL that serves the object for ttl without credentials.
	SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)
}
