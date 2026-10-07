package tickets

import (
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Render writes t as canonical template v3 markdown: a title line, header
// lines, then one section per part of the ticket that has content. Parse reads
// the result back to an equal ticket, so Render is what write-back sends to the
// tracker. Acceptance criteria keep their numbers, tags and kinds.
func Render(t common.Ticket) string {
	t = Normalize(t)
	var b strings.Builder
	id := t.Key
	if id == "" {
		id = t.TempID
	}
	if id != "" {
		fmt.Fprintf(&b, "# %s — %s\n", id, oneLine(t.Summary))
	} else {
		fmt.Fprintf(&b, "# %s\n", oneLine(t.Summary))
	}
	meta := func(label, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%s: %s\n", label, oneLine(v))
		}
	}
	meta("Key", t.Key)
	meta("Temp ID", t.TempID)
	meta("Issue Type", string(t.IssueType))
	meta("Priority", string(t.Priority))
	meta("Labels", strings.Join(t.Labels, ", "))
	meta("Layer", string(t.Layer))
	var systems []string
	for _, s := range t.Systems {
		if s.Component != "" {
			systems = append(systems, s.System+"/"+s.Component)
		} else {
			systems = append(systems, s.System)
		}
	}
	meta("Systems", strings.Join(systems, ", "))
	meta("Components", strings.Join(t.AreasProposed, ", "))
	meta("Forge Repo", deref(t.ForgeRepo))
	meta("Forge Mode", deref(t.ForgeMode))
	meta("Parent", deref(t.ParentTempID))
	meta("Blocked By", strings.Join(t.BlockedByTempIDs, ", "))

	writeSection(&b, "Why", t.Why)
	writeSection(&b, "What", t.What)
	if len(t.OutOfScope) > 0 {
		writeSection(&b, "Out of Scope", bullets(t.OutOfScope))
	}

	var ac []string
	for _, a := range t.AcceptanceCriteria {
		ac = append(ac, "- [ ] "+renderAC(a))
	}
	writeSection(&b, "Acceptance Criteria", strings.Join(ac, "\n"))
	var nfr []string
	for _, n := range t.NFRs {
		nfr = append(nfr, fmt.Sprintf("- [ ] %s: %s", n.ID, oneLine(n.Text)))
	}
	if len(nfr) > 0 {
		writeSection(&b, "Non-Functional Requirements", strings.Join(nfr, "\n"))
	}

	renderTechnical(&b, t.TechnicalDetails)
	renderFlag(&b, t.FeatureFlag)
	renderRelease(&b, t.ReleaseNotes)
	renderUI(&b, t.UserInterface)
	renderLogging(&b, t.Logging)
	renderMetrics(&b, t.Metrics)
	if len(t.AnalyticsEvents) > 0 {
		var lines []string
		for _, e := range t.AnalyticsEvents {
			lines = append(lines, "- "+joinDot(oneLine(e.Name), oneLine(e.When), strings.Join(e.Attributes, ", "), oneLine(e.Consumer)))
		}
		writeSection(&b, "Analytics / Statistics Events", strings.Join(lines, "\n"))
	}
	renderEnvironment(&b, t.Environment)
	renderDeps(&b, t.DependenciesRisks, t.Links)
	if t.Notes != "" {
		writeSection(&b, "Notes", t.Notes)
	}
	return b.String()
}

// renderAC writes one criterion as "AC-n (tags) [kind]: text".
func renderAC(a common.AcceptanceCriterion) string {
	var b strings.Builder
	b.WriteString(a.ID)
	for _, tag := range a.Tags {
		fmt.Fprintf(&b, " (%s)", tag)
	}
	if a.Kind != "" && a.Kind != common.AcKindHappy {
		fmt.Fprintf(&b, " [%s]", a.Kind)
	}
	b.WriteString(": " + oneLine(a.Text))
	return b.String()
}

func writeSection(b *strings.Builder, name, body string) {
	fmt.Fprintf(b, "\n## %s\n", name)
	if body != "" {
		b.WriteString(body + "\n")
	}
}

func bullets(items []string) string {
	lines := make([]string, len(items))
	for i, it := range items {
		lines[i] = "- " + oneLine(it)
	}
	return strings.Join(lines, "\n")
}

// oneLine collapses line breaks so a value stays on its bullet.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// joinDot joins parts with " · " and drops trailing empty parts.
func joinDot(parts ...string) string {
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, " · ")
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

type lines []string

func (l *lines) add(label, v string) {
	if v != "" {
		*l = append(*l, fmt.Sprintf("- %s: %s", label, oneLine(v)))
	}
}

func (l *lines) addList(label string, items []string) {
	if len(items) > 0 {
		l.add(label, strings.Join(items, ", "))
	}
}

func (l *lines) addNested(label string, items []string) {
	if len(items) == 0 {
		return
	}
	*l = append(*l, fmt.Sprintf("- %s:", label))
	for _, it := range items {
		*l = append(*l, "  - "+oneLine(it))
	}
}

