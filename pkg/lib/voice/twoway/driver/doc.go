// Package driver runs one compiled twoway template against a voice route and
// brings the call's outputs back as evidence.
//
// Catalog holds the routes of qa_voice_routes (seeded from the routes of a
// voice.yaml) and Select picks the cheapest enabled route that offers the
// features and languages a case needs. When none does it returns an error
// wrapping ports.ErrNoRoute that carries a rendered route request for the
// dev team.
//
// Driver.Run copies the WAV and the template into the sandbox session, takes a
// free listen port from the port range, runs
//
//	gotestsum --format standard-verbose --junitfile <dir>/e2e-report-<name>.xml --raw-command -- <twoway> -gotest ...
//
// reads the ids twoway prints, downloads every artifact of the registry from
// the bucket (`disk` or a GCS name), stores all of it as evidence, parses the
// JUnit file into native results and reports what is missing. A missing
// required artifact, or a call that never produced ids, is an environment
// problem with a hint, not an error. A route of cost class high needs
// QA_ALLOW_COSTLY_SKILLS or an approved costly_skill approval.
//
// Port adapts Driver to ports.TwowayDriver.
//
// The command line and the artifacts are defined by FORGEQA/spec/VOICE-TWOWAY.md
// and FORGEQA/e2e-spec/RUNNING.md.
package driver
