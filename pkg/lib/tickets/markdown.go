package tickets

import (
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

var (
	titleWithID = regexp.MustCompile(`^([A-Z][A-Z0-9]*-[A-Z]*[0-9]+)\s+(?:—|–|-|:)\s+(.+)$`)
	nfrLine     = regexp.MustCompile(`(?i)^(NFR-\d+)\s*(?:\([^)]*\))?\s*[:.]?\s+(.+)$`)
	mdLink      = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)
	bareURL     = regexp.MustCompile(`https?://[^\s)>\]]+`)
)

var metaLabels = labelSet{
	"issue type": "issuetype", "issuetype": "issuetype", "type": "issuetype",
	"priority": "priority", "labels": "labels", "layer": "layer",
	"systems": "systems", "areas proposed": "areas", "areas": "areas", "components": "areas",
	"forge repo": "repo", "forge mode": "mode", "parent": "parent", "blocked by": "blocked",
	"key": "key", "temp id": "tempid", "tempid": "tempid", "summary": "summary",
	"environment": "environment",
}

type parser struct {
	opt      Options
	tpl      Template
	warnings []Warning
}

func (p *parser) warn(code, section, msg string) {
	p.warnings = append(p.warnings, Warning{Code: code, Section: section, Message: msg})
}

// parseMarkdown reads template v3 markdown (and the looser pasted layouts the
// gate fixtures use) into a ticket.
func parseMarkdown(src string, source common.TicketSource, opt Options) (common.Ticket, []Warning, error) {
	p := &parser{opt: opt, tpl: opt.template()}
	d := splitDocument(src)
	t := common.Ticket{Source: source, IssueType: common.IssueTypeStory}

	p.meta(&t, d)

	if t.Summary == "" && d.title != "" {
		if m := titleWithID.FindStringSubmatch(d.title); m != nil {
			t.TempID, t.Summary = m[1], strings.TrimSpace(m[2])
		} else {
			t.Summary = d.title
		}
	}
	if t.Summary == "" {
		p.warn("summary_missing", "", "the ticket has no title line")
	}

	t.Why = p.text(d, secWhy)
	t.What = p.text(d, secWhat)
	if t.What == "" && !d.has(secWhat) && d.contextAsWhy && t.Summary != "" {
		t.What = t.Summary
		p.warn("what_from_summary", "what", "no What section; the title is used")
	}

	p.acceptance(&t, d)
	t.OutOfScope = p.outOfScope(d)
	t.TechnicalDetails = p.technical(d)
	t.FeatureFlag = p.featureFlag(d)
	t.ReleaseNotes = p.releaseNotes(d)
	t.UserInterface = p.userInterface(d)
	t.Logging = p.logging(d)
	t.Metrics = p.metrics(d)
	t.AnalyticsEvents = p.analytics(d)
	envFromMeta := t.Environment
	t.Environment = p.environment(d)
	if t.Environment == nil {
		t.Environment = envFromMeta
	}
	t.DependenciesRisks, t.Links = p.dependencies(d)
	t.Notes = p.text(d, secNotes)
	return t, p.warnings, nil
}

// text returns the cleaned prose of a section: markers removed, "not
// applicable" and placeholder-only bodies empty.
func (p *parser) text(d *document, k sectionKey) string {
	if !d.has(k) {
		return ""
	}
	body, n := stripMarkers(d.body(k))
	if n > 0 {
		p.warn("ai_expanded", string(k), "AI-expanded marker removed")
	}
	if notApplicable(body) || isPlaceholder(body) {
		return ""
	}
	return body
}

