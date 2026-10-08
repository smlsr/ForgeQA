package s04scores

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Normalization caps. A count at or above its cap normalizes to 1.
const (
	capFiles        = 25
	capServices     = 5
	capCallers      = 40
	capIntegrations = 4
	capBlastInteg   = 3
	capSharedMods   = 2
	capConfigKeys   = 3
	capUIVoice      = 4
	capEnvNeeds     = 4
	capTestKinds    = 5
	capEnvProv      = 3
	capNonDeterm    = 4
	capObservable   = 4
	capCoverage     = 10

	defaultNovelty = 0.5
	defaultCovGap  = 0.5
)

// Input is everything the numbers depend on. Two equal Inputs give equal scores.
type Input struct {
	// Impact is the S03 impact set.
	Impact common.ImpactSet
	// Callers is the number of distinct callers of the impacted symbols. It is
	// the fan-in of the change.
	Callers int
	// Ticket is the normalized ticket; its text and technical details feed the
	// factors that read prose (concurrency, non-determinism, environment needs).
	Ticket common.Ticket
	// Brief is the S03b code brief, when the run has one.
	Brief *common.CodeBrief
	// Similarity is the highest similarity of this ticket to a previous ticket
	// in the same areas, 0 to 1. Nil means there is no history, and novelty
	// falls back to 0.5.
	Similarity *float64
}

type factorDef struct {
	name  string
	label string
	eval  func(in *Input) (value float64, evidence string)
}

var (
	taskFactors = []factorDef{
		{FactorFilesServices, "files and services", evalFilesServices},
		{FactorIntegrations, "integrations", evalIntegrations},
		{FactorDataState, "data and state", evalDataState},
		{FactorConcurrency, "concurrency", evalConcurrency},
		{FactorUIVoice, "UI and voice", evalUIVoice},
		{FactorEnvNeeds, "environment needs", evalEnvNeeds},
		{FactorNovelty, "novelty", evalNovelty},
	}
	testingFactors = []factorDef{
		{FactorTestKinds, "test kinds", evalTestKinds},
		{FactorEnvProvisioning, "environment provisioning", evalEnvProvisioning},
		{FactorDataSetup, "data setup", evalDataSetup},
		{FactorNonDeterminism, "non-determinism", evalNonDeterminism},
		{FactorVoiceRealtime, "voice and real-time", evalVoiceRealtime},
		{FactorObservability, "observability", evalObservability},
		{FactorCoverageInverse, "existing coverage gap", evalCoverageGap},
	}
	blastFactors = []factorDef{
		{FactorFanIn, "fan-in", evalFanIn},
		{FactorSharedModules, "shared modules", evalSharedModules},
		{FactorSchemaChanges, "schema changes", evalSchemaChanges},
		{FactorBlastIntegrations, "integrations", evalBlastIntegrations},
		{FactorAPIBreaking, "breaking API", evalAPIBreaking},
		{FactorConfigFlags, "config and flags", evalConfigFlags},
	}
)

func factorsOf(kind string) []factorDef {
	switch kind {
	case KindTask:
		return taskFactors
	case KindTesting:
		return testingFactors
	default:
		return blastFactors
	}
}

func labelOf(kind, name string) string {
	for _, f := range factorsOf(kind) {
		if f.name == name {
			return f.label
		}
	}
	return name
}

// capRatio is min(1, n/limit) for a non-negative n.
func capRatio(n, limit int) float64 {
	if n <= 0 || limit <= 0 {
		return 0
	}
	return math.Min(1, float64(n)/float64(limit))
}

