package github

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Factory returns the connectors.ScmFactory of kind github. The row's secret is
// the PAT or the App private key; webhookSecretRef is resolved through secrets
// each time a delivery arrives. clk may be nil.
func Factory(secrets ports.SecretResolver, clk clock.Clock) connectors.ScmFactory {
	return func(_ context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
		cfg, err := ParseConfig(spec.Config)
		if err != nil {
			return nil, err
		}
		if spec.Secret.Empty() {
			return nil, fmt.Errorf("%w: github connector %s has no secret_ref", ports.ErrInvalid, spec.ID)
		}
		opts := Options{HTTP: spec.HTTP, Clock: clk}
		if cfg.WebhookSecretRef != "" && secrets != nil {
			ref := cfg.WebhookSecretRef
			opts.WebhookSecret = func(ctx context.Context) (string, error) {
				v, err := secrets.Resolve(ctx, ref)
				if err != nil {
					return "", err
				}
				redact.RegisterSecret(v)
				return v, nil
			}
		}
		return New(cfg, spec.Secret.Reveal(), opts)
	}
}

// Register adds the github kind to r. Call it from the composition root that
// builds the connector registry.
func Register(r *connectors.Registry, secrets ports.SecretResolver, clk clock.Clock) {
	r.Register(connectors.Registration{Kind: Kind, Scm: Factory(secrets, clk)})
}