func (p *parser) meta(t *common.Ticket, d *document) {
	var lines []string
	for _, l := range d.preamble {
		tl := strings.TrimSpace(l)
		if strings.HasPrefix(tl, "|") {
			cells := strings.Split(strings.Trim(tl, "|"), "|")
			if len(cells) >= 2 {
				k := strings.TrimSpace(cells[0])
				if k == "" || strings.HasPrefix(k, "---") || strings.EqualFold(k, "field") {
					continue
				}
				v := strings.TrimSpace(aiExpanded.ReplaceAllString(strings.TrimSpace(cells[1]), ""))
				v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(aiAnywhereRe.ReplaceAllString(v, "")), "*"))
				lines = append(lines, k+": "+v)
			}
			continue
		}
		lines = append(lines, l)
	}
	entries, _ := scanLabeled(lines, metaLabels)
	for _, e := range entries {
		if e.value == "" {
			continue
		}
		switch e.key {
		case "issuetype":
			if v, ok := matchEnum(e.value, common.IssueType("").Values()); ok {
				t.IssueType = v
			} else {
				p.warn("unknown_issue_type", "", "issue type "+strconv.Quote(e.value)+" is not Story, Bug, Task or Spike")
			}
		case "priority":
			if v, ok := matchEnum(e.value, common.Priority("").Values()); ok {
				t.Priority = v
			} else {
				p.warn("unknown_priority", "", "priority "+strconv.Quote(e.value)+" is not known")
			}
		case "labels":
			t.Labels = splitList(e.value)
		case "layer":
			if v, ok := matchEnum(strings.ReplaceAll(strings.ReplaceAll(e.value, " ", "_"), "-", "_"), common.Layer("").Values()); ok {
				t.Layer = v
			} else {
				p.warn("unknown_layer", "", "layer "+strconv.Quote(e.value)+" is not known")
			}
		case "systems":
			for _, s := range splitList(e.value) {
				sys, comp, _ := strings.Cut(s, "/")
				t.Systems = append(t.Systems, common.TicketSystem{System: strings.TrimSpace(sys), Component: strings.TrimSpace(comp)})
			}
		case "areas":
			t.AreasProposed = splitList(e.value)
		case "repo":
			v := e.value
			t.ForgeRepo = &v
		case "mode":
			v := e.value
			t.ForgeMode = &v
		case "parent":
			v := e.value
			t.ParentTempID = &v
		case "blocked":
			t.BlockedByTempIDs = splitList(e.value)
		case "key":
			t.Key = e.value
		case "tempid":
			t.TempID = e.value
		case "summary":
			t.Summary = e.value
		case "environment":
			t.Environment = &common.TicketEnvironment{Name: e.value}
		}
	}
}

var aiAnywhereRe = regexp.MustCompile(`\s*\*?\(AI-expanded\b[^)]*\)\*?`)

// matchEnum finds the declared value that equals s ignoring case.
func matchEnum[T ~string](s string, values []T) (T, bool) {
	s = strings.TrimSpace(s)
	for _, v := range values {
		if strings.EqualFold(string(v), s) {
			return v, true
		}
	}
	var zero T
	return zero, false
}

// kindHint maps an AC tag to the AC kind it states.
func kindHint(tag string) (common.AcKind, bool) {
	n := strings.NewReplacer("_", " ", "-", " ").Replace(strings.ToLower(strings.TrimSpace(tag)))
	switch n {
	case "happy":
		return common.AcKindHappy, true
	case "negative":
		return common.AcKindNegative, true
	case "edge":
		return common.AcKindEdge, true
	case "nfr":
		return common.AcKindNfr, true
	case "flag off", "flagoff":
		return common.AcKindFlagOff, true
	case "flag on", "flagon":
		return common.AcKindFlagOn, true
	}
	return "", false
}

var explicitKind = regexp.MustCompile(`(?i)^\s*AC-\d+(?:\s*\([^)]*\))*\s*\[\s*\w+\s*\]`)

// parseACLine parses one acceptance criterion line. Kind hints in parentheses
// ("(negative)", "(flag off)") set the kind and are removed from Tags; what stays
// in Tags is the lifecycle tags such as proposed and declined.
func parseACLine(line string) (common.AcceptanceCriterion, bool) {
	stripped := stripListMarker(line)
	ac, err := common.ParseAcceptanceCriterion(stripped)
	if err != nil {
		return ac, false
	}
	explicit := explicitKind.MatchString(stripped)
	var keep []string
	hinted := common.AcKind("")
	for _, tag := range ac.Tags {
		if k, ok := kindHint(tag); ok {
			if hinted == "" {
				hinted = k
			}
			continue
		}
		keep = append(keep, tag)
	}
	if hinted != "" && !explicit {
		ac.Kind = hinted
	}
	ac.Tags = keep
	ac.Raw = strings.TrimSpace(line)
	return ac, true
}

