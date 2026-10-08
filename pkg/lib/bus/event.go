package bus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	// SpecVersion is the CloudEvents version of every envelope.
	SpecVersion = "1.0"
	// DataContentType is the media type of every envelope's data.
	DataContentType = "application/json"
	// SourcePrefix starts every envelope source; the process name follows.
	SourcePrefix = "forge-qa/"
)

var (
	// ErrUnknownType is returned for an event type that is not in Catalog.
	ErrUnknownType = errors.New("bus: unknown type")
	// ErrForbiddenKey is returned when event data holds a key that names a
	// secret, a prompt, a completion or raw bytes.
	ErrForbiddenKey = errors.New("bus: forbidden key")
	// ErrMissingKey is returned when event data lacks a key the Catalog requires.
	ErrMissingKey = errors.New("bus: missing data key")
	// ErrMissingSubject is returned when an event has no subject and its data
	// has none of runId, projectId or queueId to derive one from.
	ErrMissingSubject = errors.New("bus: missing subject")
	// ErrInvalidData is returned when event data cannot be encoded as a JSON object.
	ErrInvalidData = errors.New("bus: invalid data")
)

var forbiddenKey = regexp.MustCompile(`(?i)authorization|secret|token|prompt|completion|bytes`)

// subjectKeys are the data keys a subject is derived from, in order.
var subjectKeys = []string{"runId", "projectId", "queueId"}

// Event is what a caller publishes. Type must be a key of Catalog.
type Event struct {
	// Type is the CloudEvents type and the topic, for example TypeRunStarted.
	Type string
	// Subject is the run, project or queue the event is about. Empty means
	// the first of runId, projectId and queueId found in Data.
	Subject string
	// Data is the payload: object keys only, never tokens, prompts or bytes.
	Data map[string]any
}

// CloudEvent is the CloudEvents 1.0 envelope as it travels on the bus.
type CloudEvent struct {
	SpecVersion     string         `json:"specversion"`
	ID              string         `json:"id"`
	Source          string         `json:"source"`
	Type            string         `json:"type"`
	Subject         string         `json:"subject,omitempty"`
	Time            time.Time      `json:"time"`
	DataContentType string         `json:"datacontenttype"`
	Data            map[string]any `json:"data"`
}

// DecodeData copies the event data into v, which must be a pointer to a struct
// or map with matching json tags.
func (e CloudEvent) DecodeData(v any) error {
	raw, err := json.Marshal(e.Data)
	if err != nil {
		return fmt.Errorf("bus: encode data: %w", err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("bus: decode data: %w", err)
	}
	return nil
}

// decodeCloudEvent parses and checks an envelope received from the sidecar.
// Numbers stay json.Number so large integers keep their digits.
func decodeCloudEvent(raw []byte) (CloudEvent, error) {
	var evt CloudEvent
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&evt); err != nil {
		return CloudEvent{}, fmt.Errorf("bus: decode envelope: %w", err)
	}
	switch {
	case evt.SpecVersion != SpecVersion:
		return CloudEvent{}, fmt.Errorf("bus: envelope specversion %q, want %s", evt.SpecVersion, SpecVersion)
	case evt.ID == "":
		return CloudEvent{}, errors.New("bus: envelope has no id")
	case evt.Type == "":
		return CloudEvent{}, errors.New("bus: envelope has no type")
	}
	return evt, nil
}

type forbiddenKeyError struct{ path string }

func (e *forbiddenKeyError) Error() string        { return ErrForbiddenKey.Error() }
func (e *forbiddenKeyError) Is(target error) bool { return target == ErrForbiddenKey }

// KeyPath is the dotted path of the refused key, for logs. It is never a value.
func (e *forbiddenKeyError) KeyPath() string { return e.path }

// ForbiddenKeyPath returns the path of the key that made err an
// ErrForbiddenKey, for example "context.authorization".
func ForbiddenKeyPath(err error) (string, bool) {
	var fk *forbiddenKeyError
	if errors.As(err, &fk) {
		return fk.path, true
	}
	return "", false
}

// envelopeBuilder turns an Event into a validated, redacted CloudEvent. It is
// shared by DaprPublisher and FakeBus so both refuse the same events.
type envelopeBuilder struct {
	source string
	clock  clock.Clock
	newID  func() string
}

func newEnvelopeBuilder(cmd string, clk clock.Clock) envelopeBuilder {
	if clk == nil {
		clk = clock.Real{}
	}
	return envelopeBuilder{source: SourcePrefix + cmd, clock: clk, newID: ids.New}
}

func (b envelopeBuilder) build(evt Event) (CloudEvent, error) {
	spec, ok := Catalog[evt.Type]
	if !ok {
		return CloudEvent{}, ErrUnknownType
	}
	data, err := normalize(evt.Data)
	if err != nil {
		return CloudEvent{}, err
	}
	if path, bad := findForbidden("", data); bad {
		return CloudEvent{}, &forbiddenKeyError{path: path}
	}
	for _, key := range spec.Required {
		if _, present := data[key]; !present {
			return CloudEvent{}, fmt.Errorf("%w: %s requires %q", ErrMissingKey, evt.Type, key)
		}
	}
	subject := evt.Subject
	if subject == "" {
		subject = deriveSubject(data)
	}
	if subject == "" {
		return CloudEvent{}, ErrMissingSubject
	}
	return CloudEvent{
		SpecVersion:     SpecVersion,
		ID:              b.newID(),
		Source:          b.source,
		Type:            evt.Type,
		Subject:         subject,
		Time:            b.clock.Now().UTC(),
		DataContentType: DataContentType,
		Data:            redact.Map(data),
	}, nil
}

// normalize round-trips data through JSON so every nested value is a
// map[string]any, []any, string, bool, json.Number or nil. redact and the key
// walk only see those shapes, so a typed slice or struct cannot hide a secret.
func normalize(data map[string]any) (map[string]any, error) {
	if data == nil {
		return map[string]any{}, nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidData, err)
	}
	var out map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidData, err)
	}
	return out, nil
}

func findForbidden(prefix string, v any) (string, bool) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			path := k
			if prefix != "" {
				path = prefix + "." + k
			}
			if forbiddenKey.MatchString(k) {
				return path, true
			}
			if p, bad := findForbidden(path, x[k]); bad {
				return p, true
			}
		}
	case []any:
		for _, e := range x {
			if p, bad := findForbidden(prefix, e); bad {
				return p, true
			}
		}
	}
	return "", false
}

func deriveSubject(data map[string]any) string {
	for _, k := range subjectKeys {
		if s, ok := data[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}
