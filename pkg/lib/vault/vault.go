package vault

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Environment keys read by NewFromEnv.
const (
	// EnvKeyRef is QA_VAULT_KEY_REF: the reference of the master key.
	EnvKeyRef = "QA_VAULT_KEY_REF"
	// EnvKeyVersion is QA_VAULT_KEY_VERSION: the version stamped on new rows.
	EnvKeyVersion = "QA_VAULT_KEY_VERSION"

	// DefaultKeyRef is used when QA_VAULT_KEY_REF is unset.
	DefaultKeyRef = "env:QA_VAULT_MASTER_KEY"
	// DefaultCacheTTL is how long a resolved value is reused.
	DefaultCacheTTL = 5 * time.Minute

	maxValueBytes = 64 << 10
	canaryProject = "$vault"
	canaryName    = "canary"
)

var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// registerSecret is redact.RegisterSecret, kept in one place.
func registerSecret(v string) { redact.RegisterSecret(v) }

// Resolver turns a reference into its value. It is ports.SecretResolver.
type Resolver = ports.SecretResolver

// Config is what New needs.
type Config struct {
	// Store holds the sealed rows of store: references. Without it, store:
	// references and Store, Delete, List and Rotate fail with ErrNotFound or ErrInvalid.
	Store Store
	// Key is the 32 byte master key. NewFromEnv fills it from QA_VAULT_KEY_REF.
	Key []byte
	// KeyVersion is the version stamped on new rows; zero means 1.
	KeyVersion int
	// Getenv reads env: references; nil makes every env: reference ErrNotFound.
	Getenv func(string) string
	// GCPSM serves gcpsm: references; nil makes them ErrInvalid.
	GCPSM GCPSMClient
	// KV serves vault: references; nil makes them ErrInvalid.
	KV KVClient
	// Project returns the project of the request for store: references, when
	// the context was not marked with WithProject.
	Project func(ctx context.Context) string
	// Clock stamps cache expiry; nil is the wall clock.
	Clock clock.Clock
	// CacheTTL defaults to DefaultCacheTTL; negative turns the cache off.
	CacheTTL time.Duration
	// Logger receives vault_* debug lines with a scheme or a secret name and
	// never a reference body or a value. The zero Logger discards them.
	Logger zerolog.Logger
}

type projectKey struct{}

// WithProject marks ctx with the project that store: references resolve in.
func WithProject(ctx context.Context, projectID string) context.Context {
	return context.WithValue(ctx, projectKey{}, projectID)
}

type cacheEntry struct {
	value   string
	expires time.Time
}

// Vault stores encrypted secrets and resolves references to values. It is safe
// for concurrent use.
type Vault struct {
	cfg Config

	// mu guards key, version and canary. Rotate holds it exclusively.
	mu      sync.RWMutex
	key     []byte
	version int
	canary  []byte
	cnonce  []byte

	// cmu guards cache and epoch. epoch grows on every Invalidate and flush, so
	// a Resolve that read a value before one of them cannot cache it afterwards.
	cmu   sync.Mutex
	cache map[string]cacheEntry
	epoch uint64
}

var _ ports.SecretResolver = (*Vault)(nil)

// New builds a Vault. A nil Key is allowed: env:, gcpsm: and vault: references
// still resolve and everything that needs the master key fails with ErrNoKey.
func New(cfg Config) (*Vault, error) {
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.CacheTTL == 0 {
		cfg.CacheTTL = DefaultCacheTTL
	}
	if cfg.KeyVersion <= 0 {
		cfg.KeyVersion = 1
	}
	v := &Vault{cfg: cfg, version: cfg.KeyVersion, cache: map[string]cacheEntry{}}
	if len(cfg.Key) > 0 {
		if err := v.setKey(cfg.Key); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// NewFromEnv builds a Vault whose master key is the value of QA_VAULT_KEY_REF
// (default env:QA_VAULT_MASTER_KEY), resolved through cfg's env, gcpsm and
// vault backends. The reference may not be a store: reference.
func NewFromEnv(ctx context.Context, cfg Config) (*Vault, error) {
	v, err := New(cfg)
	if err != nil {
		return nil, err
	}
	getenv := cfg.Getenv
	if getenv == nil {
		return nil, invalid("%s needs Getenv", EnvKeyRef)
	}
	ref := strings.TrimSpace(getenv(EnvKeyRef))
	if ref == "" {
		ref = DefaultKeyRef
	}
	if raw := strings.TrimSpace(getenv(EnvKeyVersion)); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return nil, invalid("%s must be a positive integer", EnvKeyVersion)
		}
		v.version = n
	}
	if strings.HasPrefix(ref, "store:") {
		return nil, invalid("%s cannot be a store: reference", EnvKeyRef)
	}
	raw, err := v.fetch(ctx, "", ref)
	if err != nil {
		return nil, fmt.Errorf("vault: master key: %w", err)
	}
	registerSecret(raw)
	key, err := ParseKey(raw)
	if err != nil {
		return nil, fmt.Errorf("vault: master key: %w", err)
	}
	if err := v.setKey(key); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *Vault) setKey(key []byte) error {
	ct, nonce, err := seal(key, canaryProject, canaryName, []byte("forge-qa-vault-canary"))
	if err != nil {
		return err
	}
	v.key = append([]byte(nil), key...)
	v.canary, v.cnonce = ct, nonce
	return nil
}

