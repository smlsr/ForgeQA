package main

import (
	"context"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/objstore"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/wiring"
)

var requiredPorts = []ports.Kind{
	ports.KindRuns, ports.KindApprovals, ports.KindClarify, ports.KindManualQueue, ports.KindConfig,
	ports.KindEvidence, ports.KindSteps, ports.KindMemory, ports.KindLibrary, ports.KindSkills,
}

// registerPorts is the composition root of qa-api. An implementation ticket adds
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
			ev := logger.Warn().Str("service", "qa-api").Str("module", "wire")
			for k, v := range fields {
				ev = ev.Str(k, v)
			}
			ev.Msg(event)
		},
	})
}

// registerObjectStore adds the "objstore" readiness check: a put, get and
// delete of a canary object. /readyz is 503 while the bucket is unreachable.
func registerObjectStore(reg *Registry, store objstore.Store) error {
	return reg.Register("objstore", func(ctx context.Context) error { return objstore.Check(ctx, store) })
}
