package s06plan

import (
	"fmt"
	"strings"
)

// AttachmentName is the file the plan is attached as.
func AttachmentName(pass int) string { return fmt.Sprintf("qa-test-plan-pass%d.md", pass) }

// Markdown renders the plan for people who never open the console. Cell text
// is escaped so a case never breaks the tables.
func Markdown(ticketRef string, pass int, out Output) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# QA test plan: %s (pass %d)\n\n", ticketRef, pass)
	est := out.Plan.Estimates
	fmt.Fprintf(&b, "%d cases, about %d min to execute", est.Cases, est.Minutes)
	if out.AuthoringMinutes > 0 {
		fmt.Fprintf(&b, " and %d min to author", out.AuthoringMinutes)
	}
	if est.CostUsdMicros > 0 {
		fmt.Fprintf(&b, ", about $%.2f", float64(est.CostUsdMicros)/1e6)
	}
	b.WriteString(".\n\n## Cases\n\n| Case | Criteria | Kind | Priority | Skill | Decision | Environment | Target |\n|---|---|---|---|---|---|---|---|\n")
	for _, c := range out.Plan.Cases {
		skill := c.SkillKey
		if skill == "" {
			skill = "none (selection gap)"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n", cell(c.ID), cell(strings.Join(c.ACIDs, ", ")), c.Kind,
			c.Priority, cell(skill), c.Decision, cell(c.Environment), cell(c.Target))
	}
	b.WriteString("\n## Traceability\n\n| Criterion | Cases |\n|---|---|\n")
	for _, e := range out.Plan.RTM {
		cases := strings.Join(e.CaseIDs, ", ")
		if cases == "" {
			cases = "none (incomplete)"
		}
		fmt.Fprintf(&b, "| %s | %s |\n", cell(e.ACID), cell(cases))
	}
	list(&b, "Not applicable", out.NotApplicable)
	list(&b, "Exit criteria", out.Plan.ExitCriteria)
	list(&b, "Environments", out.Plan.Environments)
	list(&b, "Test data (synthetic)", out.Plan.Data)
	list(&b, "Regression", out.Plan.Regression)
	list(&b, "Risks", out.Risks)
	return b.String()
}

func list(b *strings.Builder, title string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "\n## %s\n\n", title)
	for _, it := range items {
		fmt.Fprintf(b, "- %s\n", strings.ReplaceAll(it, "\n", " "))
	}
}

func cell(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "|", "\\|")
	return s
}