func (v *Vault) project(ctx context.Context) string {
	if p, _ := ctx.Value(projectKey{}).(string); p != "" {
		return p
	}
	if v.cfg.Project != nil {
		return v.cfg.Project(ctx)
	}
	return ""
}

func (v *Vault) log() *zerolog.Logger { return &v.cfg.Logger }

// Resolve returns the value ref names. store: references read the project of
// ctx (WithProject, or Config.Project). The value is registered with the
// redactor before it is returned, and kept for CacheTTL. An unknown reference is
// ErrNotFound; a malformed one is ErrInvalid.
func (v *Vault) Resolve(ctx context.Context, ref string) (string, error) {
	scheme, body, ok := strings.Cut(ref, ":")
	if ref == "" {
		return "", invalid("secret reference is required")
	}
	if !ok || body == "" {
		return "", invalid("secret reference must look like scheme:value")
	}
	project := ""
	cacheKey := ref
	if scheme == "store" {
		if project = v.project(ctx); project == "" {
			return "", invalid("store reference needs a project")
		}
		cacheKey = project + "|" + ref
	}
	val, epoch, ok := v.cached(cacheKey)
	if ok {
		v.log().Debug().Str("event", "vault_resolve").Str("scheme", scheme).Bool("cached", true).Msg("vault_resolve")
		return val, nil
	}
	val, err := v.fetch(ctx, project, ref)
	if err != nil {
		v.log().Debug().Str("event", "vault_resolve_failed").Str("scheme", scheme).Msg("vault_resolve_failed")
		return "", err
	}
	registerSecret(val)
	v.remember(cacheKey, val, epoch)
	v.log().Debug().Str("event", "vault_resolve").Str("scheme", scheme).Bool("cached", false).Msg("vault_resolve")
	return val, nil
}

// fetch reads ref from its backend, without the cache.
func (v *Vault) fetch(ctx context.Context, project, ref string) (string, error) {
	scheme, body, _ := strings.Cut(ref, ":")
	switch scheme {
	case "store":
		return v.readStore(ctx, project, body)
	case "env":
		if v.cfg.Getenv == nil {
			return "", notFound("environment variable")
		}
		val := v.cfg.Getenv(body)
		if val == "" {
			return "", notFound("environment variable")
		}
		return val, nil
	case "gcpsm":
		if v.cfg.GCPSM == nil {
			return "", invalid("gcpsm references are not configured")
		}
		return v.cfg.GCPSM.Access(ctx, body)
	case "vault":
		if v.cfg.KV == nil {
			return "", invalid("vault references are not configured")
		}
		path, key, ok := strings.Cut(body, "#")
		if !ok || path == "" || key == "" {
			return "", invalid("vault reference must look like vault:<path#key>")
		}
		return v.cfg.KV.Read(ctx, path, key)
	default:
		return "", invalid("unknown reference scheme %q", scheme)
	}
}

