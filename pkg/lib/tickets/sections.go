package tickets

import (
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

var (
	metaLineRe  = regexp.MustCompile(`^\s*(?:[-*]\s+)?\*{0,2}([A-Za-z][A-Za-z ./_-]{1,32}?)\*{0,2}\s*:\s*\*{0,2}\s*(.*?)\s*$`)
	nfrLineRe   = regexp.MustCompile(`(?i)^NFR-(\d+)\s*(?:\([^)]*\))?\s*[:.]?\s*(.+)$`)
	linkMDRe    = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]*)\)`)
	urlTokenRe  = regexp.MustCompile(`(?i)(https?://\S+|[\w./-]+\.(?:md|json|ya?ml|html|pdf)\b)`)
	nonePhrase  = map[string]bool{"none": true, "n/a": true, "na": true, "-": true, "—": true}
	kindAliases = map[string]common.AcKind{
		"happy": common.AcKindHappy, "negative": common.AcKindNegative, "edge": common.AcKindEdge,
		"nfr": common.AcKindNfr, "flag off": common.AcKindFlagOff, "flag_off": common.AcKindFlagOff,
		"flag-off": common.AcKindFlagOff, "flag on": common.AcKindFlagOn, "flag_on": common.AcKindFlagOn,
		"flag-on": common.AcKindFlagOn,
	}
)

// metaKeys maps a normalized header label to its canonical key.
var metaKeys = map[string]string{
	"summary": "summary", "title": "summary",
	"issue type": "issuetype", "issuetype": "issuetype", "type": "issuetype",
	"priority": "priority", "labels": "labels", "layer": "layer",
	"systems": "systems", "system": "systems",
	"components": "components", "component": "components", "areas": "components",
	"forge mode": "forgemode", "forgemode": "forgemode",
	"forge repo": "forgerepo", "forgerepo": "forgerepo", "repo": "forgerepo",
	"key": "key", "jira key": "key", "issue key": "key",
	"temp id": "tempid", "tempid": "tempid", "temp": "tempid",
	"parent": "parent", "parent temp id": "parent",
	"blocked by": "blockedby", "blockedby": "blockedby",
	"environment": "environment",
}

// parseMeta reads "Key: value" header lines and "| Field | Value |" table rows.
func parseMeta(lines []string) map[string]string {
	out := map[string]string{}
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "|") {
			cells := strings.Split(strings.Trim(t, "|"), "|")
			if len(cells) >= 2 {
				if k, ok := metaKeys[normLabel(cells[0])]; ok {
					out[k] = cleanValue(strings.Trim(strings.TrimSpace(cells[1]), "*"))
				}
			}
			continue
		}
		m := metaLineRe.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		if k, ok := metaKeys[normLabel(m[1])]; ok {
			out[k] = cleanValue(m[2])
		}
	}
	return out
}