// tiers maps a count to 0 (none), 0.5 (one) or 1 (two or more).
func tiers(n int) float64 {
	switch {
	case n <= 0:
		return 0
	case n == 1:
		return 0.5
	default:
		return 1
	}
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

func clamp01(v float64) float64 { return math.Min(1, math.Max(0, v)) }

func evalFilesServices(in *Input) (float64, string) {
	f, s := len(in.Impact.Files), len(in.Impact.Services)
	v := math.Max(capRatio(f, capFiles), capRatio(s, capServices))
	return v, fmt.Sprintf("%d files (cap %d), %d services (cap %d)", f, capFiles, s, capServices)
}

func evalIntegrations(in *Input) (float64, string) {
	n := len(in.Impact.Integrations)
	return capRatio(n, capIntegrations), fmt.Sprintf("%d integrations (cap %d)", n, capIntegrations)
}

func dataSignals(in *Input) int {
	n := len(in.Impact.SchemaEntities)
	if d := in.Ticket.TechnicalDetails; d != nil && migrationShips(d.DataMigration) && n == 0 {
		n = 1
	}
	return n
}

func migrationShips(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s != "" && s != "none" && s != "n/a"
}

func evalDataState(in *Input) (float64, string) {
	n := dataSignals(in)
	return tiers(n), fmt.Sprintf("%d schema entities or migrations (0, 1, 2 or more)", n)
}

var concurrencyWords = []string{"async", "channel", "concurren", "goroutine", "idempoten", "lock", "mutex", "parallel", "queue", "race", "retry", "stream", "worker"}

var nonDeterminismWords = []string{"async", "backoff", "eventually", "polling", "random", "retry", "timeout", "websocket", "stream", "timing"}

var realtimeWords = []string{"real-time", "realtime", "sip", "stream", "telephony", "webrtc", "websocket"}

func ticketText(in *Input) string {
	return ticketBody(in, true)
}

// ticketBody is the ticket text with the brief's testing risks optional, for
// factors that count those risks separately.
func ticketBody(in *Input, withRisks bool) string {
	t := &in.Ticket
	var b strings.Builder
	b.WriteString(t.Summary + " " + t.Why + " " + t.What + " " + t.Notes)
	for _, ac := range t.AcceptanceCriteria {
		b.WriteString(" " + ac.Text)
	}
	for _, n := range t.NFRs {
		b.WriteString(" " + n.Text)
	}
	if t.TechnicalDetails != nil {
		b.WriteString(" " + t.TechnicalDetails.ImplementerNotes + " " + t.TechnicalDetails.Idempotency)
	}
	if in.Brief != nil {
		for _, w := range in.Brief.Workflows {
			b.WriteString(" " + w.Name)
		}
		if withRisks {
			b.WriteString(" " + strings.Join(in.Brief.TestingRisks, " "))
		}
	}
	return strings.ToLower(b.String())
}

// hits returns the words that start a token of text. Tokens are runs of
// letters, digits and hyphens, so "sip" does not match "description".
func hits(text string, words []string) []string {
	tokens := strings.FieldsFunc(text, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-')
	})
	var out []string
	for _, w := range words {
		for _, t := range tokens {
			if strings.HasPrefix(t, w) {
				out = append(out, w)
				break
			}
		}
	}
	return out
}

func evalConcurrency(in *Input) (float64, string) {
	h := hits(ticketText(in), concurrencyWords)
	return capRatio(len(h), 3), fmt.Sprintf("%d concurrency terms (cap 3): %s", len(h), listOrNone(h))
}

func evalUIVoice(in *Input) (float64, string) {
	ui, vo := len(in.Impact.UIRoutes), len(in.Impact.VoiceSurfaces)
	return capRatio(ui+vo, capUIVoice), fmt.Sprintf("%d UI routes + %d voice surfaces (cap %d)", ui, vo, capUIVoice)
}

func envNeeds(in *Input) []string {
	set := map[string]bool{}
	if d := in.Ticket.TechnicalDetails; d != nil {
		for _, v := range d.Vendors {
			set["vendor:"+v] = true
		}
	}
	if r := in.Ticket.DependenciesRisks; r != nil {
		for _, v := range r.VendorsInTest {
			set["vendor:"+v] = true
		}
	}
	if e := in.Ticket.Environment; e != nil && e.Name != "" && e.Name != "local-compose" {
		set["env:"+e.Name] = true
	}
	for _, i := range in.Impact.Integrations {
		set["integration:"+i] = true
	}
	return sortedKeys(set)
}

func evalEnvNeeds(in *Input) (float64, string) {
	n := envNeeds(in)
	return capRatio(len(n), capEnvNeeds), fmt.Sprintf("%d environment needs (cap %d): %s", len(n), capEnvNeeds, listOrNone(n))
}

func evalNovelty(in *Input) (float64, string) {
	if in.Similarity == nil {
		return defaultNovelty, "no history of similar tickets in these areas: default 0.5"
	}
	s := clamp01(*in.Similarity)
	return 1 - s, fmt.Sprintf("1 - %.4f similarity to the closest previous ticket in the same areas", s)
}

// impliedTestKinds are the kinds of test the impact set calls for.
func impliedTestKinds(in *Input) []string {
	kinds := []string{string(common.TestKindUnit)}
	if len(in.Impact.Integrations) > 0 || len(in.Impact.Services) > 1 {
		kinds = append(kinds, string(common.TestKindIntegration))
	}
	if len(in.Impact.APIOperations) > 0 {
		kinds = append(kinds, string(common.TestKindApi))
	}
	if hasBreaking(in) {
		kinds = append(kinds, string(common.TestKindContract))
	}
	if len(in.Impact.UIRoutes) > 0 {
		kinds = append(kinds, string(common.TestKindUi))
	}
	if len(in.Impact.VoiceSurfaces) > 0 {
		kinds = append(kinds, string(common.TestKindVoice))
	}
	if dataSignals(in) > 0 {
		kinds = append(kinds, string(common.TestKindData))
	}
	if observableCount(in) > 0 {
		kinds = append(kinds, string(common.TestKindObservability))
	}
	return kinds
}

