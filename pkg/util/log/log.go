package log

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/rs/zerolog"
)

// EnvLevel names the environment variable that sets the log level.
const EnvLevel = "LOG_LEVEL"

// Field names added to every request-scoped line.
const (
	FieldService   = "service"
	FieldModule    = "module"
	FieldReqID     = "req_id"
	FieldTenantID  = "tenant_id"
	FieldProjectID = "project_id"
	FieldRunID     = "run_id"
	FieldStage     = "stage"
)

type options struct {
	out   io.Writer
	level zerolog.Level
}

// Option customises New.
type Option func(*options)

// WithOutput sends the log to w instead of stdout. The output is still
// redacted.
func WithOutput(w io.Writer) Option { return func(o *options) { o.out = w } }

// WithLevel overrides the level read from LOG_LEVEL.
func WithLevel(l zerolog.Level) Option { return func(o *options) { o.level = l } }

// LevelFromEnv parses LOG_LEVEL. It returns info when the variable is unset or
// not a zerolog level name.
func LevelFromEnv() zerolog.Level {
	lvl, err := zerolog.ParseLevel(strings.TrimSpace(os.Getenv(EnvLevel)))
	if err != nil || lvl == zerolog.NoLevel {
		return zerolog.InfoLevel
	}
	return lvl
}

// New returns a JSON logger that stamps service, module and a timestamp on
// every line and redacts all output (see NewRedactingWriter). The level comes
// from LOG_LEVEL, default info.
func New(service, module string, opts ...Option) zerolog.Logger {
	o := options{out: os.Stdout, level: LevelFromEnv()}
	for _, opt := range opts {
		opt(&o)
	}
	return zerolog.New(NewRedactingWriter(o.out)).
		Level(o.level).
		With().
		Timestamp().
		Str(FieldService, service).
		Str(FieldModule, module).
		Logger()
}

// Fields are the request-scoped values that identify who and what a log line
// is about. Empty values are left out of the output.
type Fields struct {
	ReqID, TenantID, ProjectID, RunID, Stage string
}

func (f Fields) merge(over Fields) Fields {
	pick := func(old, next string) string {
		if next != "" {
			return next
		}
		return old
	}
	return Fields{
		ReqID:     pick(f.ReqID, over.ReqID),
		TenantID:  pick(f.TenantID, over.TenantID),
		ProjectID: pick(f.ProjectID, over.ProjectID),
		RunID:     pick(f.RunID, over.RunID),
		Stage:     pick(f.Stage, over.Stage),
	}
}

type ctxKey struct{}

type scoped struct {
	base   zerolog.Logger
	fields Fields
	logger zerolog.Logger
}

func newScoped(base zerolog.Logger, f Fields) *scoped {
	c := base.With()
	for _, kv := range [...]struct{ k, v string }{
		{FieldReqID, f.ReqID},
		{FieldTenantID, f.TenantID},
		{FieldProjectID, f.ProjectID},
		{FieldRunID, f.RunID},
		{FieldStage, f.Stage},
	} {
		if kv.v != "" {
			c = c.Str(kv.k, kv.v)
		}
	}
	return &scoped{base: base, fields: f, logger: c.Logger()}
}

// WithCtx returns a context carrying l. Request fields set earlier on ctx are
// kept and added to l's output.
func WithCtx(ctx context.Context, l zerolog.Logger) context.Context {
	var f Fields
	if s, ok := ctx.Value(ctxKey{}).(*scoped); ok {
		f = s.fields
	}
	return context.WithValue(ctx, ctxKey{}, newScoped(l, f))
}

// WithReq returns a context whose logger also carries the given request
// fields. Empty arguments keep the value already on ctx, and a field is never
// written twice, so middleware can add req_id first and tenant_id later.
func WithReq(ctx context.Context, reqID, tenantID, projectID, runID, stage string) context.Context {
	base, cur := defaultBase(), Fields{}
	if s, ok := ctx.Value(ctxKey{}).(*scoped); ok {
		base, cur = s.base, s.fields
	}
	next := cur.merge(Fields{ReqID: reqID, TenantID: tenantID, ProjectID: projectID, RunID: runID, Stage: stage})
	return context.WithValue(ctx, ctxKey{}, newScoped(base, next))
}

// FromCtx returns the logger stored by WithCtx and WithReq. Without one it
// returns a service=unknown logger, so callers never get a nil logger.
func FromCtx(ctx context.Context) zerolog.Logger {
	if s, ok := ctx.Value(ctxKey{}).(*scoped); ok {
		return s.logger
	}
	return defaultBase()
}

// ReqFields returns the request fields currently on ctx.
func ReqFields(ctx context.Context) Fields {
	if s, ok := ctx.Value(ctxKey{}).(*scoped); ok {
		return s.fields
	}
	return Fields{}
}

func defaultBase() zerolog.Logger { return New("unknown", "unknown") }
