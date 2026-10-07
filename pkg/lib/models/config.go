package models

import (
	"strconv"
	"strings"
)

// Environment keys of the router.
const (
	EnvProvider        = "QA_MODEL_PROVIDER"
	EnvEndpoint        = "QA_MODEL_ENDPOINT"
	EnvAPIKeyRef       = "QA_MODEL_API_KEY_REF"
	EnvRunBudgetMicros = "QA_RUN_BUDGET_USD_MICROS_DEFAULT"
	EnvDebugDump       = "QA_MODEL_DEBUG_DUMP"
	EnvQAEnv           = "QA_ENV"
)

// DefaultRunBudgetMicros is the per-run budget, 25 USD, when nothing sets one.
const DefaultRunBudgetMicros int64 = 25_000_000

// Endpoint says where one provider is and how to authenticate to it.
type Endpoint struct {
	// BaseURL is the scheme, host and any fixed path prefix. The adapter adds
	// the vendor path. Empty selects the vendor default where there is one.
	BaseURL string
	// APIKeyRef is a secret reference resolved per call through
	// ports.SecretResolver, for example store:model. Empty sends no credential.
	APIKeyRef string
	// APIVersion is the Azure OpenAI api-version query value; other providers
	// ignore it.
	APIVersion string
}

// Config is the environment-level setup of the router.
type Config struct {
	// Env is QA_ENV. QA_MODEL_DEBUG_DUMP only works when it is "dev".
	Env string
	// Provider is QA_MODEL_PROVIDER, the provider of the environment default
	// route. Empty means there is no environment default.
	Provider string
	// Endpoint is QA_MODEL_ENDPOINT and APIKeyRef is QA_MODEL_API_KEY_REF; they
	// apply to every provider that has no entry in Endpoints.
	Endpoint  string
	APIKeyRef string
	// Endpoints overrides Endpoint and APIKeyRef per provider name.
	Endpoints map[string]Endpoint
	// RunBudgetMicros is QA_RUN_BUDGET_USD_MICROS_DEFAULT.
	RunBudgetMicros int64
	// DebugDumpDir is QA_MODEL_DEBUG_DUMP.
	DebugDumpDir string
}

// ConfigFromEnv reads the router configuration through getenv. An unparsable
// or non-positive budget falls back to DefaultRunBudgetMicros.
func ConfigFromEnv(getenv func(string) string) Config {
	budget := DefaultRunBudgetMicros
	if n, err := strconv.ParseInt(strings.TrimSpace(getenv(EnvRunBudgetMicros)), 10, 64); err == nil && n > 0 {
		budget = n
	}
	return Config{
		Env:             getenv(EnvQAEnv),
		Provider:        strings.TrimSpace(getenv(EnvProvider)),
		Endpoint:        strings.TrimSpace(getenv(EnvEndpoint)),
		APIKeyRef:       strings.TrimSpace(getenv(EnvAPIKeyRef)),
		RunBudgetMicros: budget,
		DebugDumpDir:    strings.TrimSpace(getenv(EnvDebugDump)),
	}
}

func (c Config) endpointFor(provider string) Endpoint {
	if ep, ok := c.Endpoints[provider]; ok {
		return ep
	}
	return Endpoint{BaseURL: c.Endpoint, APIKeyRef: c.APIKeyRef}
}

func (c Config) runBudget() int64 {
	if c.RunBudgetMicros > 0 {
		return c.RunBudgetMicros
	}
	return DefaultRunBudgetMicros
}