func evalTestKinds(in *Input) (float64, string) {
	k := impliedTestKinds(in)
	return capRatio(len(k), capTestKinds), fmt.Sprintf("%d test kinds (cap %d): %s", len(k), capTestKinds, strings.Join(k, ", "))
}

func evalEnvProvisioning(in *Input) (float64, string) {
	extra := 0
	if s := len(in.Impact.Services); s > 1 {
		extra = s - 1
	}
	vendors := 0
	if r := in.Ticket.DependenciesRisks; r != nil {
		vendors = len(r.VendorsInTest)
	}
	n := len(in.Impact.Integrations) + extra + vendors
	return capRatio(n, capEnvProv), fmt.Sprintf("%d integrations + %d extra services + %d vendors in test (cap %d)", len(in.Impact.Integrations), extra, vendors, capEnvProv)
}

func evalDataSetup(in *Input) (float64, string) {
	n := dataSignals(in)
	return tiers(n), fmt.Sprintf("%d schema entities or migrations need seeded data (0, 1, 2 or more)", n)
}

func evalNonDeterminism(in *Input) (float64, string) {
	h := hits(ticketBody(in, false), nonDeterminismWords)
	risks := 0
	if in.Brief != nil {
		risks = len(in.Brief.TestingRisks)
	}
	return capRatio(len(h)+risks, capNonDeterm), fmt.Sprintf("%d timing terms (%s) + %d brief testing risks (cap %d)", len(h), listOrNone(h), risks, capNonDeterm)
}

func evalVoiceRealtime(in *Input) (float64, string) {
	vo := len(in.Impact.VoiceSurfaces)
	h := hits(ticketText(in), realtimeWords)
	v := math.Min(1, float64(vo)/2)
	if len(h) > 0 {
		v = math.Min(1, v+0.5)
	}
	return v, fmt.Sprintf("%d voice surfaces (cap 2) plus 0.5 for real-time terms (%s)", vo, listOrNone(h))
}

func observableCount(in *Input) int {
	n := 0
	if l := in.Ticket.Logging; l != nil {
		n += len(l.Events)
	}
	if m := in.Ticket.Metrics; m != nil {
		n += len(m.Metrics) + len(m.Alerts)
	}
	return n
}

func evalObservability(in *Input) (float64, string) {
	n := observableCount(in)
	return capRatio(n, capObservable), fmt.Sprintf("%d log events, metrics and alerts (cap %d)", n, capObservable)
}

func evalCoverageGap(in *Input) (float64, string) {
	if in.Brief == nil {
		return defaultCovGap, "no code brief, so existing coverage is unknown: default 0.5"
	}
	n := len(in.Brief.ExistingTests)
	return 1 - capRatio(n, capCoverage), fmt.Sprintf("1 - %d existing tests / %d", n, capCoverage)
}

func evalFanIn(in *Input) (float64, string) {
	return capRatio(in.Callers, capCallers), fmt.Sprintf("%d callers (cap %d)", in.Callers, capCallers)
}

func evalSharedModules(in *Input) (float64, string) {
	n := len(in.Impact.SharedModules)
	return capRatio(n, capSharedMods), fmt.Sprintf("%d shared modules (cap %d)", n, capSharedMods)
}

func evalSchemaChanges(in *Input) (float64, string) {
	n := len(in.Impact.SchemaEntities)
	return tiers(n), fmt.Sprintf("%d schema entities (0, 1, 2 or more)", n)
}

func evalBlastIntegrations(in *Input) (float64, string) {
	n := len(in.Impact.Integrations)
	return capRatio(n, capBlastInteg), fmt.Sprintf("%d integrations (cap %d)", n, capBlastInteg)
}

func hasBreaking(in *Input) bool {
	for _, op := range in.Impact.APIOperations {
		if op.Change == "breaking" || op.Change == "removed" {
			return true
		}
	}
	if d := in.Ticket.TechnicalDetails; d != nil {
		return strings.HasPrefix(strings.ToLower(strings.TrimSpace(d.APIContract)), "breaking")
	}
	return false
}

func evalAPIBreaking(in *Input) (float64, string) {
	if hasBreaking(in) {
		return 1, "a breaking or removed API operation"
	}
	return 0, "no breaking API operation"
}

func evalConfigFlags(in *Input) (float64, string) {
	set := map[string]bool{}
	for _, k := range in.Impact.ConfigKeys {
		set[k] = true
	}
	if d := in.Ticket.TechnicalDetails; d != nil {
		for _, k := range d.ConfigKeys {
			set[k] = true
		}
	}
	n := len(set)
	return capRatio(n, capConfigKeys), fmt.Sprintf("%d config or flag keys (cap %d)", n, capConfigKeys)
}

func listOrNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	items = append([]string(nil), items...)
	sort.Strings(items)
	return strings.Join(items, ", ")
}
