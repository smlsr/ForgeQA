package s11dispose

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
)

// Logical names of the tracker transitions and fields. The project maps them to
// its own transition names and custom field ids in jira.transitions and jira.fields.
const (
	TransitionPassed             = "qaPassed"
	TransitionFailed             = "qaFailed"
	TransitionRisk               = "qaRisk"
	TransitionNeedsClarification = "needsClarification"
)

// Logical names of the QA fields written to the tracker.
const (
	FieldQAStatus            = "qaStatus"
	FieldQAPass              = "qaPass"
	FieldQARunID             = "qaRunId"
	FieldQAEvidence          = "qaEvidence"
	FieldQATaskComplexity    = "qaTaskComplexity"
	FieldQATestingComplexity = "qaTestingComplexity"
	FieldQABlastRadius       = "qaBlastRadius"
)

// The pull request check: its name and the three states S11 plans. The SCM
// port has no neutral state, so a RISK run, which waits for manual QA, is pending.
const (
	CheckName         = "forge-qa"
	CheckStateSuccess = "success"
	CheckStateFailure = "failure"
	CheckStatePending = "pending"
)

const (
	checkDescriptionMaxRunes   = 140
	notificationEventFinished  = "run.finished"
	notificationEventKickedOut = "run.kicked_back"
)

// WritePlan is what qa-poller (C-007) writes to the tracker and the SCM after
// run.finished. S11 builds it and stores it in 11-report.json; it never calls
// the tracker or the SCM itself, so the worker does not wait on vendor latency.
type WritePlan struct {
	RunID     string         `json:"runId"`
	ProjectID string         `json:"projectId"`
	TicketRef string         `json:"ticketRef"`
	Pass      int            `json:"pass"`
	Overall   common.Overall `json:"overall"`
	// WouldWrite is true for a ticketless run: the tracker part is empty and
	// the writes it would have made are listed in the stage's wouldWrite.
	WouldWrite    bool           `json:"wouldWrite"`
	Tracker       *TrackerPlan   `json:"tracker,omitempty"`
	PR            *PRPlan        `json:"pr,omitempty"`
	Notifications []Notification `json:"notifications,omitempty"`
}

// TrackerPlan is the tracker write of a run.
type TrackerPlan struct {
	// Comment is upserted by its marker: one living comment per ticket.
	Comment CommentPlan `json:"comment"`
	// Fields are set by the tracker field name or custom field id.
	Fields map[string]any `json:"fields,omitempty"`
	// Labels holds the exclusive qa:* label: one to add, the other four to remove.
	Labels LabelPlan `json:"labels"`
	// Transition is the tracker transition name to run.
	Transition string `json:"transition,omitempty"`
}

// CommentPlan is a comment written by marker.
type CommentPlan struct {
	Marker string `json:"marker"`
	Body   string `json:"body"`
}

// LabelPlan is the label change of the exclusive qa:* set.
type LabelPlan struct {
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// PRPlan is the pull request write of a run.
type PRPlan struct {
	// Check is the commit status named forge-qa; nil when the run has no commit.
	Check *CheckPlan `json:"check,omitempty"`
	// Comment is upserted by marker; nil when the run has no pull request URL.
	Comment *PRCommentPlan `json:"comment,omitempty"`
}

// CheckPlan is a commit status or check run.
type CheckPlan struct {
	Name        string `json:"name"`
	Commit      string `json:"commit"`
	State       string `json:"state"`
	TargetURL   string `json:"targetUrl,omitempty"`
	Description string `json:"description"`
}

// PRCommentPlan is the pull request comment.
type PRCommentPlan struct {
	PRID   string `json:"prId,omitempty"`
	PRURL  string `json:"prUrl"`
	Marker string `json:"marker"`
	Body   string `json:"body"`
}

// Notification is a message the notifier sends for the run.
type Notification struct {
	Event string `json:"event"`
	Text  string `json:"text"`
}

// planInput is what the plan is made from.
type planInput struct {
	run        common.Run
	project    *common.ProjectConfig
	verdict    common.Verdict
	scores     *common.ScoresOutput
	ticketless bool
	baseURL    string
	jira       string
	pr         string
	slack      string
	check      string
	runURL     string
}

func buildPlan(in planInput) (WritePlan, []string, error) {
	add, remove, err := render.Labels(in.verdict.Overall)
	if err != nil {
		return WritePlan{}, nil, err
	}
	v := in.verdict
	plan := WritePlan{
		RunID: v.RunID, ProjectID: v.ProjectID, TicketRef: v.TicketRef, Pass: v.Pass, Overall: v.Overall,
		WouldWrite: in.ticketless,
	}
	tracker := TrackerPlan{
		Comment:    CommentPlan{Marker: render.MarkerFor(v.TicketRef), Body: in.jira},
		Fields:     fieldValues(in, v),
		Labels:     LabelPlan{Add: []string{add}, Remove: remove},
		Transition: mapped(in.project, true, transitionFor(v.Overall)),
	}
	var wouldWrite []string
	if in.ticketless {
		wouldWrite = tracker.describe()
	} else {
		plan.Tracker = &tracker
	}
	if pr := prPlan(in, v); pr != nil {
		plan.PR = pr
	}
	plan.Notifications = []Notification{{Event: notificationEventFinished, Text: in.slack}}
	if v.Overall == common.OverallFail || v.Overall == common.OverallKickedBack {
		plan.Notifications = append(plan.Notifications, Notification{Event: notificationEventKickedOut, Text: in.slack})
	}
	return plan, wouldWrite, nil
}

func (t TrackerPlan) describe() []string {
	out := []string{"tracker.comment " + t.Comment.Marker}
	for _, l := range t.Labels.Add {
		out = append(out, "tracker.label +"+l)
	}
	for _, l := range t.Labels.Remove {
		out = append(out, "tracker.label -"+l)
	}
	keys := make([]string, 0, len(t.Fields))
	for k := range t.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, "tracker.field "+k)
	}
	if t.Transition != "" {
		out = append(out, "tracker.transition "+t.Transition)
	}
	return out
}

