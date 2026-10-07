package objstore

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Environment keys of the object store (docs/technical/contracts/CONFIG-KEYS.md).
const (
	EnvKind         = "QA_OBJSTORE_KIND"
	EnvEndpoint     = "QA_OBJSTORE_ENDPOINT"
	EnvBucket       = "QA_OBJSTORE_BUCKET"
	EnvEvidenceBkt  = "QA_EVIDENCE_BUCKET"
	EnvAccessKeyRef = "QA_OBJSTORE_ACCESS_KEY_REF"
	EnvSecretKeyRef = "QA_OBJSTORE_SECRET_KEY_REF"
	EnvFSRoot       = "QA_OBJSTORE_FS_ROOT"

	// DefaultBucket is the bucket when neither QA_OBJSTORE_BUCKET nor QA_EVIDENCE_BUCKET is set.
	DefaultBucket = "forge-qa-evidence"
	// DefaultFSRoot is the folder of the fs store when QA_OBJSTORE_FS_ROOT is unset.
	DefaultFSRoot = "/var/lib/forge-qa/evidence"
)

// Config selects and configures one store.
type Config struct {
	// Kind is s3, gcs or fs.
	Kind string
	// Endpoint is the S3 endpoint; empty for AWS.
	Endpoint string
	// Bucket is the s3 or gcs bucket.
	Bucket string
	// AccessKeyRef and SecretKeyRef are secret references (store:<name>,
	// env:<VAR>, ...) resolved at startup. For the fs store, SecretKeyRef
	// names the signed-URL HMAC key; unset, a random per-process key is used.
	AccessKeyRef, SecretKeyRef string
	// FSRoot is the folder of the fs store.
	FSRoot string
	// PublicBaseURL prefixes fs signed URLs; empty gives a path.
	PublicBaseURL string
}

// ConfigFromEnv reads QA_OBJSTORE_* with the documented defaults.
func ConfigFromEnv(getenv func(string) string) Config {
	pick := func(keys ...string) string {
		for _, k := range keys {
			if v := strings.TrimSpace(getenv(k)); v != "" {
				return v
			}
		}
		return ""
	}
	c := Config{
		Kind:         strings.ToLower(pick(EnvKind)),
		Endpoint:     pick(EnvEndpoint),
		Bucket:       pick(EnvBucket, EnvEvidenceBkt),
		AccessKeyRef: pick(EnvAccessKeyRef),
		SecretKeyRef: pick(EnvSecretKeyRef),
		FSRoot:       pick(EnvFSRoot),
	}
	if c.Kind == "" {
		c.Kind = KindS3
	}
	if c.Bucket == "" {
		c.Bucket = DefaultBucket
	}
	if c.FSRoot == "" {
		c.FSRoot = DefaultFSRoot
	}
	return c
}

// New builds the store of cfg. secrets resolves the key references; it may be
// nil when no reference is set.
func New(ctx context.Context, cfg Config, secrets ports.SecretResolver) (Store, error) {
	resolve := func(ref string) (string, error) {
		if ref == "" {
			return "", nil
		}
		if secrets == nil {
			return "", fmt.Errorf("%w: secret reference %q needs a SecretResolver", ports.ErrInvalid, ref)
		}
		v, err := secrets.Resolve(ctx, ref)
		if err != nil {
			return "", fmt.Errorf("objstore: resolve %q: %w", ref, err)
		}
		return v, nil
	}
	switch cfg.Kind {
	case KindS3:
		access, err := resolve(cfg.AccessKeyRef)
		if err != nil {
			return nil, err
		}
		secret, err := resolve(cfg.SecretKeyRef)
		if err != nil {
			return nil, err
		}
		return NewS3(ctx, S3Config{Endpoint: cfg.Endpoint, Bucket: cfg.Bucket, AccessKey: access, SecretKey: secret})
	case KindGCS:
		return NewGCS(ctx, GCSConfig{Bucket: cfg.Bucket})
	case KindFS:
		key, err := resolve(cfg.SecretKeyRef)
		if err != nil {
			return nil, err
		}
		signKey := []byte(key)
		if len(signKey) == 0 {
			signKey = make([]byte, 32)
			if _, err := rand.Read(signKey); err != nil {
				return nil, err
			}
		}
		return NewFS(FSConfig{Root: cfg.FSRoot, SignKey: signKey, BaseURL: cfg.PublicBaseURL})
	default:
		return nil, fmt.Errorf("%w: %s=%q is not s3, gcs or fs", ports.ErrInvalid, EnvKind, cfg.Kind)
	}
}
