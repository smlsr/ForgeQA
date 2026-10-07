package s11dispose

import (
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
)

// Logical field names of the QA custom fields. The project maps each to a
// tracker field id in jira.fields; an unmapped name is used as it is.
const (
	FieldQAStatus         = "qaStatus"
	FieldQAPass           = "qaPass"
	FieldQARunID          = "qaRunId"
	FieldQAEvidence       = "qaEvidence"
	FieldQATaskComplexity = "qaTaskComplexity"
	FieldQATestComplexity = "qaTestingComplexity"
	FieldQABlastRadius    = "qaBlastRadius"
)

// Logical transition names, mapped to tracker names in jira.transitions.
const (
	TransitionPassed             = "qaPassed"
	TransitionFailed             = "qaFailed"
	TransitionRisk               = "qaRisk"
	TransitionNeedsClarification = "needsClarification"
)

// Events a notification can subscribe to, as the notifier names them.
const (
	EventRunFinished   = "run.finished"
	EventRunKickedBack = "run.kicked_back"
	EventQueueEnqueued = "queue.enqueued"
)

// WritePlan is what qa-poller performs when run.finished arrives. The worker
// only plans: it never waits for the tracker or the source host.
type WritePlan struct {
	// WouldWrite is true for a ticketless run: nothing is written to a tracker.
	WouldWrite bool `json:"wouldWrite"`
	// TicketRef is the ticket the plan is for.
	TicketRef string `json:"ticketRef"`
	// Overall is the verdict outcome the plan renders.
	Overall common.Overall `json:"overall"`
	// Tracker is nil for a ticketless run.
	Tracker *TrackerPlan `json:"tracker,omitempty"`
	// SCM is nil when there is nothing to write to the source host.
	SCM *SCMPlan `json:"scm,omitempty"`
	// Notifications lists the project notifications the run triggers.
	Notifications []NotificationPlan `json:"notifications"`
}

// CommentPlan names a rendered comment and the marker that makes its upsert idempotent.
type CommentPlan struct {
	Marker     string `json:"marker"`
	RenderKind string `json:"renderKind"`
	RenderID   string `json:"renderId"`
}

// LabelPlan is the exclusive label change: set one, remove the others.
type LabelPlan struct {
	Set    string   `json:"set"`
	Remove []string `json:"remove"`
}

// TrackerPlan is the tracker half of the plan.
type TrackerPlan struct {
	Key        string         `json:"key"`
	Comment    CommentPlan    `json:"comment"`
	Fields     map[string]any `json:"fields"`
	Labels     LabelPlan      `json:"labels"`
	Transition string         `json:"transition"`
}

// CheckPlan is the pull request check (a build status on Bitbucket).
type CheckPlan struct {
	Name    string `json:"name"`
	SHA     string `json:"sha"`
	State   string `json:"state"`
	Summary string `json:"summary"`
	URL     string `json:"url"`
}

// PRCommentPlan is the pull request comment.
type PRCommentPlan struct {
	PRID  string `json:"prId,omitempty"`
	PRURL string `json:"prUrl"`
	CommentPlan
}

// SCMPlan is the source host half of the plan.
type SCMPlan struct {
	Check   *CheckPlan     `json:"check,omitempty"`
	Comment *PRCommentPlan `json:"comment,omitempty"`
}

// NotificationPlan is one project notification the run triggers. TargetRef is
// the secret reference name of the target, never the target itself.
type NotificationPlan struct {
	Channel   string `json:"channel"`
	TargetRef string `json:"targetRef"`
	Event     string `json:"event"`
	Text      string `json:"text"`
}

// planInput is everything buildPlan reads.
type planInput struct {
	run        common.Run
	project    *common.ProjectConfig
	verdict    common.Verdict
	ticketless bool
	consoleURL string
	renderIDs  map[string]string
	check      string
	slack      string
	scores     scoreSet
	enqueued   bool
}

type scoreSet struct{ task, testing, blast *int }

func buildPlan(in planInput) (WritePlan, error) {
	set, remove, err := render.LabelPlan(in.verdict.Overall)
	if err != nil {
		return WritePlan{}, err
	}
	run, ref := in.run, in.verdict.TicketRef
	plan := WritePlan{WouldWrite: in.ticketless, TicketRef: ref, Overall: in.verdict.Overall, Notifications: []NotificationPlan{}}
	var jira common.JiraConfig
	if in.project != nil && in.project.Jira != nil {
		jira = *in.project.Jira
	}
	if !in.ticketless {
		plan.Tracker = &TrackerPlan{
			Key:        ref,
			Comment:    CommentPlan{Marker: "forge:qa:" + ref, RenderKind: render.KindJiraComment, RenderID: in.renderIDs[render.KindJiraComment]},
			Fields:     fieldValues(jira.Fields, in, run),
			Labels:     LabelPlan{Set: set, Remove: remove},
			Transition: mapped(jira.Transitions, transitionFor(in.verdict.Overall)),
		}
	}
	plan.SCM = scmPlan(in, run)
	plan.Notifications = notifications(in)
	return plan, nil
}

