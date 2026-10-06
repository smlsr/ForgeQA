package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Message is one notification a Notifier recorded.
type Message struct {
	ProjectID string
	Event     string
	Payload   map[string]any
}

// Notifier records every message it is asked to send.
type Notifier struct {
	base
	messages []Message
}

var _ ports.Notifier = (*Notifier)(nil)

// NewNotifier returns a notifier with no messages.
func NewNotifier() *Notifier { return &Notifier{} }

// Send implements ports.Notifier.
func (f *Notifier) Send(_ context.Context, projectID, event string, payload map[string]any) error {
	unlock, err := f.begin("Send", projectID, event)
	if err != nil {
		return err
	}
	defer unlock()
	if event == "" {
		return fmt.Errorf("%w: event is required", ports.ErrInvalid)
	}
	f.messages = append(f.messages, Message{ProjectID: projectID, Event: event, Payload: payload})
	return nil
}

// Messages returns every message sent, in order.
func (f *Notifier) Messages() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.messages...)
}