func (p *parser) applyMeta(t *common.Ticket, meta map[string]string) {
	if v := meta["summary"]; v != "" {
		t.Summary = v
	}
	if v := meta["key"]; v != "" {
		t.Key = v
	}
	if v := meta["tempid"]; v != "" {
		t.TempID = v
	}
	if v := meta["issuetype"]; v != "" {
		if it, err := common.ParseIssueType(titleCase(v)); err == nil {
			t.IssueType = it
		} else {
			p.warn("issue_type_unknown", "issueType", "unknown issue type "+strconv.Quote(v))
		}
	}
	if v := meta["priority"]; v != "" {
		if pr, err := common.ParsePriority(titleCase(v)); err == nil {
			t.Priority = pr
		} else {
			p.warn("priority_unknown", "priority", "unknown priority "+strconv.Quote(v))
		}
	}
	if v := meta["labels"]; v != "" {
		t.Labels = splitList(v)
	}
	if v := meta["layer"]; v != "" {
		l := strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(v), " ", "_"), "-", "_")
		if layer, err := common.ParseLayer(l); err == nil {
			t.Layer = layer
		} else {
			p.warn("layer_unknown", "layer", "unknown layer "+strconv.Quote(v))
		}
	}
	if v := meta["systems"]; v != "" {
		for _, s := range splitList(v) {
			sys, comp := s, ""
			if i := strings.LastIndex(s, "/"); i > 0 {
				sys, comp = s[:i], s[i+1:]
			}
			t.Systems = append(t.Systems, common.TicketSystem{System: strings.TrimSpace(sys), Component: strings.TrimSpace(comp)})
		}
	}
	if v := meta["components"]; v != "" {
		t.AreasProposed = splitList(v)
	}
	if v := meta["forgemode"]; v != "" {
		t.ForgeMode = ptr(strings.ToLower(v))
	}
	if v := meta["forgerepo"]; v != "" {
		t.ForgeRepo = ptr(v)
	}
	if v := meta["parent"]; v != "" && !nonePhrase[strings.ToLower(v)] {
		t.ParentTempID = ptr(v)
	}
	if v := meta["blockedby"]; v != "" {
		t.BlockedByTempIDs = splitList(v)
	}
}

func titleCase(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func ptr[T any](v T) *T { return &v }

// applyAcceptance reads the Acceptance Criteria section: AC lines (with an
// optional list marker and checkbox) and NFR lines. A line that is neither
// continues the previous criterion.
func (p *parser) applyAcceptance(t *common.Ticket, body []string) {
	var cur *common.AcceptanceCriterion
	flush := func() {
		if cur != nil {
			t.AcceptanceCriteria = append(t.AcceptanceCriteria, *cur)
			cur = nil
		}
	}
	for _, raw := range body {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if _, text, ok := stripBullet(line); ok {
			line = text
		}
		line = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(line, "**", ""), "__", ""))
		if ac, err := common.ParseAcceptanceCriterion(line); err == nil {
			flush()
			ac.Raw = ""
			cur = &ac
			continue
		}
		if m := nfrLineRe.FindStringSubmatch(line); m != nil {
			flush()
			t.NFRs = append(t.NFRs, common.NFR{ID: "NFR-" + m[1], Text: strings.TrimSpace(m[2])})
			continue
		}
		if cur != nil {
			cur.Text += " " + line
		}
	}
	flush()
	for i := range t.AcceptanceCriteria {
		p.settleKind(&t.AcceptanceCriteria[i])
	}
	seen := map[int]bool{}
	for _, ac := range t.AcceptanceCriteria {
		if seen[ac.Number] {
			p.warn("duplicate_ac", ac.ID, "acceptance criterion "+ac.ID+" appears more than once")
		}
		seen[ac.Number] = true
	}
}

// settleKind turns a kind word in parentheses, "(negative)" or "(flag off)",
// into Kind and keeps the remaining tags, such as proposed and declined.
func (p *parser) settleKind(ac *common.AcceptanceCriterion) {
	var keep []string
	for _, tag := range ac.Tags {
		if k, ok := kindAliases[tag]; ok {
			if ac.Kind == common.AcKindHappy {
				ac.Kind = k
			}
			continue
		}
		keep = append(keep, tag)
	}
	ac.Tags = keep
}

func (p *parser) applyNFR(t *common.Ticket, body string) {
	for _, it := range listItems(body) {
		if m := nfrLineRe.FindStringSubmatch(it); m != nil {
			t.NFRs = append(t.NFRs, common.NFR{ID: "NFR-" + m[1], Text: strings.TrimSpace(m[2])})
		}
	}
}

var technicalFields = []field{
	{key: "services", names: []string{"services / modules", "services", "modules", "lock units"}},
	{key: "api", names: []string{"api contract"}},
	{key: "data", names: []string{"data / schema / migration", "data", "migration", "data migration"}},
	{key: "idem", names: []string{"idempotency / retries / timeouts / concurrency", "idempotency"}},
	{key: "config", names: []string{"config keys / secrets", "config keys", "config"}},
	{key: "vendors", names: []string{"vendors / integrations", "vendors", "integrations"}},
	{key: "notes", names: []string{"specific instructions for implementers or qa", "specific instructions", "implementer notes", "implementernotes"}},
}