func (p *parser) acceptance(t *common.Ticket, d *document) {
	var lines []string
	if d.has(secACs) {
		lines = d.sections[secACs]
	} else {
		for _, k := range d.order {
			lines = append(lines, d.sections[k]...)
		}
	}
	seen := map[int]bool{}
	var last *common.AcceptanceCriterion
	for _, raw := range lines {
		if strings.TrimSpace(raw) == "" {
			last = nil
			continue
		}
		if m := nfrLine.FindStringSubmatch(stripListMarker(raw)); m != nil {
			t.NFRs = append(t.NFRs, common.NFR{ID: strings.ToUpper(m[1]), Text: strings.TrimSpace(m[2])})
			last = nil
			continue
		}
		if ac, ok := parseACLine(raw); ok {
			if seen[ac.Number] {
				p.warn("duplicate_ac", "acceptanceCriteria", "AC-"+strconv.Itoa(ac.Number)+" appears twice; the first is kept")
				last = nil
				continue
			}
			seen[ac.Number] = true
			t.AcceptanceCriteria = append(t.AcceptanceCriteria, ac)
			last = &t.AcceptanceCriteria[len(t.AcceptanceCriteria)-1]
			continue
		}
		if cl, bare := cleanLine(raw); bare {
			p.warn("ai_expanded", "acceptanceCriteria", "AI-expanded marker removed")
			last = nil
			continue
		} else if last != nil && !isListLine(raw) && (strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t")) {
			last.Text += " " + cl
			last.Raw += " " + cl
		}
	}
	if d.has(secNFR) {
		for _, raw := range d.sections[secNFR] {
			if m := nfrLine.FindStringSubmatch(stripListMarker(raw)); m != nil {
				t.NFRs = append(t.NFRs, common.NFR{ID: strings.ToUpper(m[1]), Text: strings.TrimSpace(m[2])})
			}
		}
	}
	t.NFRs = dedupeNFRs(t.NFRs)
}

func dedupeNFRs(in []common.NFR) []common.NFR {
	seen := map[string]bool{}
	var out []common.NFR
	for _, n := range in {
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		out = append(out, n)
	}
	return out
}

func (p *parser) outOfScope(d *document) []string {
	if !d.has(secOut) {
		return nil
	}
	body, _ := stripMarkers(d.body(secOut))
	if notApplicable(body) {
		return nil
	}
	var out []string
	for _, l := range strings.Split(body, "\n") {
		if s := stripListMarker(l); s != "" && !isPlaceholder(s) {
			out = append(out, s)
		}
	}
	return out
}

// section returns the lines of k with markers handled, or nil when the section
// is absent or marked not applicable.
func (p *parser) section(d *document, k sectionKey) []string {
	if !d.has(k) {
		return nil
	}
	body, n := stripMarkers(d.body(k))
	if n > 0 {
		p.warn("ai_expanded", string(k), "AI-expanded marker removed")
	}
	if body == "" || notApplicable(body) {
		return nil
	}
	return strings.Split(body, "\n")
}

var techLabels = labelSet{
	"services / modules": "services", "services": "services", "modules": "services", "lock folders": "services",
	"api contract": "api", "api": "api",
	"data / schema / migration": "data", "data migration": "data", "data": "data", "migration": "data",
	"idempotency / retries / timeouts / concurrency": "idem", "idempotency": "idem",
	"config keys / secrets (names only)": "config", "config keys": "config", "config": "config",
	"vendors / integrations": "vendors", "vendors": "vendors",
	"specific instructions for implementers or qa": "notes", "implementer notes": "notes",
	"implementation notes": "notes", "specific instructions": "notes", "notes": "notes",
}

func (p *parser) technical(d *document) *common.TechnicalDetails {
	lines := p.section(d, secTech)
	if lines == nil {
		return nil
	}
	entries, rest := scanLabeled(lines, techLabels)
	td := &common.TechnicalDetails{
		Services:         splitListAll(entries, "services"),
		APIContract:      firstValue(entries, "api"),
		DataMigration:    firstValue(entries, "data"),
		Idempotency:      firstValue(entries, "idem"),
		ConfigKeys:       splitListAll(entries, "config"),
		Vendors:          splitListAll(entries, "vendors"),
		ImplementerNotes: strings.Join(append(allValues(entries, "notes"), rest...), "\n"),
	}
	if reflectZeroTech(td) {
		return nil
	}
	return td
}

