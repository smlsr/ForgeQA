package objstore

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	fsDataDir = "data"
	fsMetaDir = "meta"
	fsTmpDir  = "tmp"

	// SignedPath is the qa-api route that serves fs signed URLs.
	SignedPath = "/v1/objects/"
)

// FSConfig configures the folder store.
type FSConfig struct {
	// Root is the folder (QA_OBJSTORE_FS_ROOT). Objects live under Root/data,
	// their metadata under Root/meta and in-flight writes under Root/tmp.
	Root string
	// SignKey is the HMAC key of signed URLs. An empty key makes SignedURL fail.
	SignKey []byte
	// BaseURL is prefixed to signed URLs; empty gives a path such as /v1/objects/<token>.
	BaseURL string
	// PageSize is how many keys List returns per page; zero is DefaultPageSize.
	PageSize int
	// Now is the clock of token expiry; nil is time.Now.
	Now func() time.Time
}

// FS stores objects as files. A write goes to a temporary file in the same
// file system, is flushed, then renamed into place, so a reader never sees a
// partial object and a crash leaves at most a stray temporary file.
type FS struct {
	cfg  FSConfig
	data string
	meta string
	tmp  string
}

var (
	_ Store  = (*FS)(nil)
	_ Direct = (*FS)(nil)
	_ Signed = (*FS)(nil)
)

