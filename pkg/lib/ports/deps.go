package ports

import (
	"fmt"
	"sort"
)

// Kind names one port in the registry and in QA_PORT_<KIND> environment variables.
type Kind string

// Every port kind. Register takes these as its first argument.
const (
	KindTracker        Kind = "tracker"
	KindScm            Kind = "scm"
	KindGit            Kind = "git"
	KindSandbox        Kind = "sandbox"
	KindPolicy         Kind = "policy"
	KindObjectStore    Kind = "objectstore"
	KindEvidence       Kind = "evidence"
	KindSecrets        Kind = "secrets"
	KindModels         Kind = "models"
	KindBudget         Kind = "budget"
	KindLedgerSink     Kind = "ledger"
	KindConfig         Kind = "config"
	KindTicketParser   Kind = "ticketparser"
	KindGate           Kind = "gate"
	KindMemory         Kind = "memory"
	KindLibrary        Kind = "library"
	KindSkills         Kind = "skills"
	KindSelector       Kind = "selector"
	KindApplicability  Kind = "applicability"
	KindSteps          Kind = "steps"
	KindClarify        Kind = "clarify"
	KindApprovals      Kind = "approvals"
	KindManualQueue    Kind = "manualqueue"
	KindRuns           Kind = "runs"
	KindNotifier       Kind = "notifier"
	KindHarness        Kind = "harness"
	KindIntegrity      Kind = "integrity"
	KindObserve        Kind = "observe"
	KindRecording      Kind = "recording"
	KindDatasets       Kind = "datasets"
	KindVerifiers      Kind = "verifiers"
	KindRenderer       Kind = "renderer"
	KindBundleWriter   Kind = "bundlewriter"
	KindCodeIndex      Kind = "codeindex"
	KindReentry        Kind = "reentry"
	KindSynthesizer    Kind = "synthesizer"
	KindMixer          Kind = "mixer"
	KindTwowayCompiler Kind = "twowaycompiler"
	KindTwowayDriver   Kind = "twowaydriver"
	KindVoiceAsserter  Kind = "voiceasserter"
	KindReplay         Kind = "replay"
)

// Deps is every port a process may call, built once at startup by a composition root.
// A field is nil when the process declared the port not required and nothing registered for it.
type Deps struct {
	Tracker        Tracker
	Scm            Scm
	Git            Git
	Sandbox        Sandbox
	Policy         Policy
	ObjectStore    ObjectStore
	Evidence       Evidence
	Secrets        SecretResolver
	Models         Models
	Budget         Budget
	LedgerSink     LedgerSink
	Config         ConfigReader
	TicketParser   TicketParser
	Gate           Gate
	Memory         Memory
	Library        Library
	Skills         Skills
	Selector       Selector
	Applicability  Applicability
	Steps          Steps
	Clarify        Clarify
	Approvals      Approvals
	ManualQueue    ManualQueue
	Runs           Runs
	Notifier       Notifier
	Harness        Harness
	Integrity      Integrity
	Observe        Observe
	Recording      Recording
	Datasets       Datasets
	Verifiers      Verifiers
	Renderer       Renderer
	BundleWriter   BundleWriter
	CodeIndex      CodeIndex
	Reentry        Reentry
	Synthesizer    Synthesizer
	Mixer          Mixer
	TwowayCompiler TwowayCompiler
	TwowayDriver   TwowayDriver
	VoiceAsserter  VoiceAsserter
	Replay         Replay
}

type slot struct {
	kind Kind
	get  func(d *Deps) any
	set  func(d *Deps, v any) bool
}

func assign[T any](dst *T, v any) bool {
	x, ok := v.(T)
	if ok {
		*dst = x
	}
	return ok
}

