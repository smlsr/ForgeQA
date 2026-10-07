package tickets

import (
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Render writes the ticket as canonical template v3 markdown. Parse reads the
// result back to an equal ticket (apart from Source and the Raw line of each
// AC), so the text is safe to write to a tracker and to re-read later.
func Render(t common.Ticket) string {
	var b strings.Builder
	title := t.Summary
	if t.TempID != "" {
		title = t.TempID + " — " + t.Summary
	}
	fmt.Fprintf(&b, "# %s\n", title)
	meta := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			fmt.Fprintf(&b, "%s: %s\n", label, value)
		}
	}
	meta("Key", t.Key)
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
	meta("Areas", strings.Join(t.AreasProposed, ", "))
	meta("Forge Repo", deref(t.ForgeRepo))
	meta("Forge Mode", deref(t.ForgeMode))
	meta("Parent", deref(t.ParentTempID))
	meta("Blocked By", strings.Join(t.BlockedByTempIDs, ", "))

	section(&b, "Why", t.Why)
	section(&b, "What", t.What)
	if len(t.OutOfScope) > 0 {
		var lines []string
		for _, o := range t.OutOfScope {
			lines = append(lines, "- "+o)
		}
		section(&b, "Out of Scope", strings.Join(lines, "\n"))
	}
	var acs []string
	for _, ac := range t.AcceptanceCriteria {
		acs = append(acs, "- [ ] "+renderAC(ac))
	}
	section(&b, "Acceptance Criteria", strings.Join(acs, "\n"))
	if len(t.NFRs) > 0 {
		var lines []string
		for _, n := range t.NFRs {
			lines = append(lines, fmt.Sprintf("- [ ] %s: %s", n.ID, n.Text))
		}
		section(&b, "Non-Functional Requirements", strings.Join(lines, "\n"))
	}
	section(&b, "Technical Details", renderTech(t.TechnicalDetails))
	section(&b, "Feature Flag & Rollout", renderFlag(t.FeatureFlag))
	section(&b, "Release Notes", renderRelease(t.ReleaseNotes))
	section(&b, "User Interface", renderUI(t.UserInterface))
	section(&b, "Logging", renderLogging(t.Logging))
	section(&b, "Metrics, Monitoring & SLO", renderMetrics(t.Metrics))
	section(&b, "Analytics / Statistics Events", renderAnalytics(t.AnalyticsEvents))
	section(&b, "Environment & Test Data", renderEnv(t.Environment))
	section(&b, "Dependencies, Risks & Links", renderDeps(t.DependenciesRisks, t.Links))
	section(&b, "Notes", t.Notes)
	return b.String()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func section(b *strings.Builder, heading, body string) {
	if strings.TrimSpace(body) == "" {
		return
	}
	fmt.Fprintf(b, "\n## %s\n%s\n", heading, strings.TrimRight(body, "\n"))
}

// renderAC writes "AC-n (tags) [kind]: text". Happy is the default kind and is left out.
func renderAC(ac common.AcceptanceCriterion) string {
	var b strings.Builder
	fmt.Fprintf(&b, "AC-%d", ac.Number)
	if len(ac.Tags) > 0 {
		fmt.Fprintf(&b, " (%s)", strings.Join(ac.Tags, ", "))
	}
	if ac.Kind != "" && ac.Kind != common.AcKindHappy {
		fmt.Fprintf(&b, " [%s]", ac.Kind)
	}
	fmt.Fprintf(&b, ": %s", ac.Text)
	return b.String()
}

type lineWriter struct{ lines []string }

func (w *lineWriter) add(label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	value = strings.ReplaceAll(strings.TrimRight(value, "\n"), "\n", "\n  ")
	w.lines = append(w.lines, "- "+label+": "+value)
}

func (w *lineWriter) list(label string, values []string) { w.add(label, strings.Join(values, ", ")) }

func (w *lineWriter) String() string { return strings.Join(w.lines, "\n") }

// joinParts writes parts separated by " · " and drops empty trailing parts.
func joinParts(parts ...string) string {
	for len(parts) > 0 && strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, dotSep)
}

