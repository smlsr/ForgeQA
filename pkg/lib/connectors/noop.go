package connectors

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// WouldWrite is one write a LoggingNoopTracker skipped. Bodies are never kept,
// only their SHA-256, so the sink is safe to put in a bundle.
type WouldWrite struct {
	Method  string `json:"method"`
	Key     string `json:"key,omitempty"`
	Marker  string `json:"marker,omitempty"`
	BodySHA string `json:"bodySha,omitempty"`
	// Detail names the non-secret argument of the call: the transition, the
	// attachment, the labels or the field keys.
	Detail string `json:"detail,omitempty"`
}

// Sink collects the writes a LoggingNoopTracker would have made. The run bundle
// reads it when the run ends.
type Sink interface {
	// Record stores one skipped write.
	Record(w WouldWrite)
}

// MemorySink is a Sink that keeps entries in order.
type MemorySink struct {
	mu      sync.Mutex
	entries []WouldWrite
}

// NewMemorySink returns an empty sink.
func NewMemorySink() *MemorySink { return &MemorySink{} }

// Record implements Sink.
func (s *MemorySink) Record(w WouldWrite) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, w)
}

// Entries returns a copy of the recorded writes.
func (s *MemorySink) Entries() []WouldWrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]WouldWrite(nil), s.entries...)
}

// Reset drops every entry.
func (s *MemorySink) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = nil
}

// LoggingNoopTracker is the tracker of a project without a tracker connector
// (a ticketless run). Reads find nothing; every write is logged as "would write",
// recorded in the sink and answered with a deterministic id so a retried stage
// stays idempotent.
type LoggingNoopTracker struct {
	sink Sink
	now  func() time.Time
	mu   sync.Mutex
	seq  int
}

var _ ports.Tracker = (*LoggingNoopTracker)(nil)

// NewLoggingNoopTracker returns a no-op tracker that records into sink. A nil
// sink discards the records but still logs.
func NewLoggingNoopTracker(sink Sink) *LoggingNoopTracker {
	return &LoggingNoopTracker{sink: sink, now: time.Now}
}

func (n *LoggingNoopTracker) record(ctx context.Context, w WouldWrite) {
	if n.sink != nil {
		n.sink.Record(w)
	}
	lg := log.FromCtx(ctx)
	lg.Info().Str("method", w.Method).Str("key", w.Key).Str("marker", w.Marker).Str("body_sha", w.BodySHA).Msg("connector_noop_would_write")
}

func bodySHA(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func sha(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		_, _ = io.WriteString(h, p)
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// GetIssue always returns ErrNotFound: there is no tracker to read.
func (n *LoggingNoopTracker) GetIssue(_ context.Context, key string) (common.RawIssue, error) {
	return common.RawIssue{}, fmt.Errorf("%w: issue %s (no tracker connector)", ports.ErrNotFound, key)
}

// UpsertComment records the write and returns an id derived from key and marker.
func (n *LoggingNoopTracker) UpsertComment(ctx context.Context, key, marker, body string) (string, error) {
	n.record(ctx, WouldWrite{Method: "UpsertComment", Key: key, Marker: marker, BodySHA: bodySHA(body)})
	return "noop-" + sha(key, marker)[:12], nil
}

// UpdateDescription records the write.
func (n *LoggingNoopTracker) UpdateDescription(ctx context.Context, key, markdown string) error {
	n.record(ctx, WouldWrite{Method: "UpdateDescription", Key: key, BodySHA: bodySHA(markdown)})
	return nil
}

// SetLabels records the write.
func (n *LoggingNoopTracker) SetLabels(ctx context.Context, key string, add, remove []string) error {
	n.record(ctx, WouldWrite{Method: "SetLabels", Key: key, Detail: "+" + strings.Join(add, ",+") + " -" + strings.Join(remove, ",-")})
	return nil
}

// SetFields records the field keys, not their values.
func (n *LoggingNoopTracker) SetFields(ctx context.Context, key string, fields map[string]any) error {
	n.record(ctx, WouldWrite{Method: "SetFields", Key: key, Detail: fieldKeys(fields)})
	return nil
}

// Transition records the write.
func (n *LoggingNoopTracker) Transition(ctx context.Context, key, name string) error {
	n.record(ctx, WouldWrite{Method: "Transition", Key: key, Detail: name})
	return nil
}

// AddAttachment records the name and the SHA-256 of the content.
func (n *LoggingNoopTracker) AddAttachment(ctx context.Context, key, name string, r io.Reader) error {
	h := sha256.New()
	if r != nil {
		if _, err := io.Copy(h, r); err != nil {
			return fmt.Errorf("connectors: read attachment %s: %w", name, err)
		}
	}
	n.record(ctx, WouldWrite{Method: "AddAttachment", Key: key, BodySHA: hex.EncodeToString(h.Sum(nil)), Detail: name})
	return nil
}

// CreateSubtask records the write. The key is derived from the parent and
// fields["forgeTaskId"], so the same task id gives the same key.
func (n *LoggingNoopTracker) CreateSubtask(ctx context.Context, parent string, fields map[string]any) (string, error) {
	n.record(ctx, WouldWrite{Method: "CreateSubtask", Key: parent, Detail: fieldKeys(fields)})
	if id, ok := fields["forgeTaskId"].(string); ok && id != "" {
		return "NOOP-" + sha(parent, id)[:8], nil
	}
	return n.next(), nil
}

// CreateIssue records the write and returns the next NOOP key.
func (n *LoggingNoopTracker) CreateIssue(ctx context.Context, fields map[string]any) (string, error) {
	n.record(ctx, WouldWrite{Method: "CreateIssue", Detail: fieldKeys(fields)})
	return n.next(), nil
}

func (n *LoggingNoopTracker) next() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.seq++
	return fmt.Sprintf("NOOP-%d", n.seq)
}

// ListComments returns no comments.
func (n *LoggingNoopTracker) ListComments(context.Context, string, time.Time) ([]common.IssueComment, error) {
	return nil, nil
}

// Search returns no issues.
func (n *LoggingNoopTracker) Search(context.Context, string) ([]common.RawIssue, error) {
	return nil, nil
}

// Probe reports OK: nothing to authenticate against.
func (n *LoggingNoopTracker) Probe(context.Context) (common.ConnectorProbe, error) {
	return common.ConnectorProbe{OK: true, Detail: "logging no-op tracker"}, nil
}

func fieldKeys(fields map[string]any) string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}