func transitionFor(o common.Overall) string {
	switch o {
	case common.OverallPass:
		return TransitionPassed
	case common.OverallFail:
		return TransitionFailed
	case common.OverallRisk:
		return TransitionRisk
	}
	return TransitionNeedsClarification
}

// mapped returns the project's name for a logical transition or field name, or
// the logical name when the project did not configure one.
func mapped(p *common.ProjectConfig, transition bool, logical string) string {
	if p == nil || p.Jira == nil {
		return logical
	}
	m := p.Jira.Fields
	if transition {
		m = p.Jira.Transitions
	}
	if name := m[logical]; name != "" {
		return name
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
	}
	return "Needs Clarification"
}

func fieldValues(in planInput, v common.Verdict) map[string]any {
	f := func(logical string) string { return mapped(in.project, false, logical) }
	out := map[string]any{
		f(FieldQAStatus): qaStatus(v.Overall),
		f(FieldQAPass):   v.Pass,
		f(FieldQARunID):  v.RunID,
	}
	if in.runURL != "" {
		out[f(FieldQAEvidence)] = in.runURL
	}
	if s := in.scores; s != nil {
		out[f(FieldQATaskComplexity)] = s.Task.Score
		out[f(FieldQATestingComplexity)] = s.Testing.Score
		out[f(FieldQABlastRadius)] = s.BlastRadius.Score
	}
	return out
}

var trailingNumber = regexp.MustCompile(`(\d+)/?$`)

// prID returns the pull request id of a run: the one it carries, else the
// number at the end of the URL.
func prID(ref *common.RunRef) string {
	if ref == nil {
		return ""
	}
	if ref.PRID != "" {
		return ref.PRID
	}
	if u, err := url.Parse(ref.PRURL); err == nil {
		if m := trailingNumber.FindStringSubmatch(u.Path); m != nil {
			if _, err := strconv.Atoi(m[1]); err == nil {
				return m[1]
			}
		}
	}
	return ""
}

func checkState(o common.Overall) string {
	switch o {
	case common.OverallPass:
		return CheckStateSuccess
	case common.OverallRisk:
		return CheckStatePending
	}
	return CheckStateFailure
}

func prPlan(in planInput, v common.Verdict) *PRPlan {
	ref := in.run.Ref
	if ref == nil {
		return nil
	}
	pr := &PRPlan{}
	if ref.Commit != "" && !in.ticketless {
		pr.Check = &CheckPlan{
			Name: CheckName, Commit: ref.Commit, State: checkState(v.Overall), TargetURL: in.runURL,
			Description: truncate(in.check, checkDescriptionMaxRunes),
		}
	}
	if ref.PRURL != "" {
		pr.Comment = &PRCommentPlan{PRID: prID(ref), PRURL: ref.PRURL, Marker: render.PRMarkerFor(v.TicketRef), Body: in.pr}
	}
	if pr.Check == nil && pr.Comment == nil {
		return nil
	}
	return pr
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
