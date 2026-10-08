package objstore

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Store is the object store port.
type Store = ports.ObjectStore

// Object describes a stored object.
type Object = common.ObjectInfo

// Kinds of QA_OBJSTORE_KIND.
const (
	KindS3  = "s3"
	KindGCS = "gcs"
	KindFS  = "fs"
)

const (
	// SignedURLTTL is how long a download URL handed to a browser stays valid.
	SignedURLTTL = 15 * time.Minute
	// DefaultPageSize is how many keys List returns per page.
	DefaultPageSize = 1000
	// MaxKeyLen is the longest key an adapter accepts.
	MaxKeyLen = 1024

	canaryPrefix = "qa/_ready/"
)

var contentTypes = map[string]string{
	".xml":  "application/xml",
	".json": "application/json",
	".mp4":  "video/mp4",
	".webm": "video/webm",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".wav":  "audio/wav",
	".txt":  "text/plain; charset=utf-8",
	".log":  "text/plain; charset=utf-8",
	".zip":  "application/zip",
	".vtt":  "text/vtt; charset=utf-8",
	".html": "text/html; charset=utf-8",
}

// DefaultContentType is the type of a name whose extension is not on the allow-list.
const DefaultContentType = "application/octet-stream"

// ContentType returns the content type of name from a small allow-list keyed by
// extension (xml, json, mp4, webm, png, jpeg, wav, txt, log, zip, vtt, html).
// Any other extension is application/octet-stream, so a stored file is never
// served as something executable by the browser.
func ContentType(name string) string {
	if ct, ok := contentTypes[strings.ToLower(path.Ext(name))]; ok {
		return ct
	}
	return DefaultContentType
}

// ValidKey reports whether key is acceptable to every adapter. The error wraps
// ports.ErrInvalid.
func ValidKey(key string) error {
	switch {
	case key == "":
		return fmt.Errorf("%w: object key is empty", ports.ErrInvalid)
	case len(key) > MaxKeyLen:
		return fmt.Errorf("%w: object key is longer than %d bytes", ports.ErrInvalid, MaxKeyLen)
	case strings.HasPrefix(key, "/"):
		return fmt.Errorf("%w: object key starts with a slash", ports.ErrInvalid)
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return fmt.Errorf("%w: object key has a control or backslash character", ports.ErrInvalid)
		}
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: object key has an empty, . or .. segment", ports.ErrInvalid)
		}
	}
	return nil
}

// Direct is implemented by a store whose downloads qa-api streams itself
// instead of redirecting to a signed URL (the fs store).
type Direct interface {
	// StreamsDownloads reports whether callers should stream Get instead of
	// redirecting to SignedURL.
	StreamsDownloads() bool
}

// Streams reports whether downloads from s are streamed by qa-api.
func Streams(s Store) bool {
	d, ok := s.(Direct)
	return ok && d.StreamsDownloads()
}

// Signed is implemented by a store whose signed URLs qa-api itself serves
// (GET /v1/objects/{token}).
type Signed interface {
	// OpenSigned verifies a token issued by SignedURL and opens its object.
	// A malformed, forged, expired or dangling token is ports.ErrNotFound.
	OpenSigned(ctx context.Context, token string) (io.ReadCloser, Object, error)
}

// Hasher counts and hashes the bytes that pass through it.
type Hasher struct {
	r io.Reader
	h interface {
		io.Writer
		Sum([]byte) []byte
	}
	n int64
}

// NewHasher wraps r.
func NewHasher(r io.Reader) *Hasher { return &Hasher{r: r, h: sha256.New()} }

// Read implements io.Reader.
func (h *Hasher) Read(p []byte) (int, error) {
	n, err := h.r.Read(p)
	if n > 0 {
		_, _ = h.h.Write(p[:n])
		h.n += int64(n)
	}
	return n, err
}

// Size is the number of bytes read so far.
func (h *Hasher) Size() int64 { return h.n }

// SHA256 is the lower-case hex digest of the bytes read so far.
func (h *Hasher) SHA256() string { return hex.EncodeToString(h.h.Sum(nil)) }

// ctxReader stops a copy as soon as ctx ends.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Check is the readiness probe of the store: it puts, reads back and deletes a
// small canary object. Register it as the "objstore" readiness check.
func Check(ctx context.Context, s Store) error {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	key := canaryPrefix + hex.EncodeToString(nonce[:])
	body := []byte("ok " + key)
	if _, err := s.Put(ctx, key, bytes.NewReader(body), int64(len(body)), "text/plain; charset=utf-8"); err != nil {
		return fmt.Errorf("objstore canary put: %w", err)
	}
	rc, _, err := s.Get(ctx, key)
	if err != nil {
		_ = s.Delete(ctx, key)
		return fmt.Errorf("objstore canary get: %w", err)
	}
	got, readErr := io.ReadAll(rc)
	_ = rc.Close()
	delErr := s.Delete(ctx, key)
	switch {
	case readErr != nil:
		return fmt.Errorf("objstore canary read: %w", readErr)
	case !bytes.Equal(got, body):
		return errors.New("objstore canary read back different bytes")
	case delErr != nil:
		return fmt.Errorf("objstore canary delete: %w", delErr)
	}
	return nil
}