func (p *parser) applyTechnical(t *common.Ticket, body string) {
	f, _ := parseLabelled(body, technicalFields)
	t.TechnicalDetails = &common.TechnicalDetails{
		Services:         f["services"].values(false),
		APIContract:      f["api"].scalar(),
		DataMigration:    f["data"].scalar(),
		Idempotency:      f["idem"].scalar(),
		ConfigKeys:       f["config"].values(false),
		Vendors:          f["vendors"].values(false),
		ImplementerNotes: f["notes"].scalar(),
	}
}

var flagFields = []field{
	{key: "name", names: []string{"flag name", "name", "flag"}},
	{key: "owner", names: []string{"owner"}},
	{key: "defaults", names: []string{"default per environment", "defaults", "default"}},
	{key: "rollout", names: []string{"rollout plan", "rollout"}},
	{key: "kill", names: []string{"kill switch"}},
	{key: "off", names: []string{"behavior when off", "behaviour when off"}},
	{key: "cleanup", names: []string{"cleanup ticket", "cleanup"}},
	{key: "instructions", names: []string{"specific instructions"}},
}

func (p *parser) applyFlag(t *common.Ticket, body string) {
	f, _ := parseLabelled(body, flagFields)
	ff := &common.FeatureFlag{
		Name:            f["name"].scalar(),
		Owner:           f["owner"].scalar(),
		RolloutPlan:     f["rollout"].scalar(),
		KillSwitch:      f["kill"].scalar(),
		BehaviorWhenOff: f["off"].scalar(),
	}
	if v := f["cleanup"].scalar(); v != "" && !nonePhrase[strings.ToLower(v)] {
		ff.CleanupTicketTempID = ptr(v)
	}
	if d := f["defaults"].scalar(); d != "" {
		def := &common.FeatureFlagDefaults{}
		for _, pair := range strings.FieldsFunc(d, func(r rune) bool { return r == '·' || r == ',' || r == ';' }) {
			k, v, ok := strings.Cut(pair, "=")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(k), "_", "-")) {
			case "local-compose", "localcompose", "local":
				def.LocalCompose = v
			case "preview":
				def.Preview = v
			case "staging":
				def.Staging = v
			case "prod", "production":
				def.Prod = v
			}
		}
		ff.Defaults = def
	}
	t.FeatureFlag = ff
}

var releaseFields = []field{
	{key: "title", names: []string{"title"}},
	{key: "description", names: []string{"description"}},
	{key: "impact", names: []string{"impact", "impacts"}, lines: true},
	{key: "audience", names: []string{"audience"}},
	{key: "visibility", names: []string{"visibility"}},
}

func (p *parser) applyRelease(t *common.Ticket, body string) {
	f, _ := parseLabelled(body, releaseFields)
	rn := &common.ReleaseNotes{Title: f["title"].scalar(), Description: f["description"].scalar()}
	rn.Impacts = f["impact"].values(true)
	if v := strings.ToLower(f["audience"].scalar()); v != "" {
		if a, err := common.ParseReleaseAudience(v); err == nil {
			rn.Audience = a
		} else {
			p.warn("audience_unknown", "releaseNotes.audience", "unknown audience "+strconv.Quote(v))
		}
	}
	if v := strings.ToLower(f["visibility"].scalar()); v != "" {
		if a, err := common.ParseReleaseVisibility(v); err == nil {
			rn.Visibility = a
		} else {
			p.warn("visibility_unknown", "releaseNotes.visibility", "unknown visibility "+strconv.Quote(v))
		}
	}
	t.ReleaseNotes = rn
}