type fsMeta struct {
	ContentType string `json:"contentType,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
}

// NewFS opens or creates the folder store.
func NewFS(cfg FSConfig) (*FS, error) {
	if cfg.Root == "" {
		return nil, fmt.Errorf("%w: QA_OBJSTORE_FS_ROOT is empty", ports.ErrInvalid)
	}
	if cfg.PageSize <= 0 {
		cfg.PageSize = DefaultPageSize
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return nil, err
	}
	s := &FS{cfg: cfg, data: filepath.Join(root, fsDataDir), meta: filepath.Join(root, fsMetaDir), tmp: filepath.Join(root, fsTmpDir)}
	for _, dir := range []string{s.data, s.meta, s.tmp} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("objstore fs: %w", err)
		}
	}
	return s, nil
}

// StreamsDownloads implements Direct: qa-api streams fs objects itself.
func (s *FS) StreamsDownloads() bool { return true }

func (s *FS) dataPath(key string) string { return filepath.Join(s.data, filepath.FromSlash(key)) }
func (s *FS) metaPath(key string) string {
	return filepath.Join(s.meta, filepath.FromSlash(key)) + ".json"
}

func (s *FS) readMeta(key string) fsMeta {
	var m fsMeta
	raw, err := os.ReadFile(s.metaPath(key))
	if err == nil {
		_ = json.Unmarshal(raw, &m)
	}
	if m.ContentType == "" {
		m.ContentType = ContentType(key)
	}
	return m
}

// Put implements Store.
func (s *FS) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (Object, error) {
	if err := ValidKey(key); err != nil {
		return Object{}, err
	}
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	tmp, err := os.CreateTemp(s.tmp, "put-*")
	if err != nil {
		return Object{}, fmt.Errorf("objstore fs: %w", err)
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	h := NewHasher(ctxReader{ctx: ctx, r: r})
	if _, err := io.Copy(tmp, h); err != nil {
		return Object{}, fmt.Errorf("objstore fs: write %s: %w", key, err)
	}
	if size >= 0 && h.Size() != size {
		return Object{}, fmt.Errorf("%w: declared size %d, read %d", ports.ErrInvalid, size, h.Size())
	}
	if err := tmp.Sync(); err != nil {
		return Object{}, fmt.Errorf("objstore fs: %w", err)
	}
	if contentType == "" {
		contentType = ContentType(key)
	}
	dst := s.dataPath(key)
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return Object{}, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
	}
	info := Object{Key: key, Size: h.Size(), ContentType: contentType, SHA256: h.SHA256()}
	metaTmp, err := s.stageMeta(fsMeta{ContentType: contentType, SHA256: info.SHA256})
	if err != nil {
		return Object{}, err
	}
	defer func() { _ = os.Remove(metaTmp) }()
	restore, err := s.keepPrevious(dst)
	if err != nil {
		return Object{}, err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		restore(false)
		return Object{}, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
	}
	if err := s.commitMeta(key, metaTmp); err != nil {
		restore(true)
		return Object{}, err
	}
	restore(false)
	return info, nil
}

// keepPrevious holds the object currently at dst under a second name so a
// failed Put can put it back. The returned func either rolls dst back to that
// object (or removes dst when there was none) or, with undo false, discards
// the hold.
func (s *FS) keepPrevious(dst string) (func(undo bool), error) {
	held := ""
	if _, err := os.Lstat(dst); err == nil {
		f, err := os.CreateTemp(s.tmp, "prev-*")
		if err != nil {
			return nil, fmt.Errorf("objstore fs: %w", err)
		}
		held = f.Name()
		_ = f.Close()
		_ = os.Remove(held)
		if err := os.Link(dst, held); err != nil {
			return nil, fmt.Errorf("objstore fs: keep previous object: %w", err)
		}
	}
	return func(undo bool) {
		switch {
		case !undo && held != "":
			_ = os.Remove(held)
		case undo && held != "":
			if err := os.Rename(held, dst); err != nil {
				_ = os.Remove(held)
			}
		case undo:
			_ = os.Remove(dst)
		}
	}, nil
}

func (s *FS) stageMeta(m fsMeta) (string, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.tmp, "meta-*")
	if err != nil {
		return "", fmt.Errorf("objstore fs: %w", err)
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return "", fmt.Errorf("objstore fs: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return "", fmt.Errorf("objstore fs: %w", err)
	}
	return tmp.Name(), nil
}

func (s *FS) commitMeta(key, staged string) error {
	dst := s.metaPath(key)
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return fmt.Errorf("objstore fs: %w", err)
	}
	if err := os.Rename(staged, dst); err != nil {
		return fmt.Errorf("objstore fs: %w", err)
	}
	return nil
}

func (s *FS) info(key string, st fs.FileInfo) Object {
	m := s.readMeta(key)
	return Object{Key: key, Size: st.Size(), ContentType: m.ContentType, SHA256: m.SHA256}
}

func (s *FS) stat(key string) (fs.FileInfo, error) {
	if err := ValidKey(key); err != nil {
		return nil, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	st, err := os.Stat(s.dataPath(key))
	if err != nil || st.IsDir() {
		return nil, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	return st, nil
}

// Get implements Store.
func (s *FS) Get(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, Object{}, err
	}
	st, err := s.stat(key)
	if err != nil {
		return nil, Object{}, err
	}
	f, err := os.Open(s.dataPath(key))
	if err != nil {
		return nil, Object{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	return f, s.info(key, st), nil
}

// Head implements Store.
func (s *FS) Head(ctx context.Context, key string) (Object, error) {
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	st, err := s.stat(key)
	if err != nil {
		return Object{}, err
	}
	return s.info(key, st), nil
}

// Delete implements Store. A missing key is not an error.
func (s *FS) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidKey(key); err != nil {
		return err
	}
	for _, p := range []string{s.dataPath(key), s.metaPath(key)} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("objstore fs: %w", err)
		}
	}
	s.prune(filepath.Dir(s.dataPath(key)), s.data)
	s.prune(filepath.Dir(s.metaPath(key)), s.meta)
	return nil
}

// prune removes dir and its empty parents up to, not including, stop.
func (s *FS) prune(dir, stop string) {
	for dir != stop && strings.HasPrefix(dir, stop) {
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

// List implements Store. Keys come back in byte order; the cursor is the last
// key of the previous page.
func (s *FS) List(ctx context.Context, prefix, cursor string) (page common.ObjectPage, err error) {
	if err := ctx.Err(); err != nil {
		return page, err
	}
	start := s.data
	if i := strings.LastIndex(prefix, "/"); i >= 0 {
		start = filepath.Join(s.data, filepath.FromSlash(prefix[:i]))
	}
	var keys []string
	walkErr := filepath.WalkDir(start, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			if errors.Is(werr, fs.ErrNotExist) {
				return nil
			}
			return werr
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(s.data, p)
		if rerr != nil {
			return rerr
		}
		key := filepath.ToSlash(rel)
		if strings.HasPrefix(key, prefix) && key > cursor {
			keys = append(keys, key)
		}
		return nil
	})
	if walkErr != nil {
		return page, fmt.Errorf("objstore fs: list: %w", walkErr)
	}
	sort.Strings(keys)
	page.Items = []Object{}
	for i, key := range keys {
		if i == s.cfg.PageSize {
			page.NextCursor = keys[i-1]
			break
		}
		st, serr := os.Stat(s.dataPath(key))
		if serr != nil {
			continue
		}
		page.Items = append(page.Items, s.info(key, st))
	}
	return page, nil
}

type signedClaim struct {
	Key     string `json:"k"`
	Expires int64  `json:"e"`
}

// SignedURL implements Store. The URL is BaseURL + /v1/objects/<token>; the
// token is the base64url claim {key, expiry} and its HMAC-SHA256, and qa-api
// serves it without a bearer token.
func (s *FS) SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := ValidKey(key); err != nil {
		return "", err
	}
	if len(s.cfg.SignKey) == 0 {
		return "", fmt.Errorf("%w: the fs store has no signing key", ports.ErrInvalid)
	}
	if ttl <= 0 {
		return "", fmt.Errorf("%w: ttl must be positive", ports.ErrInvalid)
	}
	raw, err := json.Marshal(signedClaim{Key: key, Expires: s.cfg.Now().Add(ttl).Unix()})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return strings.TrimRight(s.cfg.BaseURL, "/") + SignedPath + payload + "." + s.mac(payload), nil
}

func (s *FS) mac(payload string) string {
	m := hmac.New(sha256.New, s.cfg.SignKey)
	_, _ = m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// VerifyToken returns the key a token grants, or ports.ErrNotFound when the
// token is malformed, forged or expired.
func (s *FS) VerifyToken(token string) (string, error) {
	bad := fmt.Errorf("%w: signed url", ports.ErrNotFound)
	payload, sig, ok := strings.Cut(token, ".")
	if !ok || len(s.cfg.SignKey) == 0 || !hmac.Equal([]byte(sig), []byte(s.mac(payload))) {
		return "", bad
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", bad
	}
	var c signedClaim
	if err := json.Unmarshal(raw, &c); err != nil || s.cfg.Now().Unix() >= c.Expires || ValidKey(c.Key) != nil {
		return "", bad
	}
	return c.Key, nil
}

// OpenSigned implements Signed.
func (s *FS) OpenSigned(ctx context.Context, token string) (io.ReadCloser, Object, error) {
	key, err := s.VerifyToken(token)
	if err != nil {
		return nil, Object{}, err
	}
	return s.Get(ctx, key)
}
