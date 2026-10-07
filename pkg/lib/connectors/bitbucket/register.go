package bitbucket

import (
	"context"
	"net/http"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Adapter is what both Bitbucket adapters offer: the SCM port plus the parts the
// port cannot carry.
type Adapter interface {
	ports.Scm
	// GetPRDetail reads a pull request with its files and forge-qa comments.
	GetPRDetail(ctx context.Context, id string) (PullRequestDetail, error)
	// VerifyWebhook checks X-Hub-Signature and decodes the delivery. A bad
	// signature returns ErrBadSignature before the body is parsed.
	VerifyWebhook(ctx context.Context, r *http.Request) (Event, error)
	// Poll lists the open pull requests changed since the watermark, for
	// projects without webhooks.
	Poll(ctx context.Context, since time.Time) (PollResult, error)
}

// PollResult is one polling pass. Store Watermark and pass it to the next Poll.
type PollResult struct {
	Events    []Event   `json:"events"`
	Watermark time.Time `json:"watermark"`
}

// Option tunes an adapter.
type Option func(*options)

type options struct{ runner Runner }

// WithRunner replaces the process runner of the Data Center local search; tests
// pass a fake.
func WithRunner(r Runner) Option { return func(o *options) { o.runner = r } }

// Register binds the Cloud and Data Center kinds in r. secrets resolves the
// webhook secret reference when a delivery arrives.
func Register(r *connectors.Registry, secrets ports.SecretResolver, opts ...Option) {
	r.Register(connectors.Registration{
		Kind: KindCloud,
		Scm: func(_ context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
			return NewCloud(spec, secrets, opts...)
		},
	})
	r.Register(connectors.Registration{
		Kind: KindDC,
		Scm: func(_ context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
			return NewDC(spec, secrets, opts...)
		},
	})
}
