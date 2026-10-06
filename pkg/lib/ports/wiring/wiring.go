// Package wiring builds ports.Deps for a process from the implementations its
// composition root registered. A port with nothing registered is a startup
// error, except under QA_ENV=dev, where the in-memory fake from
// pkg/lib/ports/fakes fills it and a port_using_fake warning names the port.
package wiring

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const (
	// EnvVar names the deployment environment. Only EnvDev may use fakes.
	EnvVar = "QA_ENV"
	// EnvDev is the one QA_ENV value that allows fakes.
	EnvDev = "dev"
	// SelectPrefix starts the variable that selects an implementation:
	// QA_PORT_TRACKER=jira_cloud.
	SelectPrefix = "QA_PORT_"
	// FakeName selects the fake explicitly; it is honoured only under EnvDev.
	FakeName = "fake"
	// EventUsingFake is the warn event logged for every port filled by a fake.
	EventUsingFake = "port_using_fake"
)

// Warn receives a structured warning. Composition roots adapt it to their logger.
type Warn func(event string, fields map[string]string)

// Options configure Build.
type Options struct {
	// Registry holds the registered constructors. Nil means ports.Default.
	Registry *ports.Registry
	// Getenv reads configuration. Nil means os.Getenv.
	Getenv func(string) string
	// Required lists the ports the process cannot start without. A required
	// port with no implementation fails Build unless QA_ENV=dev; any other
	// missing port stays nil in Deps.
	Required []ports.Kind
	// Warn receives port_using_fake. Nil discards it.
	Warn Warn
}

// SelectVar returns the environment variable that selects the implementation of kind.
func SelectVar(kind ports.Kind) string { return SelectPrefix + strings.ToUpper(string(kind)) }

// Build resolves every port kind into a Deps. It reports every problem it finds
// in one error so a misconfigured process is fixed in one pass.
func Build(ctx context.Context, o Options) (ports.Deps, error) {
	reg, getenv, warn := o.Registry, o.Getenv, o.Warn
	if reg == nil {
		reg = ports.Default
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	if warn == nil {
		warn = func(string, map[string]string) {}
	}
	dev := getenv(EnvVar) == EnvDev

	var deps ports.Deps
	var errs []error
	for _, kind := range ports.Kinds() {
		impl, name, err := resolve(ctx, reg, getenv, kind, dev, slices.Contains(o.Required, kind))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if impl == nil {
			continue
		}
		if err := deps.Set(kind, impl); err != nil {
			errs = append(errs, fmt.Errorf("port %s implementation %q: %w", kind, name, err))
			continue
		}
		if name == FakeName {
			warn(EventUsingFake, map[string]string{"port": string(kind), "env": getenv(EnvVar)})
		}
	}
	if len(errs) > 0 {
		return ports.Deps{}, errors.Join(errs...)
	}
	return deps, nil
}

func resolve(ctx context.Context, reg *ports.Registry, getenv func(string) string, kind ports.Kind, dev, required bool) (impl any, name string, err error) {
	names := reg.Names(kind)
	switch selected := getenv(SelectVar(kind)); {
	case selected == FakeName && dev:
		name = FakeName
	case selected != "":
		if _, ok := reg.Lookup(kind, selected); !ok {
			return nil, "", fmt.Errorf("port %s: %s=%q is not registered (registered: %s)", kind, SelectVar(kind), selected, list(names))
		}
		name = selected
	case len(names) == 1:
		name = names[0]
	case len(names) > 1:
		return nil, "", fmt.Errorf("port %s: %d implementations registered (%s); set %s to pick one", kind, len(names), list(names), SelectVar(kind))
	case dev:
		name = FakeName
	case required:
		return nil, "", fmt.Errorf("port %s: no implementation registered and %s is %q, so a fake is not allowed", kind, EnvVar, getenv(EnvVar))
	default:
		return nil, "", nil
	}
	if name == FakeName {
		return newFake(kind), name, nil
	}
	ctor, _ := reg.Lookup(kind, name)
	impl, err = ctor(ctx, getenv)
	if err != nil {
		return nil, "", fmt.Errorf("port %s implementation %q: %w", kind, name, err)
	}
	if impl == nil {
		return nil, "", fmt.Errorf("port %s implementation %q: constructor returned nil", kind, name)
	}
	return impl, name, nil
}

func list(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func newFake(kind ports.Kind) any {
	switch kind {
	case ports.KindTracker:
		return fakes.NewTracker()
	case ports.KindScm:
		return fakes.NewScm()
	case ports.KindGit:
		return fakes.NewGit()
	case ports.KindSandbox:
		return fakes.NewSandbox()
	case ports.KindPolicy:
		return fakes.NewPolicy()
	case ports.KindObjectStore:
		return fakes.NewObjectStore()
	case ports.KindEvidence:
		return fakes.NewEvidence()
	case ports.KindSecrets:
		return fakes.NewSecretResolver()
	case ports.KindModels:
		return fakes.NewModels()
	case ports.KindBudget:
		return fakes.NewBudget()
	case ports.KindLedgerSink:
		return fakes.NewLedgerSink()
	case ports.KindConfig:
		return fakes.NewConfigReader()
	case ports.KindTicketParser:
		return fakes.NewTicketParser()
	case ports.KindGate:
		return fakes.NewGate()
	case ports.KindMemory:
		return fakes.NewMemory()
	case ports.KindLibrary:
		return fakes.NewLibrary()
	case ports.KindSkills:
		return fakes.NewSkills()
	case ports.KindSelector:
		return fakes.NewSelector()
	case ports.KindApplicability:
		return fakes.NewApplicability()
	case ports.KindSteps:
		return fakes.NewSteps()
	case ports.KindClarify:
		return fakes.NewClarify()
	case ports.KindApprovals:
		return fakes.NewApprovals()
	case ports.KindManualQueue:
		return fakes.NewManualQueue()
	case ports.KindRuns:
		return fakes.NewRuns()
	case ports.KindNotifier:
		return fakes.NewNotifier()
	case ports.KindHarness:
		return fakes.NewHarness()
	case ports.KindIntegrity:
		return fakes.NewIntegrity()
	case ports.KindObserve:
		return fakes.NewObserve()
	case ports.KindRecording:
		return fakes.NewRecording()
	case ports.KindDatasets:
		return fakes.NewDatasets()
	case ports.KindVerifiers:
		return fakes.NewVerifiers()
	case ports.KindRenderer:
		return fakes.NewRenderer()
	case ports.KindBundleWriter:
		return fakes.NewBundleWriter()
	case ports.KindCodeIndex:
		return fakes.NewCodeIndex()
	case ports.KindReentry:
		return fakes.NewReentry()
	case ports.KindSynthesizer:
		return fakes.NewSynthesizer()
	case ports.KindMixer:
		return fakes.NewMixer()
	case ports.KindTwowayCompiler:
		return fakes.NewTwowayCompiler()
	case ports.KindTwowayDriver:
		return fakes.NewTwowayDriver()
	case ports.KindVoiceAsserter:
		return fakes.NewVoiceAsserter()
	case ports.KindReplay:
		return fakes.NewReplay()
	}
	return nil
}
