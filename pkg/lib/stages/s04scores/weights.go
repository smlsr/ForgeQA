package s04scores

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// Score kinds, in output order.
const (
	KindTask        = "task"
	KindTesting     = "testing"
	KindBlastRadius = "blastRadius"
)

// Factor names. A factor name is the key of its weight in thresholds.scoreWeights.
const (
	FactorFilesServices = "filesServices"
	FactorIntegrations  = "integrations"
	FactorDataState     = "dataState"
	FactorConcurrency   = "concurrency"
	FactorUIVoice       = "uiVoice"
	FactorEnvNeeds      = "envNeeds"
	FactorNovelty       = "novelty"

	FactorTestKinds         = "testKinds"
	FactorEnvProvisioning   = "envProvisioning"
	FactorDataSetup         = "dataSetup"
	FactorNonDeterminism    = "nonDeterminism"
	FactorVoiceRealtime     = "voiceRealtime"
	FactorObservability     = "observability"
	FactorCoverageInverse   = "coverageInverse"
	FactorFanIn             = "fanIn"
	FactorSharedModules     = "sharedModules"
	FactorSchemaChanges     = "schemaChanges"
	FactorBlastIntegrations = "blastIntegrations"
	FactorAPIBreaking       = "apiBreaking"
	FactorConfigFlags       = "configFlags"
)

// Weights holds the weight of every factor of every score, keyed by kind and
// then by factor name.
type Weights map[string]map[string]float64

// DefaultWeights returns the documented weights of PIPELINE.md S04. Each score's
// weights sum to 1.
func DefaultWeights() Weights {
	return Weights{
		KindTask: {
			FactorFilesServices: 0.20, FactorIntegrations: 0.15, FactorDataState: 0.15, FactorConcurrency: 0.15,
			FactorUIVoice: 0.15, FactorEnvNeeds: 0.10, FactorNovelty: 0.10,
		},
		KindTesting: {
			FactorTestKinds: 0.20, FactorEnvProvisioning: 0.15, FactorDataSetup: 0.15, FactorNonDeterminism: 0.15,
			FactorVoiceRealtime: 0.15, FactorObservability: 0.10, FactorCoverageInverse: 0.10,
		},
		KindBlastRadius: {
			FactorFanIn: 0.30, FactorSharedModules: 0.20, FactorSchemaChanges: 0.15, FactorBlastIntegrations: 0.15,
			FactorAPIBreaking: 0.10, FactorConfigFlags: 0.10,
		},
	}
}

// Clone returns a deep copy.
func (w Weights) Clone() Weights {
	out := make(Weights, len(w))
	for k, m := range w {
		c := make(map[string]float64, len(m))
		for n, v := range m {
			c[n] = v
		}
		out[k] = c
	}
	return out
}

// Validate checks that every kind and factor is known and every weight is in 0..1.
func (w Weights) Validate() error {
	def := DefaultWeights()
	for _, kind := range sortedKeys(w) {
		known, ok := def[kind]
		if !ok {
			return fmt.Errorf("s04scores: unknown score kind %q in scoreWeights", kind)
		}
		for _, name := range sortedKeys(w[kind]) {
			if _, ok := known[name]; !ok {
				return fmt.Errorf("s04scores: unknown factor %q for %s in scoreWeights", name, kind)
			}
			if v := w[kind][name]; v < 0 || v > 1 {
				return fmt.Errorf("s04scores: weight of %s.%s is %v, want 0 to 1", kind, name, v)
			}
		}
	}
	return nil
}

// WithOverrides returns the defaults with the weights named in override
// replacing the documented ones. Factors not named keep their default.
func WithOverrides(override Weights) (Weights, error) {
	if err := override.Validate(); err != nil {
		return nil, err
	}
	out := DefaultWeights()
	for kind, m := range override {
		for name, v := range m {
			out[kind][name] = v
		}
	}
	return out, nil
}

// ParseWeights reads the JSON value of thresholds.scoreWeights. An empty or
// null value gives the defaults.
func ParseWeights(raw json.RawMessage) (Weights, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return DefaultWeights(), nil
	}
	var override Weights
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&override); err != nil {
		return nil, fmt.Errorf("s04scores: parse scoreWeights: %w", err)
	}
	return WithOverrides(override)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