func reflectZeroTech(td *common.TechnicalDetails) bool {
	return len(td.Services) == 0 && td.APIContract == "" && td.DataMigration == "" && td.Idempotency == "" &&
		len(td.ConfigKeys) == 0 && len(td.Vendors) == 0 && td.ImplementerNotes == ""
}

func splitListAll(entries []entry, key string) []string {
	var out []string
	for _, v := range allValues(entries, key) {
		out = append(out, splitList(v)...)
	}
	return out
}

var flagLabels = labelSet{
	"flag name": "name", "flag": "name", "owner": "owner",
	"default per environment": "defaults", "defaults": "defaults",
	"local-compose": "local", "preview": "preview", "staging": "staging", "prod": "prod",
	"rollout plan": "rollout", "kill switch": "kill",
	"behavior when off": "off", "behaviour when off": "off",
	"cleanup ticket": "cleanup", "specific instructions": "ignore",
}

func (p *parser) featureFlag(d *document) *common.FeatureFlag {
	lines := p.section(d, secFlag)
	if lines == nil {
		return nil
	}
	entries, _ := scanLabeled(lines, flagLabels)
	// "Default per environment: local-compose=on · ..." matches the label
	// "default per environment" first; re-read its value as the first default.
	var fixed []entry
	for _, e := range entries {
		if e.key == "defaults" && e.value != "" {
			if k, v, ok := flagLabels.match(e.value); ok {
				fixed = append(fixed, entry{key: k, value: v})
			}
			continue
		}
		fixed = append(fixed, e)
	}
	entries = fixed
	ff := &common.FeatureFlag{
		Name:            firstValue(entries, "name"),
		Owner:           firstValue(entries, "owner"),
		RolloutPlan:     firstValue(entries, "rollout"),
		KillSwitch:      firstValue(entries, "kill"),
		BehaviorWhenOff: firstValue(entries, "off"),
	}
	def := common.FeatureFlagDefaults{
		LocalCompose: firstValue(entries, "local"), Preview: firstValue(entries, "preview"),
		Staging: firstValue(entries, "staging"), Prod: firstValue(entries, "prod"),
	}
	if def != (common.FeatureFlagDefaults{}) {
		ff.Defaults = &def
	}
	if c := firstValue(entries, "cleanup"); c != "" && !strings.EqualFold(c, "none") && !strings.HasPrefix(strings.ToLower(c), "proposed") {
		ff.CleanupTicketTempID = &c
	}
	if ff.Name == "" && ff.Owner == "" && ff.Defaults == nil && ff.RolloutPlan == "" && ff.KillSwitch == "" &&
		ff.BehaviorWhenOff == "" && ff.CleanupTicketTempID == nil {
		return nil
	}
	return ff
}

var impactLabel = regexp.MustCompile(`(?i)^impact\s*\d*$`)

var releaseLabels = labelSet{
	"title": "title", "description": "description",
	"impact 1": "impact", "impact 2": "impact", "impact 3": "impact", "impact 4": "impact", "impact 5": "impact",
	"impact": "impact", "impacts": "impact",
	"audience": "audience", "visibility": "visibility",
}

func (p *parser) releaseNotes(d *document) *common.ReleaseNotes {
	lines := p.section(d, secRelease)
	if lines == nil {
		return nil
	}
	entries, _ := scanLabeled(lines, releaseLabels)
	rn := &common.ReleaseNotes{Title: firstValue(entries, "title"), Description: firstValue(entries, "description")}
	for _, v := range allValues(entries, "impact") {
		rn.Impacts = append(rn.Impacts, v)
	}
	if v := firstValue(entries, "audience"); v != "" && !strings.Contains(v, "|") {
		if a, ok := matchEnum(v, common.ReleaseAudience("").Values()); ok {
			rn.Audience = a
		} else {
			p.warn("unknown_audience", "release", "audience "+strconv.Quote(v)+" is not customer, internal or both")
		}
	}
	if v := firstValue(entries, "visibility"); v != "" && !strings.Contains(v, "|") {
		if a, ok := matchEnum(v, common.ReleaseVisibility("").Values()); ok {
			rn.Visibility = a
		} else {
			p.warn("unknown_visibility", "release", "visibility "+strconv.Quote(v)+" is not announce or silent")
		}
	}
	if len([]rune(rn.Description)) > p.tpl.ReleaseDescriptionMax {
		p.warn("release_description_too_long", "release", "description is longer than "+strconv.Itoa(p.tpl.ReleaseDescriptionMax)+" characters")
	}
	if len(rn.Impacts) > p.tpl.ReleaseImpactsMax {
		p.warn("release_impacts_over_limit", "release", "more than "+strconv.Itoa(p.tpl.ReleaseImpactsMax)+" impacts")
	}
	if rn.Title == "" && rn.Description == "" && len(rn.Impacts) == 0 && rn.Audience == "" && rn.Visibility == "" {
		return nil
	}
	return rn
}