var uiFields = []field{
	{key: "screens", names: []string{"screens / routes", "screens", "screen"}},
	{key: "routes", names: []string{"routes", "route"}},
	{key: "design", names: []string{"design link", "design"}},
	{key: "states", names: []string{"states to cover", "states"}},
	{key: "a11y", names: []string{"accessibility"}},
	{key: "browsers", names: []string{"browsers / devices", "browsers", "devices"}},
	{key: "visual", names: []string{"visual baseline"}},
	{key: "telemetry", names: []string{"ui telemetry events"}},
}

func (p *parser) applyUI(t *common.Ticket, body string) {
	f, _ := parseLabelled(body, uiFields)
	ui := &common.UserInterface{
		States:         f["states"].values(false),
		Accessibility:  f["a11y"].scalar(),
		Browsers:       f["browsers"].values(false),
		VisualBaseline: f["visual"].scalar(),
		Routes:         f["routes"].values(false),
	}
	for _, s := range f["screens"].values(false) {
		if strings.HasPrefix(s, "/") {
			ui.Routes = append(ui.Routes, s)
		} else {
			ui.Screens = append(ui.Screens, s)
		}
	}
	if v := f["design"].scalar(); v != "" && !nonePhrase[strings.ToLower(v)] {
		ui.DesignLink = ptr(v)
	}
	t.UserInterface = ui
}

var loggingFields = []field{
	{key: "events", names: []string{"events", "log events"}, lines: true},
	{key: "required", names: []string{"required fields on every line", "required fields"}},
	{key: "never", names: []string{"never log"}},
	{key: "retention", names: []string{"retention / destination", "retention"}},
}

func (p *parser) applyLogging(t *common.Ticket, body string) {
	f, _ := parseLabelled(body, loggingFields)
	l := &common.LoggingSpec{
		RequiredFieldsEveryLine: f["required"].values(false),
		NeverLog:                f["never"].values(false),
		Retention:               f["retention"].scalar(),
	}
	for _, it := range f["events"].values(true) {
		parts := splitDot(it, 4)
		ev := common.LogEvent{Name: parts[0]}
		ev.Level, ev.When = parts[1], parts[2]
		ev.Fields = splitList(parts[3])
		if ev.Name != "" {
			l.Events = append(l.Events, ev)
		}
	}
	t.Logging = l
}

// splitDot splits "a · b · c" into exactly n parts; missing parts are empty.
func splitDot(s string, n int) []string {
	parts := strings.SplitN(s, " · ", n)
	out := make([]string, n)
	for i := range parts {
		out[i] = strings.TrimSpace(parts[i])
	}
	return out
}

var metricsFields = []field{
	{key: "metrics", names: []string{"metrics"}, lines: true},
	{key: "dashboard", names: []string{"dashboard / panel", "dashboard", "panel"}},
	{key: "alerts", names: []string{"alerts"}, lines: true},
	{key: "slo", names: []string{"slo / sla touched", "slo", "sla"}},
}

func (p *parser) applyMetrics(t *common.Ticket, body string) {
	f, _ := parseLabelled(body, metricsFields)
	m := &common.MetricsSpec{
		Dashboard:  f["dashboard"].scalar(),
		Alerts:     f["alerts"].values(true),
		SLOTouched: f["slo"].scalar(),
	}
	for _, it := range f["metrics"].values(true) {
		parts := splitDot(it, 3)
		if parts[0] != "" {
			m.Metrics = append(m.Metrics, common.MetricSpec{Name: parts[0], Type: parts[1], Labels: splitList(parts[2])})
		}
	}
	t.Metrics = m
}

func (p *parser) applyAnalytics(t *common.Ticket, body string) {
	for _, it := range listItems(body) {
		it = strings.TrimSpace(strings.TrimPrefix(it, "Event:"))
		parts := splitDot(it, 4)
		if parts[0] != "" {
			t.AnalyticsEvents = append(t.AnalyticsEvents, common.AnalyticsEvent{Name: parts[0], When: parts[1], Attributes: splitList(parts[2]), Consumer: parts[3]})
		}
	}
}

