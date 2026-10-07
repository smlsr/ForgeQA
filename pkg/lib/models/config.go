package models

import (
	"net/http"
	"strconv"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Environment variables of the router (docs/technical/contracts/CONFIG-KEYS.md).
const (
	EnvProvider        = "QA_MODEL_PROVIDER"
	EnvEndpoint        = "QA_MODEL_ENDPOINT"
	EnvAPIKeyRef       = "QA_MODEL_API_KEY_REF"
	EnvRunBudgetMicros = "QA_RUN_BUDGET_USD_MICROS_DEFAULT"
	EnvDebugDump       = "QA_MODEL_DEBUG_DUMP"
	envQAEnv           = "QA_ENV"
)

// Config is the env layer of the router.
type Config struct {
	// Provider is QA_MODEL_PROVIDER, the provider of a logical model that no
	// route row serves. Empty means such a model has no route.
	Provider string
	// Endpoint is QA_MODEL_ENDPOINT, the base URL of Provider.
	Endpoint string
	// KeyRef is QA_MODEL_API_KEY_REF, the secret reference of the API key.
	KeyRef string
	// RunBudgetMicros is QA_RUN_BUDGET_USD_MICROS_DEFAULT.
	RunBudgetMicros int64
	// DebugDumpDir is QA_MODEL_DEBUG_DUMP. It is honoured only when Env is dev.
	DebugDumpDir string
	// Env is QA_ENV.
	Env string
}

// ConfigFromEnv reads the router settings. An unparsable budget keeps the default.
func ConfigFromEnv(getenv func(string) string) Config {
	c := Config{
		Provider: getenv(EnvProvider), Endpoint: getenv(EnvEndpoint), KeyRef: getenv(EnvAPIKeyRef),
		RunBudgetMicros: DefaultRunBudgetMicros, DebugDumpDir: getenv(EnvDebugDump), Env: getenv(envQAEnv),
	}
	if n, err := strconv.ParseInt(getenv(EnvRunBudgetMicros), 10, 64); err == nil && n > 0 {
		c.RunBudgetMicros = n
	}
	return c
}

// DefaultProviders builds every adapter. The env endpoint applies to the env
// provider only; the others use their public endpoint (azure and vertex have
// none and need a Providers override in Options).
func DefaultProviders(cfg Config, secrets ports.SecretResolver, client *http.Client, clk clock.Clock) map[string]Provider {
	base := func(name string) HTTPConfig {
		h := HTTPConfig{KeyRef: cfg.KeyRef, Secrets: secrets, Client: client, Clock: clk}
		if name == cfg.Provider {
			h.Endpoint = cfg.Endpoint
		}
		return h
	}
	return map[string]Provider{
		ProviderBifrost:   NewBifrost(base(ProviderBifrost)),
		ProviderOpenAI:    NewOpenAI(base(ProviderOpenAI)),
		ProviderAnthropic: NewAnthropic(base(ProviderAnthropic)),
		ProviderVertex:    NewVertex(base(ProviderVertex)),
		ProviderAzure:     NewAzure(base(ProviderAzure)),
		ProviderOllama:    NewOllama(base(ProviderOllama)),
		ProviderMock:      NewMock(),
	}
}