var slots = []slot{
	{KindTracker, func(d *Deps) any { return d.Tracker }, func(d *Deps, v any) bool { return assign(&d.Tracker, v) }},
	{KindScm, func(d *Deps) any { return d.Scm }, func(d *Deps, v any) bool { return assign(&d.Scm, v) }},
	{KindGit, func(d *Deps) any { return d.Git }, func(d *Deps, v any) bool { return assign(&d.Git, v) }},
	{KindSandbox, func(d *Deps) any { return d.Sandbox }, func(d *Deps, v any) bool { return assign(&d.Sandbox, v) }},
	{KindPolicy, func(d *Deps) any { return d.Policy }, func(d *Deps, v any) bool { return assign(&d.Policy, v) }},
	{KindObjectStore, func(d *Deps) any { return d.ObjectStore }, func(d *Deps, v any) bool { return assign(&d.ObjectStore, v) }},
	{KindEvidence, func(d *Deps) any { return d.Evidence }, func(d *Deps, v any) bool { return assign(&d.Evidence, v) }},
	{KindSecrets, func(d *Deps) any { return d.Secrets }, func(d *Deps, v any) bool { return assign(&d.Secrets, v) }},
	{KindModels, func(d *Deps) any { return d.Models }, func(d *Deps, v any) bool { return assign(&d.Models, v) }},
	{KindBudget, func(d *Deps) any { return d.Budget }, func(d *Deps, v any) bool { return assign(&d.Budget, v) }},
	{KindLedgerSink, func(d *Deps) any { return d.LedgerSink }, func(d *Deps, v any) bool { return assign(&d.LedgerSink, v) }},
	{KindConfig, func(d *Deps) any { return d.Config }, func(d *Deps, v any) bool { return assign(&d.Config, v) }},
	{KindTicketParser, func(d *Deps) any { return d.TicketParser }, func(d *Deps, v any) bool { return assign(&d.TicketParser, v) }},
	{KindGate, func(d *Deps) any { return d.Gate }, func(d *Deps, v any) bool { return assign(&d.Gate, v) }},
	{KindMemory, func(d *Deps) any { return d.Memory }, func(d *Deps, v any) bool { return assign(&d.Memory, v) }},
	{KindLibrary, func(d *Deps) any { return d.Library }, func(d *Deps, v any) bool { return assign(&d.Library, v) }},
	{KindSkills, func(d *Deps) any { return d.Skills }, func(d *Deps, v any) bool { return assign(&d.Skills, v) }},
	{KindSelector, func(d *Deps) any { return d.Selector }, func(d *Deps, v any) bool { return assign(&d.Selector, v) }},
	{KindApplicability, func(d *Deps) any { return d.Applicability }, func(d *Deps, v any) bool { return assign(&d.Applicability, v) }},
	{KindSteps, func(d *Deps) any { return d.Steps }, func(d *Deps, v any) bool { return assign(&d.Steps, v) }},
	{KindClarify, func(d *Deps) any { return d.Clarify }, func(d *Deps, v any) bool { return assign(&d.Clarify, v) }},
	{KindApprovals, func(d *Deps) any { return d.Approvals }, func(d *Deps, v any) bool { return assign(&d.Approvals, v) }},
	{KindManualQueue, func(d *Deps) any { return d.ManualQueue }, func(d *Deps, v any) bool { return assign(&d.ManualQueue, v) }},
	{KindRuns, func(d *Deps) any { return d.Runs }, func(d *Deps, v any) bool { return assign(&d.Runs, v) }},
	{KindNotifier, func(d *Deps) any { return d.Notifier }, func(d *Deps, v any) bool { return assign(&d.Notifier, v) }},
	{KindHarness, func(d *Deps) any { return d.Harness }, func(d *Deps, v any) bool { return assign(&d.Harness, v) }},
	{KindIntegrity, func(d *Deps) any { return d.Integrity }, func(d *Deps, v any) bool { return assign(&d.Integrity, v) }},
	{KindObserve, func(d *Deps) any { return d.Observe }, func(d *Deps, v any) bool { return assign(&d.Observe, v) }},
	{KindRecording, func(d *Deps) any { return d.Recording }, func(d *Deps, v any) bool { return assign(&d.Recording, v) }},
	{KindDatasets, func(d *Deps) any { return d.Datasets }, func(d *Deps, v any) bool { return assign(&d.Datasets, v) }},
	{KindVerifiers, func(d *Deps) any { return d.Verifiers }, func(d *Deps, v any) bool { return assign(&d.Verifiers, v) }},
	{KindRenderer, func(d *Deps) any { return d.Renderer }, func(d *Deps, v any) bool { return assign(&d.Renderer, v) }},
	{KindBundleWriter, func(d *Deps) any { return d.BundleWriter }, func(d *Deps, v any) bool { return assign(&d.BundleWriter, v) }},
	{KindCodeIndex, func(d *Deps) any { return d.CodeIndex }, func(d *Deps, v any) bool { return assign(&d.CodeIndex, v) }},
	{KindReentry, func(d *Deps) any { return d.Reentry }, func(d *Deps, v any) bool { return assign(&d.Reentry, v) }},
	{KindSynthesizer, func(d *Deps) any { return d.Synthesizer }, func(d *Deps, v any) bool { return assign(&d.Synthesizer, v) }},
	{KindMixer, func(d *Deps) any { return d.Mixer }, func(d *Deps, v any) bool { return assign(&d.Mixer, v) }},
	{KindTwowayCompiler, func(d *Deps) any { return d.TwowayCompiler }, func(d *Deps, v any) bool { return assign(&d.TwowayCompiler, v) }},
	{KindTwowayDriver, func(d *Deps) any { return d.TwowayDriver }, func(d *Deps, v any) bool { return assign(&d.TwowayDriver, v) }},
	{KindVoiceAsserter, func(d *Deps) any { return d.VoiceAsserter }, func(d *Deps, v any) bool { return assign(&d.VoiceAsserter, v) }},
	{KindReplay, func(d *Deps) any { return d.Replay }, func(d *Deps, v any) bool { return assign(&d.Replay, v) }},
}

// Kinds returns every port kind in declaration order.
func Kinds() []Kind {
	kinds := make([]Kind, len(slots))
	for i, s := range slots {
		kinds[i] = s.kind
	}
	return kinds
}

// Valid reports whether k names a port.
func (k Kind) Valid() bool {
	for _, s := range slots {
		if s.kind == k {
			return true
		}
	}
	return false
}

// Set stores impl in the field for kind. It fails when kind is unknown or impl
// does not implement that port's interface.
func (d *Deps) Set(kind Kind, impl any) error {
	for _, s := range slots {
		if s.kind != kind {
			continue
		}
		if !s.set(d, impl) {
			return fmt.Errorf("ports: %T does not implement the %s port", impl, kind)
		}
		return nil
	}
	return fmt.Errorf("ports: unknown port kind %q", kind)
}

// Get returns the implementation for kind, or nil when none is set or kind is unknown.
func (d *Deps) Get(kind Kind) any {
	for _, s := range slots {
		if s.kind == kind {
			return s.get(d)
		}
	}
	return nil
}

// Missing returns the kinds whose field is nil, sorted.
func (d *Deps) Missing() []Kind {
	var out []Kind
	for _, s := range slots {
		if s.get(d) == nil {
			out = append(out, s.kind)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