func renderTech(td *common.TechnicalDetails) string {
	if td == nil {
		return ""
	}
	var w lineWriter
	w.list("Services / modules", td.Services)
	w.add("API contract", td.APIContract)
	w.add("Data / schema / migration", td.DataMigration)
	w.add("Idempotency / retries / timeouts / concurrency", td.Idempotency)
	w.list("Config keys / secrets (names only)", td.ConfigKeys)
	w.list("Vendors / integrations", td.Vendors)
	w.add("Specific instructions for implementers or QA", td.ImplementerNotes)
	return w.String()
}

func renderFlag(f *common.FeatureFlag) string {
	if f == nil {
		return ""
	}
	var w lineWriter
	w.add("Flag name", f.Name)
	w.add("Owner", f.Owner)
	if d := f.Defaults; d != nil {
		var parts []string
		for _, kv := range [][2]string{{"local-compose", d.LocalCompose}, {"preview", d.Preview}, {"staging", d.Staging}, {"prod", d.Prod}} {
			if kv[1] != "" {
				parts = append(parts, kv[0]+"="+kv[1])
			}
		}
		w.add("Default per environment", strings.Join(parts, dotSep))
	}
	w.add("Rollout plan", f.RolloutPlan)
	w.add("Kill switch", f.KillSwitch)
	w.add("Behavior when OFF", f.BehaviorWhenOff)
	w.add("Cleanup ticket", deref(f.CleanupTicketTempID))
	return w.String()
}

func renderRelease(r *common.ReleaseNotes) string {
	if r == nil {
		return ""
	}
	var w lineWriter
	w.add("Title", r.Title)
	w.add("Description", r.Description)
	for i, im := range r.Impacts {
		w.add(fmt.Sprintf("Impact %d", i+1), im)
	}
	w.add("Audience", string(r.Audience))
	w.add("Visibility", string(r.Visibility))
	return w.String()
}

func renderUI(u *common.UserInterface) string {
	if u == nil {
		return ""
	}
	var w lineWriter
	w.list("Screens", u.Screens)
	w.list("Routes", u.Routes)
	w.add("Design link", deref(u.DesignLink))
	w.list("States to cover", u.States)
	w.add("Accessibility", u.Accessibility)
	w.list("Browsers / devices", u.Browsers)
	w.add("Visual baseline", u.VisualBaseline)
	return w.String()
}

func renderLogging(l *common.LoggingSpec) string {
	if l == nil {
		return ""
	}
	var w lineWriter
	for _, e := range l.Events {
		w.add("Event", joinParts(e.Name, e.Level, e.When, strings.Join(e.Fields, ", ")))
	}
	w.list("Required fields on every line", l.RequiredFieldsEveryLine)
	w.list("Never log", l.NeverLog)
	w.add("Retention / destination", l.Retention)
	return w.String()
}

func renderMetrics(m *common.MetricsSpec) string {
	if m == nil {
		return ""
	}
	var w lineWriter
	for _, x := range m.Metrics {
		w.add("Metric", joinParts(x.Name, x.Type, strings.Join(x.Labels, ", ")))
	}
	w.add("Dashboard / panel", m.Dashboard)
	for _, a := range m.Alerts {
		w.add("Alert", a)
	}
	w.add("SLO / SLA touched", m.SLOTouched)
	return w.String()
}

func renderAnalytics(events []common.AnalyticsEvent) string {
	var w lineWriter
	for _, e := range events {
		w.add("Event", joinParts(e.Name, e.When, strings.Join(e.Attributes, ", "), e.Consumer))
	}
	return w.String()
}

func renderEnv(e *common.TicketEnvironment) string {
	if e == nil {
		return ""
	}
	var w lineWriter
	w.add("Environment", e.Name)
	w.add("Test data", e.TestData)
	return w.String()
}

func renderDeps(d *common.DependenciesRisks, links []common.Link) string {
	var w lineWriter
	if d != nil {
		w.list("Depends on", d.DependsOn)
		w.list("Vendors in test", d.VendorsInTest)
		w.add("Risks", d.Risks)
		w.add("Rollback", d.Rollback)
	}
	for _, l := range links {
		w.add("Link", fmt.Sprintf("[%s](%s)", l.Title, l.URL))
	}
	return w.String()
}
