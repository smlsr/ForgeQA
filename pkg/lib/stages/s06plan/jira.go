package s06plan

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
)

// publish writes the plan to the tracker: the attachment, description section
// or comment named by jira.planTarget, the qa:plan-ready label and QA Status =
// Plan Ready. Every write is idempotent, so a retried stage adds nothing twice.
// A ticket without a tracker key has nothing to write to.
func publish(ctx context.Context, rc *pipeline.RunContext, out Output) error {
	tr := rc.Adapters.Tracker
	if tr == nil || rc.Ticket == nil || rc.Ticket.Key == "" {
		return nil
	}
	key, pass := rc.Ticket.Key, rc.Run.Pass
	md := Markdown(key, pass, out)

	target := TargetAttachment
	var statusField = pipeline.FieldQAStatus
	if j := rc.Project.Jira; j != nil {
		if j.PlanTarget != "" {
			target = j.PlanTarget
		}
		if f := j.Fields[pipeline.FieldQAStatus]; f != "" {
			statusField = f
		}
	}
	switch target {
	case TargetAttachment:
		if err := tr.AddAttachment(ctx, key, AttachmentName(pass), strings.NewReader(md)); err != nil {
			return fmt.Errorf("s06plan: attach plan to %s: %w", key, err)
		}
	case TargetDescriptionSection:
		issue, err := tr.GetIssue(ctx, key)
		if err != nil {
			return fmt.Errorf("s06plan: read %s: %w", key, err)
		}
		if err := tr.UpdateDescription(ctx, key, replaceSection(issue.Description, sectionTitle(pass), md)); err != nil {
			return fmt.Errorf("s06plan: write plan section of %s: %w", key, err)
		}
	case TargetComment:
		if _, err := tr.UpsertComment(ctx, key, fmt.Sprintf("forge:qa:%s:plan:pass%d", key, pass), md); err != nil {
			return fmt.Errorf("s06plan: comment plan on %s: %w", key, err)
		}
	default:
		rc.Logger.Warn().Str("plan_target", target).Msg("unknown jira.planTarget, plan not written")
	}

	issue, err := tr.GetIssue(ctx, key)
	if err != nil {
		return fmt.Errorf("s06plan: read %s: %w", key, err)
	}
	if !slices.Contains(issue.Labels, LabelPlanReady) {
		if err := tr.SetLabels(ctx, key, []string{LabelPlanReady}, nil); err != nil {
			return fmt.Errorf("s06plan: label %s: %w", key, err)
		}
	}
	if err := tr.SetFields(ctx, key, map[string]any{statusField: QAStatusPlanReady}); err != nil {
		rc.Logger.Warn().Err(err).Str("field", statusField).Msg("QA Status Plan Ready skipped")
	}
	return nil
}

func sectionTitle(pass int) string { return fmt.Sprintf("QA Test Plan (pass %d)", pass) }

// replaceSection replaces the "## title" section of a description in place,
// or appends it when the description has none. The section ends at the next
// level-2 heading, so the body's own headings drop one level and its top
// heading gives way to the section title.
func replaceSection(desc, title, body string) string {
	section := "## " + title + "\n\n" + strings.ReplaceAll("\n"+stripTitle(body), "\n## ", "\n### ")[1:]
	if !strings.HasSuffix(section, "\n") {
		section += "\n"
	}
	lines := strings.Split(desc, "\n")
	start := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "## "+title })
	if start < 0 {
		if strings.TrimSpace(desc) == "" {
			return section
		}
		return strings.TrimRight(desc, "\n") + "\n\n" + section
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			end = i
			break
		}
	}
	var b bytes.Buffer
	b.WriteString(strings.Join(lines[:start], "\n"))
	if start > 0 {
		b.WriteString("\n")
	}
	b.WriteString(section)
	if end < len(lines) {
		b.WriteString("\n" + strings.Join(lines[end:], "\n"))
	}
	return b.String()
}

func stripTitle(md string) string {
	if strings.HasPrefix(md, "# ") {
		if _, rest, ok := strings.Cut(md, "\n"); ok {
			return strings.TrimLeft(rest, "\n")
		}
	}
	return md
}
