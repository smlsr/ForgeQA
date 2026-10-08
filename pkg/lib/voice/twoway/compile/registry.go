package compile

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Artifact is one row of the artifact registry (voice.yaml artifacts[]): an
// output twoway writes for a call and the paths an expectation may address in
// it. Adding a row makes the source compilable at once.
type Artifact struct {
	// Source is the upper-case name a test uses, for example TRANSCRIPT.
	Source string `json:"source" yaml:"source"`
	// ObjectSuffix is appended to the transaction id to name the bucket object.
	ObjectSuffix string `json:"objectSuffix" yaml:"objectSuffix"`
	// Required marks an object twoway loads for every full test.
	Required bool `json:"required,omitempty" yaml:"required,omitempty"`
	// RequiresFeature names the route feature that must be on for twoway to
	// write the object, for example qa_scoring.
	RequiresFeature string `json:"requiresFeature,omitempty" yaml:"requiresFeature,omitempty"`
	// FieldMap maps a path to its value type (int, string, bool).
	FieldMap map[string]string `json:"fieldMap,omitempty" yaml:"fieldMap,omitempty"`
	// WellKnownPaths lists the paths the linter accepts without a sample.
	WellKnownPaths []string `json:"wellKnownPaths,omitempty" yaml:"wellKnownPaths,omitempty"`
	// SampleRef points at an example object that shows the shape.
	SampleRef string `json:"sampleRef,omitempty" yaml:"sampleRef,omitempty"`
}

// Registry is the list of artifact rows. Order is the order sources are
// offered when an expectation names a location but no source.
type Registry []Artifact

var sourceNameRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// LoadRegistry reads the artifacts list of a voice.yaml document.
func LoadRegistry(r io.Reader) (Registry, error) {
	var doc struct {
		Artifacts []Artifact `yaml:"artifacts"`
	}
	if err := yaml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, fmt.Errorf("compile: read artifact registry: %w", err)
	}
	return Registry(doc.Artifacts), nil
}

// FromPort converts the registry the ports.TwowayCompiler receives. The port
// carries only the source name and its well-known paths, so the object suffix
// follows the convention <tid>_<source>.json.
func FromPort(rows []common.ArtifactSource) Registry {
	reg := make(Registry, 0, len(rows))
	for _, r := range rows {
		reg = append(reg, Artifact{
			Source:         r.Name,
			ObjectSuffix:   "_" + strings.ToLower(r.Name) + ".json",
			WellKnownPaths: slices.Clone(r.WellKnownPaths),
		})
	}
	return reg
}

// Lookup returns the row of a source.
func (r Registry) Lookup(source string) (Artifact, bool) {
	for _, a := range r {
		if a.Source == source {
			return a, true
		}
	}
	return Artifact{}, false
}

// With returns a copy of the registry with the row added, or replacing the
// row of the same source.
func (r Registry) With(row Artifact) Registry {
	out := slices.Clone(r)
	for i := range out {
		if out[i].Source == row.Source {
			out[i] = row
			return out
		}
	}
	return append(out, row)
}

// Validate returns one message per problem: a source that is not upper case, a
// duplicate source, a suffix that is not a .json object name.
func (r Registry) Validate() []string {
	var problems []string
	seen := map[string]bool{}
	for i, a := range r {
		switch {
		case !sourceNameRe.MatchString(a.Source):
			problems = append(problems, fmt.Sprintf("row %d: source %q must be upper case letters, digits and underscores", i+1, a.Source))
			continue
		case seen[a.Source]:
			problems = append(problems, fmt.Sprintf("row %d: source %s is listed twice", i+1, a.Source))
		}
		seen[a.Source] = true
		if a.Source != SourceAPP && !strings.HasSuffix(a.ObjectSuffix, ".json") {
			problems = append(problems, fmt.Sprintf("row %d: objectSuffix %q of %s must end in .json", i+1, a.ObjectSuffix, a.Source))
		}
	}
	return problems
}

// Sources returns the registry in the shape the port uses.
func (r Registry) Sources() []common.ArtifactSource {
	out := make([]common.ArtifactSource, 0, len(r))
	for _, a := range r {
		paths := slices.Clone(a.WellKnownPaths)
		for p := range a.FieldMap {
			if !slices.Contains(paths, p) {
				paths = append(paths, p)
			}
		}
		sort.Strings(paths)
		out = append(out, common.ArtifactSource{Name: a.Source, WellKnownPaths: paths})
	}
	return out
}

func (a Artifact) paths() map[string]bool {
	set := make(map[string]bool, len(a.WellKnownPaths)+len(a.FieldMap))
	for _, p := range a.WellKnownPaths {
		set[normalize(p)] = true
	}
	for p := range a.FieldMap {
		set[normalize(p)] = true
	}
	return set
}

// knows reports whether the location is a well-known path of the source, or a
// parent of one (an expectation may assert an object is present).
func (a Artifact) knows(location string) bool {
	want := normalize(location)
	for p := range a.paths() {
		if p == want || strings.HasPrefix(p, want+".") {
			return true
		}
	}
	return false
}

// valueTypeOf returns the type the field map gives a path, or "".
func (a Artifact) valueTypeOf(location string) string {
	want := normalize(location)
	for p, vt := range a.FieldMap {
		if normalize(p) == want {
			return vt
		}
	}
	return ""
}

