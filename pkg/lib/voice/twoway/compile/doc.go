// Package compile turns a voice scenario into a twoway test template and
// checks the result against the twoway DSL.
//
// Compile takes a Scenario, the metadata of the mixed WAV and an artifact
// Registry and returns the Template plus a LintReport. Lint errors never make
// Compile fail; the caller reads the report. The registry is data: a new
// output of the ADDI call pipeline is one Artifact row, and expectations that
// address its paths compile at once. An expectation no registered source can
// carry is left out of the template and listed as unexpressible, with the text
// of an "add output to E2E" request.
//
// Decompile goes the other way and turns an existing template into a Scenario
// that compiles back to the same tests.
//
// Compiler adapts the package to ports.TwowayCompiler.
//
// The DSL is defined by FORGEQA/e2e-spec/SCRIPTING.md and template.go.
package compile
