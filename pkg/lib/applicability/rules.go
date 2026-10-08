package applicability

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

type answer int

const (
	answerNo answer = iota
	answerYes
	// answerMaybe asks the planner. Only a rule that cannot decide from the
	// structured inputs returns it.
	answerMaybe
)

// outcome is what one rule says about one kind.
type outcome struct {
	answer answer
	reason string
	// quote is the ticket phrase behind an answerMaybe.
	quote string
}

func yes(format string, args ...any) outcome {
	return outcome{answer: answerYes, reason: fmt.Sprintf(format, args...)}
}

func no(reason string) outcome { return outcome{answer: answerNo, reason: reason} }

// evalCtx is what a rule reads: the input, the ticket's criteria and the
// decisions already settled for earlier kinds (ui before visual and a11y).
type evalCtx struct {
	in       Input
	acs      []snippet
	settled  map[common.TestKind]bool
	allText  []snippet
	nfrTexts []snippet
}

type rule struct {
	kind common.TestKind
	run  func(*evalCtx) outcome
}

// rules lists one rule per TestKind in declaration order. The order matters:
// visual and a11y read the settled ui decision.
var rules = []rule{
	{common.TestKindUnit, func(*evalCtx) outcome { return yes("unit tests are always considered") }},
	{common.TestKindIntegration, func(*evalCtx) outcome { return yes("integration tests are always considered") }},
	{common.TestKindApi, ruleAPI},
	{common.TestKindContract, ruleContract},
	{common.TestKindUi, ruleUI},
	{common.TestKindVisual, ruleVisual},
	{common.TestKindA11y, ruleA11y},
	{common.TestKindPerf, rulePerf},
	{common.TestKindSecurity, ruleSecurity},
	{common.TestKindAi, ruleAI},
	{common.TestKindObservability, ruleObservability},
	{common.TestKindVoice, ruleVoice},
	{common.TestKindData, ruleData},
	{common.TestKindCli, ruleCLI},
	{common.TestKindCustom, ruleCustom},
	{common.TestKindManual, ruleManual},
}

var httpIntegration = regexp.MustCompile(`(?i)\b(https?|rest|webhooks?|api)\b`)

func openAPIPresent(c *evalCtx) bool {
	return c.in.Repo.OpenAPIPresent || len(c.in.Config.OpenAPI) > 0
}

func ruleAPI(c *evalCtx) outcome {
	in := c.in
	if n := len(in.Impact.APIOperations); n > 0 {
		return yes("%s in the impact set", plural(n, "API operation", "API operations"))
	}
	if openAPIPresent(c) {
		return yes("an OpenAPI document is present")
	}
	if in.Ticket.Layer == common.LayerBackend {
		if in.Repo.HTTPIntegrations {
			return yes("backend ticket with HTTP integrations")
		}
		for _, name := range in.Impact.Integrations {
			if httpIntegration.MatchString(name) {
				return yes("backend ticket touching the %q integration", name)
			}
		}
	}
	return no("no API operations in the impact set, no OpenAPI document, no HTTP integrations on a backend ticket")
}

func ruleContract(c *evalCtx) outcome {
	if !openAPIPresent(c) {
		return no("no OpenAPI document, so there is no contract to test")
	}
	breaking := strings.HasPrefix(strings.ToLower(strings.TrimSpace(contractText(c.in.Ticket))), "breaking")
	for _, op := range c.in.Impact.APIOperations {
		if op.Change == "breaking" {
			breaking = true
		}
	}
	switch {
	case breaking:
		return yes("an OpenAPI document is present and the API change is breaking")
	case c.in.Repo.ConsumerTests:
		return yes("an OpenAPI document is present and consumer tests exist")
	}
	return no("the API change is not breaking and no consumer tests exist")
}

func contractText(t common.Ticket) string {
	if t.TechnicalDetails == nil {
		return ""
	}
	return t.TechnicalDetails.APIContract
}

func ruleUI(c *evalCtx) outcome {
	in := c.in
	if n := len(in.Impact.UIRoutes); n > 0 {
		return yes("%s in the impact set", plural(n, "UI route", "UI routes"))
	}
	if in.Ticket.Layer == common.LayerUi || in.Ticket.Layer == common.LayerFullStack {
		return yes("the ticket layer is %s", in.Ticket.Layer)
	}
	return no(fmt.Sprintf("no UI routes in the impact set and the ticket layer is %s, not ui or full_stack", layerName(in.Ticket.Layer)))
}

func layerName(l common.Layer) string {
	if l == "" {
		return "unset"
	}
	return string(l)
}

func ruleVisual(c *evalCtx) outcome {
	if !c.settled[common.TestKindUi] {
		return no("UI tests do not apply, so there is nothing to compare visually")
	}
	if c.in.Repo.VisualBaseline || (c.in.Ticket.UserInterface != nil && c.in.Ticket.UserInterface.VisualBaseline != "") {
		return yes("UI tests apply and a visual baseline is configured")
	}
	return no("no visual baseline is configured")
}

func ruleA11y(c *evalCtx) outcome {
	if c.settled[common.TestKindUi] {
		return yes("UI tests apply")
	}
	return no("UI tests do not apply")
}

func rulePerf(c *evalCtx) outcome {
	for _, s := range c.nfrTexts {
		if m := perfQuantity.FindString(s.text); m != "" {
			return yes("%s sets a measurable target (%q)", s.label, m)
		}
	}
	if label, word, ok := firstWord(c.acs, perfWord, nil); ok {
		return yes("%s mentions %q", label, strings.ToLower(word))
	}
	return no("no NFR with a number and unit, and no criterion mentions load, latency or throughput")
}

