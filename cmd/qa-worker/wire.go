package main

import (
	"context"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/wiring"
)

// requiredPorts is every port except the voice ports, which stay opt-in per project.
var requiredPorts = nonVoice(ports.Kinds())

func nonVoice(kinds []ports.Kind) []ports.Kind {
	voice := map[ports.Kind]bool{
		ports.KindSynthesizer: true, ports.KindMixer: true, ports.KindTwowayCompiler: true,
		ports.KindTwowayDriver: true, ports.KindVoiceAsserter: true, ports.KindReplay: true,
	}
	var out []ports.Kind
	for _, k := range kinds {
		if !voice[k] {
			out = append(out, k)
		}
	}
	return out
}

// registerPorts is the composition root of qa-worker. An implementation ticket adds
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
			ev := logger.Warn().Str("service", "qa-worker").Str("module", "wire")
			for k, v := range fields {
				ev = ev.Str(k, v)
			}
			ev.Msg(event)
		},
	})
}
