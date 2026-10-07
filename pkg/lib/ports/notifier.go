package ports

import "context"

// Notifier sends project notifications (Slack, Teams, email, webhook) with
// redaction applied. A project with no matching channel is not an error.
type Notifier interface {
	// Send delivers event with payload to the channels the project configured. An
	// empty event returns ErrInvalid.
	Send(ctx context.Context, projectID, event string, payload map[string]any) error
}