var uiLabels = labelSet{
	"screens / routes": "screensroutes", "screens": "screens", "routes": "routes",
	"design link": "design", "design": "design",
	"states to cover": "states", "states": "states",
	"accessibility": "a11y", "browsers / devices": "browsers", "browsers": "browsers",
	"visual baseline": "baseline", "ui telemetry events": "ignore",
}

func (p *parser) userInterface(d *document) *common.UserInterface {
	lines := p.section(d, secUI)
	if lines == nil {
		return nil
	}
	entries, _ := scanLabeled(lines, uiLabels)
	ui := &common.UserInterface{
		Screens: splitListAll(entries, "screens"), Routes: splitListAll(entries, "routes"),
		States: splitListAll(entries, "states"), Accessibility: firstValue(entries, "a11y"),
		Browsers: splitListAll(entries, "browsers"), VisualBaseline: firstValue(entries, "baseline"),
	}
	for _, v := range splitListAll(entries, "screensroutes") {
		if strings.HasPrefix(v, "/") {
			ui.Routes = append(ui.Routes, v)
		} else {
			ui.Screens = append(ui.Screens, v)
		}
	}
	if v := firstValue(entries, "design"); v != "" {
		ui.DesignLink = &v
	}
	if len(ui.Screens) == 0 && len(ui.Routes) == 0 && ui.DesignLink == nil && len(ui.States) == 0 &&
		ui.Accessibility == "" && len(ui.Browsers) == 0 && ui.VisualBaseline == "" {
		return nil
	}
	return ui
}

var loggingLabels = labelSet{
	"events": "event", "event": "event",
	"required fields on every line": "required", "required fields": "required",
	"never log": "never", "retention / destination": "retention", "retention": "retention",
}