func (l lines) write(b *strings.Builder, name string) {
	if len(l) > 0 {
		writeSection(b, name, strings.Join(l, "\n"))
	}
}

func renderTechnical(b *strings.Builder, td *common.TechnicalDetails) {
	if td == nil {
		return
	}
	var l lines
	l.addList("Services / modules", td.Services)
	l.add("API contract", td.APIContract)
	l.add("Data / schema / migration", td.DataMigration)
	l.add("Idempotency / retries / timeouts / concurrency", td.Idempotency)
	l.addList("Config keys / secrets (names only)", td.ConfigKeys)
	l.addList("Vendors / integrations", td.Vendors)
	l.add("Specific instructions for implementers or QA", td.ImplementerNotes)
	l.write(b, "Technical Details")
}

func renderFlag(b *strings.Builder, ff *common.FeatureFlag) {
	if ff == nil {
		return
	}
	var l lines
	l.add("Flag name", ff.Name)
	l.add("Owner", ff.Owner)
	if d := ff.Defaults; d != nil {
		var parts []string
		for _, kv := range [][2]string{{"local-compose", d.LocalCompose}, {"preview", d.Preview}, {"staging", d.Staging}, {"prod", d.Prod}} {
			if kv[1] != "" {
				parts = append(parts, kv[0]+"="+kv[1])
			}
		}
		l.add("Default per environment", strings.Join(parts, " · "))
	}
	l.add("Rollout plan", ff.RolloutPlan)
	l.add("Kill switch", ff.KillSwitch)
	l.add("Behavior when OFF", ff.BehaviorWhenOff)
	l.add("Cleanup ticket", deref(ff.CleanupTicketTempID))
	l.write(b, "Feature Flag & Rollout")
}

func renderRelease(b *strings.Builder, rn *common.ReleaseNotes) {
	if rn == nil {
		return
	}
	var l lines
	l.add("Title", rn.Title)
	l.add("Description", rn.Description)
	for i, im := range rn.Impacts {
		l.add(fmt.Sprintf("Impact %d", i+1), im)
	}
	l.add("Audience", string(rn.Audience))
	l.add("Visibility", string(rn.Visibility))
	l.write(b, "Release Notes")
}

func renderUI(b *strings.Builder, ui *common.UserInterface) {
	if ui == nil {
		return
	}
	var l lines
	l.addList("Screens", ui.Screens)
	l.addList("Routes", ui.Routes)
	l.add("Design link", deref(ui.DesignLink))
	l.addList("States to cover", ui.States)
	l.add("Accessibility", ui.Accessibility)
	l.addList("Browsers / devices", ui.Browsers)
	l.add("Visual baseline", ui.VisualBaseline)
	l.write(b, "User Interface")
}

func renderLogging(b *strings.Builder, lg *common.LoggingSpec) {
	if lg == nil {
		return
	}
	var l lines
	var events []string
	for _, e := range lg.Events {
		events = append(events, joinDot(oneLine(e.Name), oneLine(e.Level), oneLine(e.When), strings.Join(e.Fields, ", ")))
	}
	l.addNested("Events (name · level · when · fields)", events)
	l.addList("Required fields on every line", lg.RequiredFieldsEveryLine)
	l.addList("Never log", lg.NeverLog)
	l.add("Retention / destination", lg.Retention)
	l.write(b, "Logging")
}

func renderMetrics(b *strings.Builder, m *common.MetricsSpec) {
	if m == nil {
		return
	}
	var l lines
	var metrics []string
	for _, x := range m.Metrics {
		metrics = append(metrics, joinDot(oneLine(x.Name), oneLine(x.Type), strings.Join(x.Labels, ", ")))
	}
	l.addNested("Metrics (name · type · labels)", metrics)
	l.add("Dashboard / panel", m.Dashboard)
	l.addNested("Alerts", m.Alerts)
	l.add("SLO / SLA touched", m.SLOTouched)
	l.write(b, "Metrics, Monitoring & SLO")
}

func renderEnvironment(b *strings.Builder, e *common.TicketEnvironment) {
	if e == nil {
		return
	}
	var l lines
	l.add("Environment", e.Name)
	l.add("Test data", e.TestData)
	l.write(b, "Environment & Test Data")
}

func renderDeps(b *strings.Builder, d *common.DependenciesRisks, links []common.Link) {
	var l lines
	if d != nil {
		l.addList("Depends on", d.DependsOn)
		l.addList("Vendors / routes / secrets in test", d.VendorsInTest)
		l.add("Risks", d.Risks)
		l.add("Rollback", d.Rollback)
	}
	var items []string
	for _, k := range links {
		items = append(items, fmt.Sprintf("[%s](%s)", oneLine(k.Title), strings.TrimSpace(k.URL)))
	}
	l.addNested("Links", items)
	l.write(b, "Dependencies, Risks & Links")
}
