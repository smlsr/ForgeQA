package notify

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"

	notifytemplates "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/notify"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

// Config keys (docs/technical/contracts/CONFIG-KEYS.md).
const (
	EnvConsoleBaseURL     = "QA_CONSOLE_BASE_URL"
	EnvSlackWebhookRef    = "QA_SLACK_WEBHOOK_REF"
	EnvTeamsWebhookRef    = "QA_TEAMS_WEBHOOK_REF"
	EnvSMTPHost           = "QA_SMTP_HOST"
	EnvSMTPPort           = "QA_SMTP_PORT"
	EnvSMTPUserRef        = "QA_SMTP_USER_REF"
	EnvSMTPPassRef        = "QA_SMTP_PASS_REF"
	EnvSMTPFrom           = "QA_SMTP_FROM"
	EnvWebhookSecretRef   = "QA_NOTIFY_WEBHOOK_SECRET_REF"
	defaultConsoleBaseURL = "http://localhost:3100"
	defaultSlackRef       = "store:slack"
	defaultTeamsRef       = "store:teams"
	defaultWebhookSecret  = "store:notify-webhook"
	defaultSMTPPort       = 587
	defaultSMTPFrom       = "forge-qa@localhost"
	defaultMaxRetries     = 3
	defaultRetryDelay     = 500 * time.Millisecond
	logModule             = "notify"
	logService            = "forge-qa"
)

// Config tunes a Notifier. The zero value, after ConfigFromEnv fills the
// keys, is usable; every field has a default.
type Config struct {
	// ConsoleBaseURL prefixes every deep link. Default http://localhost:3100.
	ConsoleBaseURL string
	// SlackWebhookRef and TeamsWebhookRef are the secret references used when a
	// row has no target_ref. Defaults store:slack and store:teams.
	SlackWebhookRef, TeamsWebhookRef string
	// SMTPHost, SMTPPort and SMTPFrom address the mail server. SMTPUserRef and
	// SMTPPassRef are secret references; empty SMTPUserRef sends without auth.
	SMTPHost                 string
	SMTPPort                 int
	SMTPUserRef, SMTPPassRef string
	SMTPFrom                 string
	// WebhookSecretRef names the HMAC key of the webhook channel. Default
	// store:notify-webhook.
	WebhookSecretRef string
	// MaxRetries is how many times a failed delivery is tried again after the
	// first attempt. Default 3. RetryBaseDelay is the first backoff. Default 500ms.
	MaxRetries     int
	RetryBaseDelay time.Duration
	// RateLimit and RateWindow bound a project's notifications. Defaults 60 per minute.
	RateLimit  int
	RateWindow time.Duration
	// HTTPClient posts to webhooks. Nil means a client with a 10 second timeout.
	HTTPClient *http.Client
	// Clock drives time. Nil means the wall clock.
	Clock clock.Clock
	// Metrics receives the counters. Nil discards them.
	Metrics Metrics
	// Logger receives the notifier's log lines. Nil logs JSON to stdout.
	Logger *zerolog.Logger
	// Templates replaces the embedded templates. Nil uses templates/notify.
	Templates fs.FS
	// Adapters replace or add channel adapters, keyed by channel.
	Adapters map[string]Adapter
}

// ConfigFromEnv reads the notifier keys through getenv (os.Getenv in a
// process). Unset keys keep their defaults. A QA_SMTP_PORT that is not a port
// number is an error.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	c := Config{
		ConsoleBaseURL:   getenv(EnvConsoleBaseURL),
		SlackWebhookRef:  getenv(EnvSlackWebhookRef),
		TeamsWebhookRef:  getenv(EnvTeamsWebhookRef),
		SMTPHost:         getenv(EnvSMTPHost),
		SMTPUserRef:      getenv(EnvSMTPUserRef),
		SMTPPassRef:      getenv(EnvSMTPPassRef),
		SMTPFrom:         getenv(EnvSMTPFrom),
		WebhookSecretRef: getenv(EnvWebhookSecretRef),
	}
	if raw := strings.TrimSpace(getenv(EnvSMTPPort)); raw != "" {
		p, err := strconv.Atoi(raw)
		if err != nil || p < 1 || p > 65535 {
			return Config{}, fmt.Errorf("notify: %s must be a port number", EnvSMTPPort)
		}
		c.SMTPPort = p
	}
	return c, nil
}

