package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Idempotency limits and names.
const (
	// HeaderIdempotencyKey carries the client's key on a creating POST.
	HeaderIdempotencyKey = "Idempotency-Key"
	// HeaderIdempotentReplayed is "true" on a response served from the store.
	HeaderIdempotentReplayed = "Idempotent-Replayed"
	// IdempotencyTTL is how long a stored response can be replayed.
	IdempotencyTTL = 24 * time.Hour

	maxIdempotencyKeyLen   = 255
	maxIdempotentBodyBytes = 8 << 20
	maxStoredResponseBytes = 1 << 20
)

// storedHeaders are the response headers kept with a stored response.
var storedHeaders = []string{"Content-Type", "Location"}

// IdempotencyEntry is a stored first response.
type IdempotencyEntry struct {
	// BodySHA fingerprints the request: method, path and body.
	BodySHA string
	// Status is the status of the first response.
	Status int
	// Header holds the stored headers (Content-Type, Location).
	Header map[string]string
	// Body is the body of the first response.
	Body []byte
	// CreatedAt is when the response was stored.
	CreatedAt time.Time
}

// IdempotencyStore keeps first responses by (project, key) for IdempotencyTTL.
type IdempotencyStore interface {
	// Get returns the live entry of (projectID, key), or false when there is none
	// or it is older than IdempotencyTTL.
	Get(ctx context.Context, projectID, key string) (IdempotencyEntry, bool, error)
	// Put stores e unless a live entry of (projectID, key) exists already.
	Put(ctx context.Context, projectID, key string, e IdempotencyEntry) error
}

// Idempotency replays creating POSTs. A POST with an Idempotency-Key header
// inside a project is fingerprinted by method, path and body. The first
// request runs the handler, and a 2xx response is stored. Within 24 hours the
// same key with the same fingerprint gets the stored status, headers and body
// back with Idempotent-Replayed: true and the handler does not run; the same
// key with a different fingerprint is 409 {"code":"idempotency_conflict"}.
// Responses that are not 2xx are not stored, so a failed attempt can be retried.
// Requests of one process that share a key are serialized, so a retry racing
// the first attempt waits for it and replays.
//
// The middleware does nothing for other methods, for a request without the
// header, and for a request outside a project (no ProjectFrom), because the
// store is scoped by project.
func Idempotency(store IdempotencyStore) func(http.Handler) http.Handler {
	locks := &keyedMutex{m: map[string]*keyedEntry{}}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(HeaderIdempotencyKey)
			projectID := ProjectFrom(r.Context())
			if r.Method != http.MethodPost || key == "" || projectID == "" {
				next.ServeHTTP(w, r)
				return
			}
			if len(key) > maxIdempotencyKeyLen {
				httpx.WriteError(w, http.StatusBadRequest, httpx.CodeBadRequest, "Idempotency-Key is too long")
				return
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, maxIdempotentBodyBytes+1))
			if err != nil || len(body) > maxIdempotentBodyBytes {
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, httpx.CodePayloadTooLarge, "request body is too large")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			sha := fingerprint(r, body)

			unlock := locks.lock(projectID + "\x00" + key)
			defer unlock()

			entry, found, err := store.Get(r.Context(), projectID, key)
			if err != nil {
				storeFailure(w, r, "idempotency_get_failed", err)
				return
			}
			if found {
				if entry.BodySHA != sha {
					httpx.WriteError(w, http.StatusConflict, httpx.CodeIdempotencyConflict, "this Idempotency-Key was used with a different request")
					return
				}
				replay(w, entry)
				return
			}

			rec := &recorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			if rec.status < 200 || rec.status > 299 || rec.overflow {
				return
			}
			stored := IdempotencyEntry{BodySHA: sha, Status: rec.status, Header: map[string]string{}, Body: rec.body.Bytes()}
			for _, h := range storedHeaders {
				if v := w.Header().Get(h); v != "" {
					stored.Header[h] = v
				}
			}
			if err := store.Put(r.Context(), projectID, key, stored); err != nil {
				l := log.FromCtx(r.Context())
				l.Error().Err(err).Msg("idempotency_put_failed")
			}
		})
	}
}

func fingerprint(r *http.Request, body []byte) string {
	h := sha256.New()
	h.Write([]byte(r.Method))
	h.Write([]byte{'\n'})
	h.Write([]byte(r.URL.Path))
	h.Write([]byte{'\n'})
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

func storeFailure(w http.ResponseWriter, r *http.Request, event string, err error) {
	l := log.FromCtx(r.Context())
	l.Error().Err(err).Msg(event)
	httpx.WriteError(w, http.StatusInternalServerError, httpx.CodeInternal, "internal error")
}

func replay(w http.ResponseWriter, e IdempotencyEntry) {
	for k, v := range e.Header {
		w.Header().Set(k, v)
	}
	w.Header().Set(HeaderIdempotentReplayed, "true")
	w.WriteHeader(e.Status)
	_, _ = w.Write(e.Body)
}

// recorder passes a response through and keeps a copy of its status and body.
type recorder struct {
	http.ResponseWriter
	status   int
	body     bytes.Buffer
	overflow bool
}

func (c *recorder) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
	c.ResponseWriter.WriteHeader(status)
}