func scmPlan(in planInput, run common.Run) *SCMPlan {
	if run.Ref == nil {
		return nil
	}
	var p SCMPlan
	if !in.ticketless && run.Ref.Commit != "" {
		p.Check = &CheckPlan{
			Name: render.CheckName, SHA: run.Ref.Commit, State: render.CheckState(in.verdict.Overall),
			Summary: in.check, URL: render.ConsoleRunURL(in.consoleURL, run.ID),
		}
	}
	if run.Ref.PRURL != "" {
		p.Comment = &PRCommentPlan{
			PRID: run.Ref.PRID, PRURL: run.Ref.PRURL,
			CommentPlan: CommentPlan{Marker: "forge:qa:" + in.verdict.TicketRef + ":pr", RenderKind: render.KindPRComment, RenderID: in.renderIDs[render.KindPRComment]},
		}
	}
	if p.Check == nil && p.Comment == nil {
		return nil
	}
	return &p
}

func fieldValues(names map[string]string, in planInput, run common.Run) map[string]any {
	key := func(logical string) string { return mapped(names, logical) }
	fields := map[string]any{
		key(FieldQAStatus):   qaStatus(in.verdict.Overall),
		key(FieldQAPass):     in.verdict.Pass,
		key(FieldQARunID):    run.ID,
		key(FieldQAEvidence): render.ConsoleRunURL(in.consoleURL, run.ID),
	}
	for logical, v := range map[string]*int{
		FieldQATaskComplexity: in.scores.task, FieldQATestComplexity: in.scores.testing, FieldQABlastRadius: in.scores.blast,
	} {
		if v != nil {
			fields[key(logical)] = *v
		}
	}
	return fields
}

func mapped(names map[string]string, logical string) string {
	if n := names[logical]; n != "" {
		return n
	}
	return logical
}

func qaStatus(o common.Overall) string {
	switch o {
	case common.OverallPass:
		return "Pass"
	case common.OverallFail:
		return "Fail"
	case common.OverallRisk:
		return "Risk"
	case common.OverallKickedBack:
		return "Needs Clarification"
	default:
		return string(o)
	}
}

func transitionFor(o common.Overall) string {
	switch o {
	case common.OverallPass:
		return TransitionPassed
	case common.OverallFail:
		return TransitionFailed
	case common.OverallRisk:
		return TransitionRisk
	default:
		return TransitionNeedsClarification
	}
}

// events returns the notification events the run triggers, in publish order.
func events(in planInput) []string {
	out := []string{EventRunFinished}
	switch in.verdict.Overall {
	case common.OverallFail, common.OverallKickedBack:
		out = append(out, EventRunKickedBack)
	}
	if in.enqueued {
		out = append(out, EventQueueEnqueued)
	}
	return out
}

func notifications(in planInput) []NotificationPlan {
	out := []NotificationPlan{}
	if in.project == nil {
		return out
	}
	for _, event := range events(in) {
		for _, n := range in.project.Notifications {
			if !n.Enabled || !contains(n.Events, event) {
				continue
			}
			out = append(out, NotificationPlan{Channel: n.Channel, TargetRef: n.TargetRef, Event: event, Text: in.slack})
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// wouldWriteEntries lists, for a ticketless run, the writes a linked run would
// have made. They go to ReportResult.WouldWrite.
func wouldWriteEntries(in planInput, run common.Run) []string {
	set, _, err := render.LabelPlan(in.verdict.Overall)
	if err != nil {
		return nil
	}
	ref := in.verdict.TicketRef
	out := []string{
		"tracker.comment " + "forge:qa:" + ref,
		"tracker.labels set " + set,
		"tracker.fields " + strings.Join(fieldNames(in, run), ","),
		"tracker.transition " + transitionFor(in.verdict.Overall),
	}
	if run.Ref != nil && run.Ref.Commit != "" {
		out = append(out, fmt.Sprintf("scm.check %s %s", render.CheckName, render.CheckState(in.verdict.Overall)))
	}
	return out
}

func fieldNames(in planInput, run common.Run) []string {
	var names []string
	for k := range fieldValues(nil, in, run) {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
