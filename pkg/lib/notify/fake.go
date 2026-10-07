package notify

import (
	"context"
	"fmt"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Sent is one notification a Fake recorded, as a channel would have received
// it: only the allow-listed keys, redacted.
type Sent struct {
	ProjectID string
	Event     string
	Payload   map[string]any
}

// Fake is a ports.Notifier for other packages' tests. It applies the same
// event name normalisation, allow-list and redaction as Notifier and records
// the result instead of delivering it. It accepts events it has no template
// for and records their payload redacted but whole.
type Fake struct {
	mu   sync.Mutex
	sent []Sent
}

var _ ports.Notifier = (*Fake)(nil)

// NewFake returns a Fake with nothing recorded.
func NewFake() *Fake { return &Fake{} }

// Send implements ports.Notifier.
func (f *Fake) Send(_ context.Context, projectID, event string, payload map[string]any) error {
	event = normalizeEvent(event)
	if event == "" {
		return fmt.Errorf("%w: event is required", ports.ErrInvalid)
	}
	clean := redact.Map(payload)
	if keys, ok := allowed[event]; ok && event != eventRateLimited {
		kept := make(map[string]any, len(keys))
		for _, k := range keys {
			if v, present := clean[k]; present {
				kept[k] = v
			}
		}
		clean = kept
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, Sent{ProjectID: projectID, Event: event, Payload: clean})
	return nil
}

// Sent returns every recorded notification, in order.
func (f *Fake) Sent() []Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Sent(nil), f.sent...)
}
