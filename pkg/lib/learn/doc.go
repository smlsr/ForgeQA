// Package learn is the learning engine of the worker. It watches what the QA
// system did and proposes how to do it better: a skill the project keeps
// rewriting as a custom verifier, a skill to enable for a test kind nothing
// covered, a template patch for an authoring pattern, a MEMORY entry for a
// failure that keeps recurring, or the strategy a person asked for in words.
//
// Hooks. OnRunFinished is called by stage S11 with what the run decided and what
// it saw. It records the observations, proposes for selection gaps and
// re-evaluates experimental skills. VerifierUsed is the verifiers.Learner seam
// of W-031. Nightly runs the slower detectors (repeated verifiers, authoring
// patterns, failure signatures) over everything recorded for a project.
//
// Every proposal carries its evidence and a draft, is stored with status
// proposed, is announced on the bus as strategy.proposed and goes to people.
// Nothing here changes a project until Decide records an approval; Decide is
// the one place that installs a skill, writes a config revision, opens a
// template patch or confirms a MEMORY entry. Promote moves an experimental
// skill to approved after enough green runs and demotes a flaky one.
//
// Effects other areas own are reached through ports (Models, Memory, Skills,
// ConfigReader, ObjectStore, Notifier) or the narrow interfaces in this package
// (Registry, Catalog, Strategies, TemplatePatcher); pkg/lib/strategies is not
// edited or imported.
package learn