func (c *recorder) Write(p []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	if !c.overflow {
		if c.body.Len()+len(p) > maxStoredResponseBytes {
			c.overflow = true
			c.body.Reset()
		} else {
			c.body.Write(p)
		}
	}
	return c.ResponseWriter.Write(p)
}

func (c *recorder) Unwrap() http.ResponseWriter { return c.ResponseWriter }

type keyedEntry struct {
	mu   sync.Mutex
	refs int
}

// keyedMutex is a mutex per string key that frees a key when nobody waits on it.
type keyedMutex struct {
	mu sync.Mutex
	m  map[string]*keyedEntry
}

func (k *keyedMutex) lock(key string) (unlock func()) {
	k.mu.Lock()
	e := k.m[key]
	if e == nil {
		e = &keyedEntry{}
		k.m[key] = e
	}
	e.refs++
	k.mu.Unlock()
	e.mu.Lock()
	return func() {
		e.mu.Unlock()
		k.mu.Lock()
		e.refs--
		if e.refs == 0 {
			delete(k.m, key)
		}
		k.mu.Unlock()
	}
}

// MemoryIdempotencyStore keeps responses in memory, for local runs and tests.
type MemoryIdempotencyStore struct {
	// Now is the clock; nil means time.Now.
	Now func() time.Time

	mu sync.Mutex
	m  map[string]IdempotencyEntry
}

func (s *MemoryIdempotencyStore) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Get implements IdempotencyStore.
func (s *MemoryIdempotencyStore) Get(_ context.Context, projectID, key string) (IdempotencyEntry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[projectID+"\x00"+key]
	if !ok || s.now().Sub(e.CreatedAt) >= IdempotencyTTL {
		return IdempotencyEntry{}, false, nil
	}
	return e, true, nil
}

// Put implements IdempotencyStore.
func (s *MemoryIdempotencyStore) Put(_ context.Context, projectID, key string, e IdempotencyEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]IdempotencyEntry{}
	}
	k := projectID + "\x00" + key
	if old, ok := s.m[k]; ok && s.now().Sub(old.CreatedAt) < IdempotencyTTL {
		return nil
	}
	e.CreatedAt = s.now()
	s.m[k] = e
	return nil
}

// DBIdempotencyStore is the store over qa_idempotency_keys
// (db/migrations/006_idempotency.sql). Rows are read and written under the
// caller's tenant, so a key of one tenant is invisible to every other.
type DBIdempotencyStore struct {
	db *db.DB
}

// NewDBIdempotencyStore returns a store that works through d.
func NewDBIdempotencyStore(d *db.DB) *DBIdempotencyStore { return &DBIdempotencyStore{db: d} }

// storedResponse is the JSONB form of the response column.
type storedResponse struct {
	Header map[string]string `json:"headers"`
	Body   []byte            `json:"body"`
}

// Get implements IdempotencyStore.
func (s *DBIdempotencyStore) Get(ctx context.Context, projectID, key string) (IdempotencyEntry, bool, error) {
	claims, ok := ClaimsFrom(ctx)
	if !ok {
		return IdempotencyEntry{}, false, errors.New("auth: idempotency store needs claims on the context")
	}
	var row models.IdempotencyKey
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND key = ? AND created_at > now() - make_interval(secs => ?)",
			projectID, key, IdempotencyTTL.Seconds()).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return IdempotencyEntry{}, false, nil
	}
	if err != nil {
		return IdempotencyEntry{}, false, fmt.Errorf("auth: read idempotency key: %w", err)
	}
	var resp storedResponse
	if err := json.Unmarshal(row.Response, &resp); err != nil {
		return IdempotencyEntry{}, false, fmt.Errorf("auth: decode stored response: %w", err)
	}
	return IdempotencyEntry{BodySHA: row.BodySHA, Status: row.Status, Header: resp.Header, Body: resp.Body, CreatedAt: row.CreatedAt}, true, nil
}

// Put implements IdempotencyStore. An expired row of the same key is replaced;
// a live one is kept.
func (s *DBIdempotencyStore) Put(ctx context.Context, projectID, key string, e IdempotencyEntry) error {
	claims, ok := ClaimsFrom(ctx)
	if !ok {
		return errors.New("auth: idempotency store needs claims on the context")
	}
	payload, err := json.Marshal(storedResponse{Header: e.Header, Body: e.Body})
	if err != nil {
		return fmt.Errorf("auth: encode stored response: %w", err)
	}
	row := models.IdempotencyKey{ProjectID: projectID, Key: key, BodySHA: e.BodySHA, Status: e.Status, Response: payload}
	err = s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "project_id"}, {Name: "key"}},
			DoUpdates: clause.AssignmentColumns([]string{"body_sha", "status", "response", "created_at"}),
			Where: clause.Where{Exprs: []clause.Expression{
				clause.Expr{SQL: "qa_idempotency_keys.created_at <= now() - make_interval(secs => ?)", Vars: []any{IdempotencyTTL.Seconds()}},
			}},
		}).Create(&row).Error
	})
	if err != nil {
		return fmt.Errorf("auth: store idempotency key: %w", err)
	}
	return nil
}