func (p *parser) logging(d *document) *common.LoggingSpec {
	lines := p.section(d, secLogging)
	if lines == nil {
		return nil
	}
	entries, _ := scanLabeled(lines, loggingLabels)
	ls := &common.LoggingSpec{
		RequiredFieldsEveryLine: splitListAll(entries, "required"),
		NeverLog:                splitListAll(entries, "never"),
		Retention:               firstValue(entries, "retention"),
	}
	for _, v := range allValues(entries, "event") {
		parts := strings.Split(v, dotSep)
		ev := common.LogEvent{Name: strings.TrimSpace(parts[0])}
		if len(parts) > 1 {
			ev.Level = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 {
			ev.When = strings.TrimSpace(parts[2])
		}
		if len(parts) > 3 {
			ev.Fields = splitList(strings.Join(parts[3:], dotSep))
		}
		if ev.Name != "" {
			ls.Events = append(ls.Events, ev)
		}
	}
	if len(ls.Events) == 0 && len(ls.RequiredFieldsEveryLine) == 0 && len(ls.NeverLog) == 0 && ls.Retention == "" {
		return nil
	}
	return ls
}

var metricsLabels = labelSet{
	"metrics": "metric", "metric": "metric", "dashboard / panel": "dashboard", "dashboard": "dashboard",
	"alerts (name → condition → severity)": "alert", "alerts": "alert", "alert": "alert",
	"slo / sla touched": "slo", "slo": "slo",
}

func (p *parser) metrics(d *document) *common.MetricsSpec {
	lines := p.section(d, secMetrics)
	if lines == nil {
		return nil
	}
	entries, _ := scanLabeled(lines, metricsLabels)
	ms := &common.MetricsSpec{
		Dashboard: firstValue(entries, "dashboard"), Alerts: allValues(entries, "alert"), SLOTouched: firstValue(entries, "slo"),
	}
	for _, v := range allValues(entries, "metric") {
		parts := strings.Split(v, dotSep)
		m := common.MetricSpec{Name: strings.TrimSpace(parts[0])}
		if len(parts) > 1 {
			m.Type = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 {
			m.Labels = splitList(strings.Join(parts[2:], dotSep))
		}
		if m.Name != "" {
			ms.Metrics = append(ms.Metrics, m)
		}
	}
	if len(ms.Metrics) == 0 && ms.Dashboard == "" && len(ms.Alerts) == 0 && ms.SLOTouched == "" {
		return nil
	}
	return ms
}

func (p *parser) analytics(d *document) []common.AnalyticsEvent {
	lines := p.section(d, secAnalytics)
	if lines == nil {
		return nil
	}
	var out []common.AnalyticsEvent
	for _, raw := range lines {
		line, bare := cleanLine(stripListMarker(raw))
		if bare || line == "" {
			continue
		}
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "event:") || strings.HasPrefix(low, "events:") {
			line = strings.TrimSpace(line[strings.Index(line, ":")+1:])
		}
		if line == "" || strings.HasSuffix(line, ":") || isPlaceholder(line) {
			continue
		}
		parts := strings.Split(line, dotSep)
		ev := common.AnalyticsEvent{Name: strings.TrimSpace(parts[0])}
		if len(parts) > 1 {
			ev.When = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 {
			ev.Attributes = splitList(parts[2])
		}
		if len(parts) > 3 {
			ev.Consumer = strings.TrimSpace(strings.Join(parts[3:], dotSep))
		}
		out = append(out, ev)
	}
	return out
}

var envLabels = labelSet{"environment": "env", "test data": "data"}

func (p *parser) environment(d *document) *common.TicketEnvironment {
	var env common.TicketEnvironment
	if lines := p.section(d, secEnvTest); lines != nil {
		entries, rest := scanLabeled(lines, envLabels)
		env.Name = firstValue(entries, "env")
		env.TestData = strings.Join(append([]string{firstValue(entries, "data")}, rest...), "\n")
		env.TestData = strings.TrimSpace(env.TestData)
	}
	if lines := p.section(d, secEnv); lines != nil {
		entries, rest := scanLabeled(lines, envLabels)
		name := firstValue(entries, "env")
		if name == "" && len(rest) > 0 {
			name = rest[0]
			rest = rest[1:]
		}
		if name != "" {
			env.Name = name
		}
		if data := firstValue(entries, "data"); data != "" {
			env.TestData = data
		} else if len(rest) > 0 && env.TestData == "" {
			env.TestData = strings.Join(rest, "\n")
		}
	}
	if lines := p.section(d, secTestData); lines != nil {
		var out []string
		for _, l := range lines {
			if s := stripListMarker(l); s != "" {
				out = append(out, s)
			}
		}
		env.TestData = strings.Join(out, "\n")
	}
	if env == (common.TicketEnvironment{}) {
		return nil
	}
	return &env
}

var depsLabels = labelSet{
	"depends on": "depends", "vendors / routes / secrets in test": "vendors", "vendors in test": "vendors",
	"risks / rollback": "risks", "risks": "risks", "rollback": "rollback",
	"links": "link", "link": "link",
}

func (p *parser) dependencies(d *document) (*common.DependenciesRisks, []common.Link) {
	lines := p.section(d, secDeps)
	if lines == nil {
		return nil, nil
	}
	entries, _ := scanLabeled(lines, depsLabels)
	dr := &common.DependenciesRisks{
		DependsOn: splitListAll(entries, "depends"), VendorsInTest: splitListAll(entries, "vendors"),
		Risks: firstValue(entries, "risks"), Rollback: firstValue(entries, "rollback"),
	}
	var links []common.Link
	seen := map[string]bool{}
	for _, v := range allValues(entries, "link") {
		rest := v
		for _, m := range mdLink.FindAllStringSubmatch(v, -1) {
			if !seen[m[2]] {
				seen[m[2]] = true
				links = append(links, common.Link{Title: m[1], URL: m[2]})
			}
			rest = strings.Replace(rest, m[0], "", 1)
		}
		for _, u := range bareURL.FindAllString(rest, -1) {
			if !seen[u] {
				seen[u] = true
				links = append(links, common.Link{Title: u, URL: u})
			}
		}
	}
	if len(dr.DependsOn) == 0 && len(dr.VendorsInTest) == 0 && dr.Risks == "" && dr.Rollback == "" {
		dr = nil
	}
	return dr, links
}