var envFields = []field{
	{key: "env", names: []string{"environment", "name"}},
	{key: "data", names: []string{"test data", "testdata"}},
}

func (p *parser) applyEnvironment(t *common.Ticket, body string) {
	f, loose := parseLabelled(body, envFields)
	env := &common.TicketEnvironment{Name: f["env"].scalar(), TestData: f["data"].scalar()}
	if env.Name == "" && len(loose) > 0 {
		env.Name = loose[0]
		loose = loose[1:]
	}
	if env.TestData == "" && len(loose) > 0 {
		env.TestData = strings.Join(loose, " ")
	}
	if t.Environment != nil {
		if env.Name == "" {
			env.Name = t.Environment.Name
		}
		if env.TestData == "" {
			env.TestData = t.Environment.TestData
		}
	}
	t.Environment = env
}

func (p *parser) applyTestData(t *common.Ticket, body string) {
	v := strings.Join(listItems(body), " ")
	if v == "" {
		return
	}
	if t.Environment == nil {
		t.Environment = &common.TicketEnvironment{}
	}
	if t.Environment.TestData == "" {
		t.Environment.TestData = v
	}
}

var depsFields = []field{
	{key: "depends", names: []string{"depends on", "dependencies"}},
	{key: "vendors", names: []string{"vendors / routes / secrets in test", "vendors in test"}},
	{key: "risks", names: []string{"risks / rollback", "risks", "risk"}},
	{key: "rollback", names: []string{"rollback"}},
	{key: "links", names: []string{"links", "link"}, lines: true},
}

func (p *parser) applyDeps(t *common.Ticket, body string) {
	f, _ := parseLabelled(body, depsFields)
	d := &common.DependenciesRisks{
		DependsOn:     f["depends"].values(false),
		VendorsInTest: f["vendors"].values(false),
		Risks:         f["risks"].scalar(),
		Rollback:      f["rollback"].scalar(),
	}
	t.DependenciesRisks = d
	for _, it := range f["links"].values(true) {
		t.Links = append(t.Links, parseLinks(it)...)
	}
}

func (p *parser) applyLinks(t *common.Ticket, body string) {
	for _, it := range listItems(body) {
		t.Links = append(t.Links, parseLinks(it)...)
	}
}

// parseLinks reads one list item that holds one link or several separated by
// commas.
func parseLinks(item string) []common.Link {
	if all := linkMDRe.FindAllStringSubmatch(item, -1); len(all) > 1 {
		out := make([]common.Link, 0, len(all))
		for _, m := range all {
			out = append(out, common.Link{Title: strings.TrimSpace(m[1]), URL: m[2]})
		}
		return out
	}
	parts := strings.Split(item, ", ")
	if len(parts) > 1 {
		all := true
		for _, p := range parts {
			all = all && urlTokenRe.MatchString(p)
		}
		if all {
			out := make([]common.Link, 0, len(parts))
			for _, p := range parts {
				out = append(out, parseLink(p))
			}
			return out
		}
	}
	return []common.Link{parseLink(item)}
}

// parseLink reads "[title](url)", "title: url" or a bare url.
func parseLink(s string) common.Link {
	s = strings.TrimSpace(s)
	if m := linkMDRe.FindStringSubmatch(s); m != nil && m[0] == s {
		return common.Link{Title: strings.TrimSpace(m[1]), URL: m[2]}
	}
	if loc := urlTokenRe.FindStringIndex(s); loc != nil {
		url := strings.TrimRight(s[loc[0]:loc[1]], ".,;)")
		title := strings.TrimSpace(strings.Trim(strings.TrimSpace(s[:loc[0]]+" "+s[loc[1]:]), ":—–-() "))
		if title == "" {
			title = url
		}
		return common.Link{Title: title, URL: url}
	}
	return common.Link{Title: s, URL: s}
}
