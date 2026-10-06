package bus

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	dapr "github.com/dapr/go-sdk/client"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	// DefaultComponent is the Dapr pub/sub component name when QA_BUS_COMPONENT is unset.
	DefaultComponent = "qa-bus"
	// EnvComponent names the environment variable that overrides the component.
	EnvComponent = "QA_BUS_COMPONENT"

	cloudEventsContentType = "application/cloudevents+json"
)

// Publisher sends events to the bus.
type Publisher interface {
	// Publish validates, redacts and sends evt. It returns ErrUnknownType,
	// ErrForbiddenKey, ErrMissingKey or ErrMissingSubject without sending
	// anything when the event is not allowed.
	Publish(ctx context.Context, evt Event) error
}

// Component returns the pub/sub component name from QA_BUS_COMPONENT, or
// DefaultComponent when it is empty.
func Component(getenv func(string) string) string {
	if v := getenv(EnvComponent); v != "" {
		return v
	}
	return DefaultComponent
}

// pubsubClient is the part of the Dapr SDK client DaprPublisher uses.
type pubsubClient interface {
	PublishEvent(ctx context.Context, pubsubName, topicName string, data interface{}, opts ...dapr.PublishEventOption) error
}

// PublisherOption tunes NewDaprPublisher.
type PublisherOption func(*DaprPublisher)

// WithComponent sets the Dapr pub/sub component name.
func WithComponent(name string) PublisherOption {
	return func(p *DaprPublisher) { p.component = name }
}

// WithPublisherMetrics sets where forgeqa_bus_published_total goes.
func WithPublisherMetrics(m Metrics) PublisherOption {
	return func(p *DaprPublisher) { p.metrics = m }
}

// WithPublisherClock sets the clock that stamps the envelope time.
func WithPublisherClock(c clock.Clock) PublisherOption {
	return func(p *DaprPublisher) { p.builder.clock = c }
}

// WithPublisherLogger sets the logger for refused and failed publishes.
func WithPublisherLogger(l zerolog.Logger) PublisherOption {
	return func(p *DaprPublisher) { p.logger = l }
}

// withClientFactory replaces the lazy Dapr client; tests use it.
func withClientFactory(f func() (pubsubClient, error)) PublisherOption {
	return func(p *DaprPublisher) { p.newClient = f }
}

// DaprPublisher publishes CloudEvents through the Dapr sidecar (go-sdk gRPC
// client on DAPR_GRPC_PORT). The sidecar connection is opened on the first
// Publish, so a process can start before its sidecar is ready.
type DaprPublisher struct {
	component string
	builder   envelopeBuilder
	metrics   Metrics
	logger    zerolog.Logger

	mu        sync.Mutex
	client    pubsubClient
	newClient func() (pubsubClient, error)
}

// NewDaprPublisher returns a publisher whose envelopes carry source
// forge-qa/<cmd>, for example NewDaprPublisher("qa-api").
func NewDaprPublisher(cmd string, opts ...PublisherOption) *DaprPublisher {
	p := &DaprPublisher{
		component: DefaultComponent,
		builder:   newEnvelopeBuilder(cmd, nil),
		metrics:   noopMetrics{},
		logger:    qalog.New(cmd, "bus"),
		newClient: func() (pubsubClient, error) { return dapr.NewClient() },
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Publish builds the envelope, refuses what the catalog or the redaction guard
// forbids, and sends the event to the topic named by its type.
func (p *DaprPublisher) Publish(ctx context.Context, evt Event) error {
	env, err := p.builder.build(evt)
	if err != nil {
		ev := p.logger.Warn().Str("event_type", evt.Type).Err(err)
		if path, ok := ForbiddenKeyPath(err); ok {
			ev = ev.Str("key", path)
		}
		ev.Msg("bus publish refused")
		return err
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("bus: encode envelope: %w", err)
	}
	c, err := p.sidecar()
	if err != nil {
		return err
	}
	if err := c.PublishEvent(ctx, p.component, env.Type, raw, dapr.PublishEventWithContentType(cloudEventsContentType)); err != nil {
		p.logger.Error().Str("event_type", env.Type).Str("event_id", env.ID).Err(err).Msg("bus publish failed")
		return fmt.Errorf("bus: publish %s: %w", env.Type, err)
	}
	p.metrics.Inc(MetricPublished, "type", env.Type)
	return nil
}

func (p *DaprPublisher) sidecar() (pubsubClient, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil {
		return p.client, nil
	}
	c, err := p.newClient()
	if err != nil {
		return nil, fmt.Errorf("bus: connect to dapr sidecar: %w", err)
	}
	p.client = c
	return c, nil
}