// infer returns the sources whose paths include the location, in registry order.
func (r Registry) infer(location string) []string {
	var out []string
	for _, a := range r {
		if a.knows(location) {
			out = append(out, a.Source)
		}
	}
	return out
}

func pathMap(prefix string, fields map[string]string) map[string]string {
	out := make(map[string]string, len(fields))
	for k, v := range fields {
		out[prefix+k] = v
	}
	return out
}

func merge(maps ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func seedRow(a Artifact) Artifact {
	for p := range a.FieldMap {
		a.WellKnownPaths = append(a.WellKnownPaths, p)
	}
	sort.Strings(a.WellKnownPaths)
	return a
}

func typed(vt string, names ...string) map[string]string {
	out := make(map[string]string, len(names))
	for _, n := range names {
		out[n] = vt
	}
	return out
}

// DefaultRegistry returns the artifacts of FORGEQA/spec/VOICE-TWOWAY.md. Every
// call returns a fresh copy a caller may extend.
func DefaultRegistry() Registry {
	session := "sessions[<cid>]."
	stats := merge(
		typed("string", "transaction_id", "start_time", "end_time", "client_id", "subclient_id", "metadata"),
		typed("int", "legs", "errors"),
		pathMap(session, merge(
			typed("string", "session_id", "reference_id", "start_time", "end_time", "session_type"),
			pathMap("telephony.", merge(
				typed("string", "call_id", "answer_time", "direction", "ani", "dnis", "trunk_name", "last_rx", "bye_ts"),
				typed("int", "error_code", "rtp_rx", "rtp_tx", "dtmf_count", "buffer_len"),
				typed("bool", "bye_rx", "bye_tx", "auto_close", "is_agent"),
			)),
			typed("int",
				"asr_chunks", "asr_emit", "asr_errors", "asr_words", "asr_characters",
				"slm_chunks", "slm_errors", "slm_time", "slm_time_max", "slm_words_in", "slm_tokens_in",
				"slm_characters_in", "slm_words_out", "slm_tokens_out", "slm_characters_out",
				"translation_chunks", "translation_errors", "translation_time", "translation_time_max",
				"translation_words_in", "translation_words_out", "translation_characters_in", "translation_characters_out",
				"tts_chunks", "tts_errors", "tts_time", "tts_time_max", "tts_words_in", "tts_characters_in",
				"asr_handoff_latency_ms", "asr_handoff_latency_max_ms",
				"translation_latency_ms", "translation_latency_max_ms",
				"tts_latency_ms", "tts_latency_max_ms", "tts_ttfa_ms", "tts_ttfa_max_ms",
				"e2e_latency_ms", "e2e_latency_max_ms",
			),
		)),
	)
	transcript := merge(
		typed("string", "callid", "reference", "timestamp", "startts", "endts", "source", "target", "ani"),
		typed("int", "lines"),
		pathMap("elements[].", merge(
			typed("string", "participant", "timestamp", "text", "translated", "source", "target", "quality_flags"),
			typed("int", "index"),
		)),
	)
	qa := merge(
		typed("string", "intent_primary", "intent_secondary", "resolved_primary", "resolved_secondary", "next_steps",
			"negative_sentiment_warning", "negative_sentiment_recipient", "transferred_reason", "style", "education_steps"),
		typed("int", "hold_time", "dead_air_time"),
		typed("bool", "education_csat", "education_faq", "unethical_selling", "filler_warning", "active_listening",
			"transferred", "education_resolution", "branding_closing", "unethical_practices", "negative_sentiment",
			"personal_connection", "disconnected", "greeting", "branding_greeting", "confirming_statement",
			"too_polite", "hold_time_excessive", "non_responsive"),
	)
	score := merge(
		typed("string", "call_id", "transaction_id"),
		pathMap("analysis.", merge(
			typed("int", "ttec_pq_score.score", "csat_score.score", "cr_score.score", "sentiment_scores.caller_sentiment",
				"sentence_error_analysis.total_sentences", "word_error_analysis.total_words"),
			typed("string", "ttec_pq_score.rationale", "csat_score.rationale", "cr_score.rationale", "sentiment_scores.rationale",
				"sentence_error_analysis.error_rate_percentage", "word_error_analysis.error_rate_percentage"),
		)),
	)
	return Registry{
		seedRow(Artifact{Source: SourceTranscript, ObjectSuffix: ".json", Required: true, FieldMap: transcript, SampleRef: "FORGEQA/e2e-spec/examples/artifacts/sample_transcript.json"}),
		seedRow(Artifact{Source: SourceStats, ObjectSuffix: "_stats.json", Required: true, FieldMap: stats, SampleRef: "FORGEQA/e2e-spec/examples/artifacts/sample_stats.json"}),
		seedRow(Artifact{Source: SourceQA, ObjectSuffix: "_qa.json", Required: true, RequiresFeature: "qa_scoring", FieldMap: qa, SampleRef: "FORGEQA/e2e-spec/examples/artifacts/sample_qa.json"}),
		seedRow(Artifact{Source: SourceScore, ObjectSuffix: "_score.json", Required: true, RequiresFeature: "translation_scoring", FieldMap: score, SampleRef: "FORGEQA/e2e-spec/examples/artifacts/sample_score.json"}),
		seedRow(Artifact{Source: SourceAPP, FieldMap: typed("string", "TransactionID", "ServerCID", "ClientCID")}),
	}
}