func ruleSecurity(c *evalCtx) outcome {
	for _, name := range c.in.Impact.Integrations {
		if securityIntegration.MatchString(name) {
			return yes("the %q integration touches authentication or payment", name)
		}
	}
	if label, word, ok := firstWord(c.acs, securityWord, nil); ok {
		return yes("%s mentions %q", label, strings.ToLower(word))
	}
	return no("no authentication or payment integration, and no criterion mentions security")
}

func ruleAI(c *evalCtx) outcome {
	if c.in.Repo.EvalsDir {
		return yes("the repository has an evals/ directory")
	}
	if label, word, ok := firstWord(c.acs, aiWord, notAIModel); ok {
		return yes("%s mentions %q", label, strings.ToLower(word))
	}
	return no("no evals/ directory, and no criterion mentions a model or prompt")
}

func ruleObservability(c *evalCtx) outcome {
	if label, word, ok := firstWord(c.acs, observeWord, notALogEvent); ok {
		return yes("%s mentions %q", label, strings.ToLower(word))
	}
	switch kind := strings.ToLower(strings.TrimSpace(c.in.Repo.ServiceKind)); kind {
	case "logger", "collector", "pipeline":
		return yes("the service kind is %s", kind)
	}
	t := c.in.Ticket
	if (t.Logging != nil && len(t.Logging.Events) > 0) ||
		(t.Metrics != nil && (len(t.Metrics.Metrics) > 0 || len(t.Metrics.Alerts) > 0 || t.Metrics.Dashboard != "")) {
		return yes("the ticket defines log events or metrics")
	}
	return no("no criterion mentions logs, metrics, alerts or dashboards, the service is not a logger, collector or pipeline, and the ticket defines no log events or metrics")
}

const noVoiceReason = "no voice surfaces, no voice area, not requested"

// ruleVoice is strictly opt-in: a voice surface, a voice area label, an area
// flag, or an explicit request in the ticket text, which only the planner can
// confirm.
func ruleVoice(c *evalCtx) outcome {
	in := c.in
	if len(in.Impact.VoiceSurfaces) > 0 {
		surface := in.Impact.VoiceSurfaces[0]
		if cfg := in.Config.Voice; cfg != nil {
			for _, s := range in.Impact.VoiceSurfaces {
				if p, ok := matchVoicePath(cfg.Paths, s); ok {
					return yes("voice surface %q matches voice.paths entry %q", s, p)
				}
			}
		}
		return yes("voice surface %q is in the impact set", surface)
	}
	if cfg := in.Config.Voice; cfg != nil {
		for _, tag := range in.Areas.Applied {
			for _, label := range cfg.AreaLabels {
				if strings.EqualFold(tag.Area, label) {
					return yes("area %q is in voice.areaLabels", tag.Area)
				}
			}
		}
	}
	if in.Repo.AreaVoice {
		return yes("an area of the ticket is flagged voice")
	}
	if quote, ok := voiceAsk(c.allText); ok {
		return outcome{answer: answerMaybe, quote: quote, reason: noVoiceReason}
	}
	return no(noVoiceReason)
}

// matchVoicePath returns the voice.paths entry that covers surface: equal, a
// directory prefix, or a path.Match glob.
func matchVoicePath(paths []string, surface string) (string, bool) {
	for _, p := range paths {
		dir := strings.TrimSuffix(p, "/")
		if p == surface || (dir != "" && strings.HasPrefix(surface, dir+"/")) {
			return p, true
		}
		if ok, err := path.Match(p, surface); err == nil && ok {
			return p, true
		}
	}
	return "", false
}

func ruleData(c *evalCtx) outcome {
	in := c.in
	if n := len(in.Impact.SchemaEntities); n > 0 {
		return yes("%s change: %s", plural(n, "schema entity", "schema entities"), strings.Join(in.Impact.SchemaEntities, ", "))
	}
	if td := in.Ticket.TechnicalDetails; td != nil {
		switch m := strings.ToLower(strings.TrimSpace(td.DataMigration)); m {
		case "", "none", "n/a", "no":
		default:
			return yes("the ticket ships a data migration: %s", clip(td.DataMigration, 80))
		}
	}
	return no("no schema entities change and no data migration ships")
}

func ruleCLI(c *evalCtx) outcome {
	in := c.in
	for _, pkg := range in.Repo.CLIPackages {
		dir := strings.TrimSuffix(pkg, "/")
		for _, f := range in.Impact.Files {
			if strings.HasPrefix(f, dir+"/") {
				return yes("%s is a main package with flags and %s changes", dir, f)
			}
		}
		for _, s := range in.Impact.Services {
			if s == dir || strings.HasPrefix(s, dir+"/") {
				return yes("%s is a main package with flags and is in the impact set", dir)
			}
		}
	}
	return no("the impact set reaches no cmd main package with flags")
}

func ruleCustom(c *evalCtx) outcome {
	if c.in.Repo.VerifierManifests {
		return yes("verifier manifests exist")
	}
	return no("no verifier manifests exist")
}

func ruleManual(c *evalCtx) outcome {
	if c.in.Repo.ManualSteps {
		return yes("the test steps include a manual step")
	}
	return no("no test step is manual")
}
