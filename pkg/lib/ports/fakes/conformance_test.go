package fakes_test

import (
	"reflect"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

const fakeRepoURL = "fake://repo/demo.git"

// suites runs, per port, the conformance suite against the port's fake.
var suites = map[string]func(t *testing.T){
	"Tracker": func(t *testing.T) { portstest.TrackerSuite(t, func() ports.Tracker { return fakes.NewTracker() }) },
	"Scm":     func(t *testing.T) { portstest.ScmSuite(t, func() ports.Scm { return fakes.NewScm() }) },
	"Git":     func(t *testing.T) { portstest.GitSuite(t, func() ports.Git { return fakes.NewGit() }, fakeRepoURL) },
	"Sandbox": func(t *testing.T) { portstest.SandboxSuite(t, func() ports.Sandbox { return fakes.NewSandbox() }) },
	"Policy":  func(t *testing.T) { portstest.PolicySuite(t, func() ports.Policy { return fakes.NewPolicy() }) },
	"ObjectStore": func(t *testing.T) {
		portstest.ObjectStoreSuite(t, func() ports.ObjectStore { return fakes.NewObjectStore() })
	},
	"Evidence": func(t *testing.T) { portstest.EvidenceSuite(t, func() ports.Evidence { return fakes.NewEvidence() }) },
	"SecretResolver": func(t *testing.T) {
		portstest.SecretResolverSuite(t, func() ports.SecretResolver { return fakes.NewSecretResolver() })
	},
	"Models": func(t *testing.T) { portstest.ModelsSuite(t, func() ports.Models { return fakes.NewModels() }) },
	"Budget": func(t *testing.T) { portstest.BudgetSuite(t, func() ports.Budget { return fakes.NewBudget() }) },
	"LedgerSink": func(t *testing.T) {
		portstest.LedgerSinkSuite(t, func() ports.LedgerSink { return fakes.NewLedgerSink() })
	},
	"ConfigReader": func(t *testing.T) {
		portstest.ConfigReaderSuite(t, func() ports.ConfigReader { return fakes.NewConfigReader() })
	},
	"TicketParser": func(t *testing.T) {
		portstest.TicketParserSuite(t, func() ports.TicketParser { return fakes.NewTicketParser() })
	},
	"Gate":     func(t *testing.T) { portstest.GateSuite(t, func() ports.Gate { return fakes.NewGate() }) },
	"Memory":   func(t *testing.T) { portstest.MemorySuite(t, func() ports.Memory { return fakes.NewMemory() }) },
	"Library":  func(t *testing.T) { portstest.LibrarySuite(t, func() ports.Library { return fakes.NewLibrary() }) },
	"Skills":   func(t *testing.T) { portstest.SkillsSuite(t, func() ports.Skills { return fakes.NewSkills() }) },
	"Selector": func(t *testing.T) { portstest.SelectorSuite(t, func() ports.Selector { return fakes.NewSelector() }) },
	"Applicability": func(t *testing.T) {
		portstest.ApplicabilitySuite(t, func() ports.Applicability { return fakes.NewApplicability() })
	},
	"Steps":   func(t *testing.T) { portstest.StepsSuite(t, func() ports.Steps { return fakes.NewSteps() }) },
	"Clarify": func(t *testing.T) { portstest.ClarifySuite(t, func() ports.Clarify { return fakes.NewClarify() }) },
	"Approvals": func(t *testing.T) {
		portstest.ApprovalsSuite(t, func() ports.Approvals { return fakes.NewApprovals() })
	},
	"ManualQueue": func(t *testing.T) {
		portstest.ManualQueueSuite(t, func() ports.ManualQueue { return fakes.NewManualQueue() })
	},
	"Runs":     func(t *testing.T) { portstest.RunsSuite(t, func() ports.Runs { return fakes.NewRuns() }) },
	"Notifier": func(t *testing.T) { portstest.NotifierSuite(t, func() ports.Notifier { return fakes.NewNotifier() }) },
	"Harness":  func(t *testing.T) { portstest.HarnessSuite(t, func() ports.Harness { return fakes.NewHarness() }) },
	"Integrity": func(t *testing.T) {
		portstest.IntegritySuite(t, func() ports.Integrity { return fakes.NewIntegrity() })
	},
	"Observe": func(t *testing.T) { portstest.ObserveSuite(t, func() ports.Observe { return fakes.NewObserve() }) },
	"Recording": func(t *testing.T) {
		portstest.RecordingSuite(t, func() ports.Recording { return fakes.NewRecording() })
	},
	"Datasets": func(t *testing.T) { portstest.DatasetsSuite(t, func() ports.Datasets { return fakes.NewDatasets() }) },
	"Verifiers": func(t *testing.T) {
		portstest.VerifiersSuite(t, func() ports.Verifiers { return fakes.NewVerifiers() })
	},
	"Renderer": func(t *testing.T) {
		portstest.RendererSuite(t, func() ports.Renderer { return fakes.NewRenderer() }, fakes.NewRenderer().Kinds()...)
	},
	"BundleWriter": func(t *testing.T) {
		portstest.BundleWriterSuite(t, func() ports.BundleWriter { return fakes.NewBundleWriter() })
	},
	"CodeIndex": func(t *testing.T) {
		portstest.CodeIndexSuite(t, func() ports.CodeIndex { return fakes.NewCodeIndex() })
	},
	"Reentry": func(t *testing.T) { portstest.ReentrySuite(t, func() ports.Reentry { return fakes.NewReentry() }) },
	"Synthesizer": func(t *testing.T) {
		portstest.SynthesizerSuite(t, func() ports.Synthesizer { return fakes.NewSynthesizer() })
	},
	"Mixer": func(t *testing.T) { portstest.MixerSuite(t, func() ports.Mixer { return fakes.NewMixer() }) },
	"TwowayCompiler": func(t *testing.T) {
		portstest.TwowayCompilerSuite(t, func() ports.TwowayCompiler { return fakes.NewTwowayCompiler() })
	},
	"TwowayDriver": func(t *testing.T) {
		portstest.TwowayDriverSuite(t, func() ports.TwowayDriver { return fakes.NewTwowayDriver() })
	},
	"VoiceAsserter": func(t *testing.T) {
		portstest.VoiceAsserterSuite(t, func() ports.VoiceAsserter { return fakes.NewVoiceAsserter() })
	},
	"Replay": func(t *testing.T) { portstest.ReplaySuite(t, func() ports.Replay { return fakes.NewReplay() }) },
}

func TestFakes_AC2_conformance(t *testing.T) {
	for name, suite := range suites {
		t.Run(name, suite)
	}
}

func TestFakes_AC2_everyPortInDepsHasASuite(t *testing.T) {
	typ := reflect.TypeOf(ports.Deps{})
	want := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Type.Name()
		want[name] = true
		if suites[name] == nil {
			t.Errorf("port %s has no conformance run against its fake", name)
		}
	}
	for name := range suites {
		if !want[name] {
			t.Errorf("suite table lists %s, which is not a port in ports.Deps", name)
		}
	}
}
