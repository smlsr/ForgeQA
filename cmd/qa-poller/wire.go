package main

import (
	"context"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/wiring"
)

var requiredPorts = []ports.Kind{
	ports.KindTracker, ports.KindScm, ports.KindRuns, ports.KindReentry, ports.KindConfig, ports.KindSecrets,
}

// registerPorts is the composition root of qa-poller. An implementation ticket adds
// exactly one line here, for example
//
//	r.Register(ports.KindTracker, "jira_cloud", jira.New)
//
// and never edits another ticket's line.
func registerPorts(r *ports.Registry) {
	_ = r
}

// buildDeps builds the ports this process uses from what registerPorts
// registered. QA_ENV=dev fills a missing port with its fake and logs
// port_using_fake; any other QA_ENV fails startup for a required port.
func buildDeps(ctx context.Context, getenv func(string) string, logger zerolog.Logger) (ports.Deps, error) {
	reg := ports.NewRegistry()
	registerPorts(reg)
	return buildDepsFrom(ctx, reg, getenv, logger)
}

func buildDepsFrom(ctx context.Context, reg *ports.Registry, getenv func(string) string, logger zerolog.Logger) (ports.Deps, error) {
	return wiring.Build(ctx, wiring.Options{
		Registry: reg,
		Getenv:   getenv,
		Required: requiredPorts,
		Warn: func(event string, fields map[string]string) {
			ev := logger.Warn().Str("service", "qa-poller").Str("module", "wire")
			for k, v := range fields {
				ev = ev.Str(k, v)
			}
			ev.Msg(event)
		},
	})
}