func (c Config) withDefaults() Config {
	setStr := func(p *string, def string) {
		if *p == "" {
			*p = def
		}
	}
	setStr(&c.ConsoleBaseURL, defaultConsoleBaseURL)
	setStr(&c.SlackWebhookRef, defaultSlackRef)
	setStr(&c.TeamsWebhookRef, defaultTeamsRef)
	setStr(&c.SMTPFrom, defaultSMTPFrom)
	setStr(&c.WebhookSecretRef, defaultWebhookSecret)
	if c.SMTPPort == 0 {
		c.SMTPPort = defaultSMTPPort
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = defaultMaxRetries
	}
	if c.RetryBaseDelay <= 0 {
		c.RetryBaseDelay = defaultRetryDelay
	}
	if c.RateLimit <= 0 {
		c.RateLimit = DefaultRateLimit
	}
	if c.RateWindow <= 0 {
		c.RateWindow = DefaultRateWindow
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	if c.Clock == nil {
		c.Clock = clock.Real{}
	}
	if c.Metrics == nil {
		c.Metrics = noopMetrics{}
	}
	if c.Logger == nil {
		l := log.New(logService, logModule)
		c.Logger = &l
	}
	if c.Templates == nil {
		c.Templates = notifytemplates.FS
	}
	return c
}

// Notifier implements ports.Notifier.
type Notifier struct {
	store    Store
	secrets  ports.SecretResolver
	cfg      Config
	render   *renderer
	adapters map[string]Adapter
	limiter  *limiter
}

var _ ports.Notifier = (*Notifier)(nil)

// New returns a Notifier reading rows from store and resolving target
// references with secrets. It parses every template, so a broken or missing
// template fails here and not on the first event.
func New(store Store, secrets ports.SecretResolver, cfg Config) (*Notifier, error) {
	if store == nil || secrets == nil {
		return nil, fmt.Errorf("%w: store and secret resolver are required", ports.ErrInvalid)
	}
	cfg = cfg.withDefaults()
	r, err := newRenderer(cfg.Templates, cfg.ConsoleBaseURL)
	if err != nil {
		return nil, err
	}
	poster := httpPoster{client: cfg.HTTPClient, clock: cfg.Clock}
	adapters := map[string]Adapter{
		ChannelSlack:   slackAdapter{poster},
		ChannelTeams:   teamsAdapter{poster},
		ChannelWebhook: webhookAdapter{poster: poster, secrets: secrets, secretRef: cfg.WebhookSecretRef},
		ChannelEmail: emailAdapter{
			host: cfg.SMTPHost, port: cfg.SMTPPort, from: cfg.SMTPFrom,
			userRef: cfg.SMTPUserRef, passRef: cfg.SMTPPassRef, secrets: secrets, clock: cfg.Clock,
		},
	}
	for ch, a := range cfg.Adapters {
		adapters[ch] = a
	}
	return &Notifier{
		store: store, secrets: secrets, cfg: cfg, render: r, adapters: adapters,
		limiter: newLimiter(cfg.Clock, cfg.RateLimit, cfg.RateWindow),
	}, nil
}

// Send delivers event to every channel the project subscribed to it. An empty
// event or project is ErrInvalid; an event with no subscription is a no-op.
// A delivery that still fails after its retries is logged and counted, not
// returned: the other channels have been tried and a caller's redelivery
// would repeat the ones that worked.
func (n *Notifier) Send(ctx context.Context, projectID, event string, payload map[string]any) error {
	event = normalizeEvent(event)
	if event == "" || projectID == "" {
		return fmt.Errorf("%w: project and event are required", ports.ErrInvalid)
	}
	ctx = log.WithReq(ctx, "", "", projectID, "", "")
	lg := n.logger(ctx)
	subs, err := n.store.Subscriptions(ctx, projectID, event)
	if err != nil {
		return fmt.Errorf("notify: resolve subscriptions: %w", err)
	}
	if len(subs) == 0 {
		return nil
	}
	if !subscribable(event) {
		lg.Warn().Str("event", event).Msg("notify_unknown_event")
		return nil
	}
	ok, owed := n.limiter.admit(projectID, subs)
	if owed != nil {
		n.sendSummary(ctx, owed)
	}
	if !ok {
		n.cfg.Metrics.Inc(MetricRateLimited, "project_id", projectID)
		lg.Warn().Str("event", event).Int("limit", n.cfg.RateLimit).Msg("notify_rate_limited")
		return nil
	}
	data := n.render.prepare(event, projectID, payload, "")
	for _, s := range subs {
		if err := n.deliver(ctx, s, event, data); err != nil {
			lg.Error().Err(err).Str("channel", s.Channel).Str("event", event).Str("notification_id", s.ID).Msg("notify_failed")
		}
	}
	return nil
}

// Flush sends the summary of every rate-limit window that has ended without a
// later Send to close it. A scheduler calls it about once a minute.
func (n *Notifier) Flush(ctx context.Context) {
	for _, s := range n.limiter.flush() {
		n.sendSummary(log.WithReq(ctx, "", "", s.projectID, "", ""), s)
	}
}

// Test sends a sample message through one notification row (A-021) and returns
// the delivery error, so a person sees why a channel does not work. It
// ignores the rate limit.
func (n *Notifier) Test(ctx context.Context, projectID, id string) error {
	ctx = log.WithReq(ctx, "", "", projectID, "", "")
	sub, err := n.store.Get(ctx, projectID, id)
	if err != nil {
		return err
	}
	event := sub.Event
	if !subscribable(event) {
		return fmt.Errorf("%w: notification %s has unknown event %q", ports.ErrInvalid, id, event)
	}
	data := n.render.prepare(event, projectID, samples[event], "[Test] ")
	return n.deliver(ctx, sub, event, data)
}

// HandleBusEvent is what the qa-poller bus subscriber calls with a decoded
// event: the CloudEvents type (com.forgeqa.run.finished) and its data map,
// which carries projectId. Types that are not notifications are ignored.
func (n *Notifier) HandleBusEvent(ctx context.Context, eventType string, data map[string]any) error {
	event := normalizeEvent(eventType)
	if !subscribable(event) {
		return nil
	}
	projectID, _ := data["projectId"].(string)
	if projectID == "" {
		return fmt.Errorf("%w: event %s has no projectId", ports.ErrInvalid, event)
	}
	return n.Send(ctx, projectID, event, data)
}

func (n *Notifier) sendSummary(ctx context.Context, s *summary) {
	lg := n.logger(ctx)
	payload := map[string]any{"dropped": s.dropped, "windowStart": s.start.UTC().Format(time.RFC3339)}
	data := n.render.prepare(eventRateLimited, s.projectID, payload, "")
	for _, sub := range s.targets {
		if err := n.deliver(ctx, sub, eventRateLimited, data); err != nil {
			lg.Error().Err(err).Str("channel", sub.Channel).Msg("notify_failed")
		}
	}
}

// deliver renders data for the subscription's channel and sends it with retries.
func (n *Notifier) deliver(ctx context.Context, sub Subscription, event string, data map[string]any) error {
	a := n.adapters[sub.Channel]
	if a == nil {
		return fmt.Errorf("%w: unknown channel %q", ports.ErrInvalid, sub.Channel)
	}
	msg, err := n.message(sub.Channel, event, data)
	if err != nil {
		n.count(MetricFailed, sub.Channel, event)
		return err
	}
	ref := sub.TargetRef
	if ref == "" {
		ref = n.defaultRef(sub.Channel)
	}
	if ref == "" {
		n.count(MetricFailed, sub.Channel, event)
		return fmt.Errorf("%w: notification %s has no target_ref", ports.ErrInvalid, sub.ID)
	}
	target, err := resolveSecret(ctx, n.secrets, ref)
	if err != nil {
		n.count(MetricFailed, sub.Channel, event)
		return fmt.Errorf("notify: resolve %s: %w", ref, err)
	}
	err = retry.Do(ctx, retry.Config{
		MaxAttempts: n.cfg.MaxRetries + 1,
		BaseDelay:   n.cfg.RetryBaseDelay,
		MaxDelay:    10 * time.Second,
		Clock:       n.cfg.Clock,
		RetryIf:     retryable,
	}, func(ctx context.Context) error { return a.Deliver(ctx, target, msg) })
	if err != nil {
		n.count(MetricFailed, sub.Channel, event)
		return fmt.Errorf("notify: deliver %s: %w", sub.Channel, errors.New(redact.String(err.Error())))
	}
	n.count(MetricSent, sub.Channel, event)
	return nil
}

func (n *Notifier) message(channel, event string, data map[string]any) (Message, error) {
	switch channel {
	case ChannelEmail:
		html, err := n.render.render(event, tmplEmailHTML, data)
		if err != nil {
			return Message{}, err
		}
		text, err := n.render.render(event, tmplEmailText, data)
		if err != nil {
			return Message{}, err
		}
		subject := "[Forge QA] " + fmt.Sprint(data["title"])
		if ref, _ := data["ticketRef"].(string); ref != "" {
			subject += " - " + ref
		}
		return Message{Event: event, Subject: subject, Body: html, Text: string(text)}, nil
	default:
		body, err := n.render.render(event, channel, data)
		if err != nil {
			return Message{}, err
		}
		return Message{Event: event, Subject: fmt.Sprint(data["title"]), Body: body}, nil
	}
}

func (n *Notifier) defaultRef(channel string) string {
	switch channel {
	case ChannelSlack:
		return n.cfg.SlackWebhookRef
	case ChannelTeams:
		return n.cfg.TeamsWebhookRef
	}
	return ""
}

func (n *Notifier) count(metric, channel, event string) {
	n.cfg.Metrics.Inc(metric, "channel", channel, "event", event)
}

func (n *Notifier) logger(ctx context.Context) zerolog.Logger {
	f := log.ReqFields(ctx)
	c := n.cfg.Logger.With()
	if f.ReqID != "" {
		c = c.Str(log.FieldReqID, f.ReqID)
	}
	if f.TenantID != "" {
		c = c.Str(log.FieldTenantID, f.TenantID)
	}
	if f.ProjectID != "" {
		c = c.Str(log.FieldProjectID, f.ProjectID)
	}
	return c.Logger()
}
