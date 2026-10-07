package models

import "slices"

// Logical model names. Stages name one of these, never a vendor model id.
const (
	QAPlanner     = "qa-planner"
	QAJudge       = "qa-judge"
	QAAuthor      = "qa-author"
	QAAnalyst     = "qa-analyst"
	QAVoiceWriter = "qa-voice-writer"
	QAResearcher  = "qa-researcher"
	QAExplorer    = "qa-explorer"
	QAEmbed       = "qa-embed"
)

// Logicals lists every logical model name, in the order the console shows them.
var Logicals = []string{QAPlanner, QAJudge, QAAuthor, QAAnalyst, QAVoiceWriter, QAResearcher, QAExplorer, QAEmbed}

// IsLogical reports whether name is one of Logicals.
func IsLogical(name string) bool { return slices.Contains(Logicals, name) }

// Provider names, the values of qa_model_routes.provider.
const (
	ProviderBifrost   = "bifrost"
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
	ProviderVertex    = "vertex"
	ProviderAzure     = "azure"
	ProviderOllama    = "ollama"
	ProviderMock      = "mock"
)

// Providers lists every provider name.
var Providers = []string{ProviderBifrost, ProviderOpenAI, ProviderAnthropic, ProviderVertex, ProviderAzure, ProviderOllama, ProviderMock}

// IsProvider reports whether name is one of Providers.
func IsProvider(name string) bool { return slices.Contains(Providers, name) }

// KindModelCall is the qa_work_ledger.kind of every model call.
const KindModelCall = "model_call"

// Route sources, reported by GET /v1/models/routes.
const (
	SourceProject  = "project"
	SourcePlatform = "platform"
	SourceEnv      = "env"
)

// contextWindows are the default token windows of the logical models. They
// document the sizing the stages plan against; the router does not enforce
// them, the provider does.
var contextWindows = map[string]int{
	QAPlanner:     200_000,
	QAJudge:       64_000,
	QAAuthor:      200_000,
	QAAnalyst:     200_000,
	QAVoiceWriter: 200_000,
	QAResearcher:  200_000,
	QAExplorer:    200_000,
}

// ContextWindow returns the default token window of a logical model, 0 for
// qa-embed and unknown names.
func ContextWindow(logical string) int { return contextWindows[logical] }

// defaultTemperature returns the temperature a logical model uses when neither
// the request nor the route sets one: 0 for the judge and the planner so their
// answers repeat, none (the provider default) for the rest.
func defaultTemperature(logical string) (float64, bool) {
	switch logical {
	case QAJudge, QAPlanner:
		return 0, true
	}
	return 0, false
}

// defaultMaxTokens is the output cap assumed when neither the request nor the
// route sets one.
const defaultMaxTokens = 4096