func (v *Vault) readStore(ctx context.Context, project, name string) (string, error) {
	if v.cfg.Store == nil {
		return "", notFound("secret " + name)
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.key == nil {
		return "", ErrNoKey
	}
	row, err := v.cfg.Store.Get(ctx, project, name)
	if err != nil {
		return "", err
	}
	plain, err := open(v.key, row.ProjectID, row.Name, row.Ciphertext, row.Nonce)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// cached returns the live cache entry for key. It also returns the cache epoch
// read under the same lock, to be handed to remember after a fetch.
func (v *Vault) cached(key string) (val string, epoch uint64, ok bool) {
	v.cmu.Lock()
	defer v.cmu.Unlock()
	e, found := v.cache[key]
	if !found {
		return "", v.epoch, false
	}
	if !v.cfg.Clock.Now().Before(e.expires) {
		delete(v.cache, key)
		return "", v.epoch, false
	}
	return e.value, v.epoch, true
}

// remember caches val unless the cache was invalidated since epoch was read:
// the value may then be the one Store or Delete just replaced.
func (v *Vault) remember(key, val string, epoch uint64) {
	if v.cfg.CacheTTL < 0 {
		return
	}
	v.cmu.Lock()
	defer v.cmu.Unlock()
	if v.epoch != epoch {
		return
	}
	v.cache[key] = cacheEntry{value: val, expires: v.cfg.Clock.Now().Add(v.cfg.CacheTTL)}
}

// Invalidate drops the cached value of store:<name> in project.
func (v *Vault) Invalidate(project, name string) {
	v.cmu.Lock()
	defer v.cmu.Unlock()
	v.epoch++
	delete(v.cache, project+"|store:"+name)
}

func (v *Vault) flush() {
	v.cmu.Lock()
	defer v.cmu.Unlock()
	v.epoch++
	v.cache = map[string]cacheEntry{}
}

// ValidateName reports whether name can name a stored secret: 1 to 128
// letters, digits, dot, dash or underscore, starting with a letter or digit.
func ValidateName(name string) error {
	if !nameRE.MatchString(name) {
		return invalid("secret name must be 1-128 letters, digits, '.', '-' or '_' and start with a letter or digit")
	}
	return nil
}

// Store seals value under the master key and writes it as name in project,
// replacing a previous value. It returns the name and write time; the value is
// not echoed anywhere.
func (v *Vault) Store(ctx context.Context, project, name, value string) (Entry, error) {
	if project == "" {
		return Entry{}, invalid("project is required")
	}
	if err := ValidateName(name); err != nil {
		return Entry{}, err
	}
	if value == "" {
		return Entry{}, invalid("secret value is required")
	}
	if len(value) > maxValueBytes {
		return Entry{}, invalid("secret value is larger than %d bytes", maxValueBytes)
	}
	if v.cfg.Store == nil {
		return Entry{}, invalid("vault has no store")
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.key == nil {
		return Entry{}, ErrNoKey
	}
	ct, nonce, err := seal(v.key, project, name, []byte(value))
	if err != nil {
		return Entry{}, err
	}
	at, err := v.cfg.Store.Put(ctx, Row{ProjectID: project, Name: name, Ciphertext: ct, Nonce: nonce, KeyVersion: v.version})
	if err != nil {
		return Entry{}, err
	}
	registerSecret(value)
	v.Invalidate(project, name)
	v.log().Debug().Str("event", "vault_store").Str("project_id", project).Str("secret", name).Msg("vault_store")
	return Entry{Name: name, CreatedAt: at}, nil
}

// Delete removes name from project. It returns ErrNotFound when there is no
// such secret and an *InUseError when a connector or notification refers to it.
func (v *Vault) Delete(ctx context.Context, project, name string) error {
	if v.cfg.Store == nil {
		return notFound("secret " + name)
	}
	if err := v.cfg.Store.Delete(ctx, project, name); err != nil {
		return err
	}
	v.Invalidate(project, name)
	v.log().Debug().Str("event", "vault_delete").Str("project_id", project).Str("secret", name).Msg("vault_delete")
	return nil
}

// List returns the names and write times of the project's secrets, never values.
func (v *Vault) List(ctx context.Context, project string) ([]Entry, error) {
	if v.cfg.Store == nil {
		return []Entry{}, nil
	}
	return v.cfg.Store.List(ctx, project)
}

// Rotate re-encrypts every stored secret under newKey, one key version higher,
// in one atomic step, then switches the vault to newKey. When any row does not
// open with the current key nothing changes. Afterwards the old key can no
// longer decrypt anything; the operator must point QA_VAULT_KEY_REF at the new
// key and set QA_VAULT_KEY_VERSION to the returned version. It returns the
// number of rows rewritten and the new version.
func (v *Vault) Rotate(ctx context.Context, newKey []byte) (rows, version int, err error) {
	if len(newKey) != KeySize {
		return 0, 0, invalid("master key must be %d bytes, got %d", KeySize, len(newKey))
	}
	if v.cfg.Store == nil {
		return 0, 0, invalid("vault has no store")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return 0, 0, ErrNoKey
	}
	oldKey := v.key
	rows, err = v.cfg.Store.Rewrap(ctx, func(r Row) (Row, error) {
		plain, err := open(oldKey, r.ProjectID, r.Name, r.Ciphertext, r.Nonce)
		if err != nil {
			return Row{}, fmt.Errorf("%w (%s)", err, r.Name)
		}
		r.Ciphertext, r.Nonce, err = seal(newKey, r.ProjectID, r.Name, plain)
		if err != nil {
			return Row{}, err
		}
		r.KeyVersion++
		return r, nil
	})
	if err != nil {
		return 0, 0, err
	}
	if err := v.setKey(newKey); err != nil {
		return rows, 0, err
	}
	v.version++
	v.flush()
	v.log().Debug().Str("event", "vault_rotate").Int("rows", rows).Int("key_version", v.version).Msg("vault_rotate")
	return rows, v.version, nil
}

// KeyVersion is the version stamped on new rows.
func (v *Vault) KeyVersion() int {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.version
}

// Check is the readiness check "vault": the canary sealed at startup must open
// with the master key, and a store that can be pinged must answer.
func (v *Vault) Check(ctx context.Context) error {
	v.mu.RLock()
	key, ct, nonce := v.key, v.canary, v.cnonce
	v.mu.RUnlock()
	if key == nil {
		return ErrNoKey
	}
	if _, err := open(key, canaryProject, canaryName, ct, nonce); err != nil {
		return err
	}
	if p, ok := v.cfg.Store.(interface{ Ping(context.Context) error }); ok {
		if err := p.Ping(ctx); err != nil {
			return errors.New("vault: store is unreachable")
		}
	}
	return nil
}
