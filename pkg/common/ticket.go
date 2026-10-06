package common

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Ticket is the normalized ticket every intake path produces (Jira, pasted
// markdown, JSON, API, local file). Only the core sections are required;
// optional sections are pointers and stay absent when the author left them out.
type Ticket struct {
	Key                string                `json:"key,omitempty" desc:"Tracker issue key when the ticket is linked to one, for example FQA-229."`
	Source             TicketSource          `json:"source,omitempty" desc:"Where the ticket came from: jira, pasted, api, file or pr."`
	TempID             string                `json:"tempId,omitempty" desc:"Planning id used before a tracker key exists, for example P-003."`
	Summary            string                `json:"summary" minLength:"1" maxLength:"255" desc:"One-line ticket title."`
	IssueType          IssueType             `json:"issueType" desc:"Tracker issue type."`
	Priority           Priority              `json:"priority,omitempty" desc:"Tracker priority."`
	Labels             []string              `json:"labels,omitempty" desc:"Tracker labels."`
	Layer              Layer                 `json:"layer,omitempty" desc:"Which side of the stack the ticket changes."`
	Systems            []TicketSystem        `json:"systems,omitempty" desc:"Systems and components the ticket touches."`
	AreasProposed      []string              `json:"areasProposed,omitempty" desc:"Area slugs the author proposes."`
	ForgeRepo          *string               `json:"forgeRepo,omitempty" desc:"Repository URL the implementation lives in."`
	ForgeMode          *string               `json:"forgeMode,omitempty" desc:"Forge mode: feature, bug, refactor, docs, upgrade, plan or test-coverage."`
	ParentTempID       *string               `json:"parentTempId,omitempty" desc:"Planning id of the parent ticket."`
	BlockedByTempIDs   []string              `json:"blockedByTempIds,omitempty" desc:"Planning ids of tickets that must merge first."`
	Why                string                `json:"why" desc:"Why the work matters, 40 to 150 words (checked by the S01 gate, not by the schema)."`
	What               string                `json:"what" desc:"What will be built or changed."`
	OutOfScope         []string              `json:"outOfScope,omitempty" desc:"Things the ticket explicitly does not cover."`
	AcceptanceCriteria []AcceptanceCriterion `json:"acceptanceCriteria" minItems:"1" desc:"Acceptance criteria in Given/When/Then form. The S01 gate wants at least two."`
	NFRs               []NFR                 `json:"nfrs,omitempty" desc:"Non-functional requirements, each with a number and a unit."`
	TechnicalDetails   *TechnicalDetails     `json:"technicalDetails,omitempty" desc:"Services, contracts and config the ticket touches."`
	FeatureFlag        *FeatureFlag          `json:"featureFlag,omitempty" desc:"Feature flag and rollout plan."`
	ReleaseNotes       *ReleaseNotes         `json:"releaseNotes,omitempty" desc:"Release-note block used for the weekly changelog."`
	UserInterface      *UserInterface        `json:"userInterface,omitempty" desc:"Screens, routes and states for UI tickets."`
	Logging            *LoggingSpec          `json:"logging,omitempty" desc:"Log events and fields the change must emit."`
	Metrics            *MetricsSpec          `json:"metrics,omitempty" desc:"Metrics, dashboards, alerts and SLOs the change touches."`
	AnalyticsEvents    []AnalyticsEvent      `json:"analyticsEvents,omitempty" desc:"Product analytics events the change emits."`
	Environment        *TicketEnvironment    `json:"environment,omitempty" desc:"Environment and test data the ticket is verified in."`
	DependenciesRisks  *DependenciesRisks    `json:"dependenciesRisks,omitempty" desc:"Dependencies, risks and rollback plan."`
	Notes              string                `json:"notes,omitempty" desc:"Free-form notes from the author."`
	Links              []Link                `json:"links,omitempty" desc:"Reference links."`
}

// TicketSystem names a system and the component inside it.
type TicketSystem struct {
	System    string `json:"system" desc:"Product or system name, for example humanifyos-voice."`
	Component string `json:"component" desc:"Tracker component or area slug, for example translation."`
}

// NFR is a non-functional requirement.
type NFR struct {
	ID   string `json:"id" pattern:"^NFR-\\d+$" desc:"Requirement id, NFR-n."`
	Text string `json:"text" desc:"The requirement, with a number and a unit."`
}

// TechnicalDetails lists what the ticket touches technically.
type TechnicalDetails struct {
	Services         []string `json:"services,omitempty" desc:"Services and lock folders the ticket edits."`
	APIContract      string   `json:"apiContract,omitempty" desc:"additive, breaking or none, plus the operations affected."`
	DataMigration    string   `json:"dataMigration,omitempty" desc:"Data migration the ticket ships, or none."`
	Idempotency      string   `json:"idempotency,omitempty" desc:"How repeated requests are made safe."`
	ConfigKeys       []string `json:"configKeys,omitempty" desc:"Config key names. Never secret values."`
	Vendors          []string `json:"vendors,omitempty" desc:"External vendors the change calls."`
	ImplementerNotes string   `json:"implementerNotes,omitempty" desc:"Hints for the implementer."`
}

// FeatureFlag describes a flag and its rollout.
type FeatureFlag struct {
	Name                string               `json:"name,omitempty" desc:"Flag name."`
	Owner               string               `json:"owner,omitempty" desc:"Person or team that owns the flag."`
	Defaults            *FeatureFlagDefaults `json:"defaults,omitempty" desc:"Default value per environment."`
	RolloutPlan         string               `json:"rolloutPlan,omitempty" desc:"How the flag is rolled out."`
	KillSwitch          string               `json:"killSwitch,omitempty" desc:"How the feature is switched off in an incident."`
	BehaviorWhenOff     string               `json:"behaviorWhenOff,omitempty" desc:"What users see while the flag is off."`
	CleanupTicketTempID *string              `json:"cleanupTicketTempId,omitempty" desc:"Planning id of the ticket that removes the flag."`
}

// FeatureFlagDefaults holds the flag default per environment.
type FeatureFlagDefaults struct {
	LocalCompose string `json:"localCompose,omitempty" desc:"Default in local compose."`
	Preview      string `json:"preview,omitempty" desc:"Default in preview environments."`
	Staging      string `json:"staging,omitempty" desc:"Default in staging."`
	Prod         string `json:"prod,omitempty" desc:"Default in production."`
}

// ReleaseNotes is the changelog block of a ticket.
type ReleaseNotes struct {
	Title       string            `json:"title" desc:"Release-note title."`
	Description string            `json:"description" maxLength:"280" desc:"Release-note text, at most 280 characters."`
	Impacts     []string          `json:"impacts,omitempty" maxItems:"3" desc:"At most three user-visible impacts."`
	Audience    ReleaseAudience   `json:"audience" desc:"Who the note is for."`
	Visibility  ReleaseVisibility `json:"visibility" desc:"Whether the note is announced or silent."`
}

// UserInterface describes the UI part of a ticket.
type UserInterface struct {
	Screens        []string `json:"screens,omitempty" desc:"Screen ids."`
	Routes         []string `json:"routes,omitempty" desc:"Console routes."`
	DesignLink     *string  `json:"designLink,omitempty" desc:"Link to the design."`
	States         []string `json:"states,omitempty" desc:"UI states to cover: loading, empty, error and so on."`
	Accessibility  string   `json:"accessibility,omitempty" desc:"Accessibility requirements."`
	Browsers       []string `json:"browsers,omitempty" desc:"Browsers to verify in."`
	VisualBaseline string   `json:"visualBaseline,omitempty" desc:"Visual baseline reference."`
}

// LoggingSpec lists log events and fields.
type LoggingSpec struct {
	Events                  []LogEvent `json:"events,omitempty" desc:"Log events the change emits."`
	RequiredFieldsEveryLine []string   `json:"requiredFieldsEveryLine,omitempty" desc:"Fields every log line carries."`
	NeverLog                []string   `json:"neverLog,omitempty" desc:"Data classes that must never appear in logs."`
	Retention               string     `json:"retention,omitempty" desc:"Log retention."`
}

// LogEvent is one named log event.
type LogEvent struct {
	Name   string   `json:"name" desc:"Event name."`
	Level  string   `json:"level,omitempty" desc:"Log level."`
	When   string   `json:"when,omitempty" desc:"When the event is logged."`
	Fields []string `json:"fields,omitempty" desc:"Fields the event carries."`
}

// MetricsSpec lists metrics, dashboards and SLOs.
type MetricsSpec struct {
	Metrics    []MetricSpec `json:"metrics,omitempty" desc:"Metrics the change emits."`
	Dashboard  string       `json:"dashboard,omitempty" desc:"Dashboard that shows them."`
	Alerts     []string     `json:"alerts,omitempty" desc:"Alerts that fire on them."`
	SLOTouched string       `json:"sloTouched,omitempty" desc:"SLO the change affects, or none."`
}

// MetricSpec is one metric.
type MetricSpec struct {
	Name   string   `json:"name" desc:"Metric name."`
	Type   string   `json:"type,omitempty" desc:"Metric type: counter, gauge or histogram."`
	Labels []string `json:"labels,omitempty" desc:"Label names."`
}

// AnalyticsEvent is a product analytics event.
type AnalyticsEvent struct {
	Name       string   `json:"name" desc:"Event name."`
	When       string   `json:"when,omitempty" desc:"When the event fires."`
	Attributes []string `json:"attributes,omitempty" desc:"Attribute names."`
	Consumer   string   `json:"consumer,omitempty" desc:"Who reads the event."`
}

// TicketEnvironment names the environment and test data of a ticket.
type TicketEnvironment struct {
	Name     string `json:"name" desc:"staging, preview, local-compose or a named project environment."`
	TestData string `json:"testData,omitempty" desc:"Test data to use. Synthetic only, never production PII."`
}

// DependenciesRisks lists dependencies, risks and rollback.
type DependenciesRisks struct {
	DependsOn     []string `json:"dependsOn,omitempty" desc:"Planning ids the ticket depends on."`
	VendorsInTest []string `json:"vendorsInTest,omitempty" desc:"Vendors that appear in tests."`
	Risks         string   `json:"risks,omitempty" desc:"Known risks."`
	Rollback      string   `json:"rollback,omitempty" desc:"How to roll the change back."`
}

// Link is a titled reference link.
type Link struct {
	Title string `json:"title" desc:"Link text."`
	URL   string `json:"url" desc:"Link target."`
}

// AcceptanceCriterion is one AC line. Text is the Given/When/Then body without
// the "AC-n (tags):" prefix and Raw keeps the source line verbatim.
type AcceptanceCriterion struct {
	ID     string   `json:"id" pattern:"^AC-\\d+$" desc:"Criterion id, AC-n. Numbers are never reused or renumbered."`
	Number int      `json:"number,omitempty" minimum:"1" desc:"The n of AC-n."`
	Kind   AcKind   `json:"kind" desc:"happy, negative, edge, flag_on, flag_off or nfr."`
	Tags   []string `json:"tags,omitempty" desc:"Lower-case tags such as proposed or declined. The gate ignores proposed and declined criteria."`
	Text   string   `json:"text" minLength:"1" desc:"Given ... when ... then ... body, verbatim."`
	Raw    string   `json:"raw,omitempty" desc:"The full source line the criterion was parsed from."`
}

var acLine = regexp.MustCompile(`(?is)^\s*AC-(\d+)\b((?:\s*\([^)]*\))*)(?:\s*\[\s*(happy|negative|edge|flag_on|flag_off|nfr)\s*\])?(?:\s*[:.]\s*|\s+)(.+?)\s*$`)

// ParseAcceptanceCriterion parses one "AC-n (tag): text" line. Tags in
// parentheses are lower-cased and split on commas, a "[kind]" annotation sets
// Kind (default happy), and the text after the colon is kept verbatim.
func ParseAcceptanceCriterion(line string) (AcceptanceCriterion, error) {
	m := acLine.FindStringSubmatch(line)
	if m == nil {
		return AcceptanceCriterion{}, fmt.Errorf("not an acceptance criterion line: %q", line)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 1 {
		return AcceptanceCriterion{}, fmt.Errorf("invalid acceptance criterion number in %q", line)
	}
	kind := AcKindHappy
	if m[3] != "" {
		kind = AcKind(strings.ToLower(m[3]))
	}
	return AcceptanceCriterion{
		ID:     "AC-" + m[1],
		Number: n,
		Kind:   kind,
		Tags:   parseACTags(m[2]),
		Text:   m[4],
		Raw:    line,
	}, nil
}

// ParseAcceptanceCriteria parses every line of text that starts with "AC-n"
// and ignores the rest. Order is preserved.
func ParseAcceptanceCriteria(text string) []AcceptanceCriterion {
	var out []AcceptanceCriterion
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if ac, err := ParseAcceptanceCriterion(line); err == nil {
			out = append(out, ac)
		}
	}
	return out
}

func parseACTags(group string) []string {
	var tags []string
	for _, part := range strings.FieldsFunc(group, func(r rune) bool { return r == '(' || r == ')' || r == ',' }) {
		if t := strings.ToLower(strings.TrimSpace(part)); t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

// HasTag reports whether the criterion carries tag (case-insensitive).
func (a AcceptanceCriterion) HasTag(tag string) bool {
	for _, t := range a.Tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

// UnmarshalJSON fills Number from ID when the JSON only carries the id.
func (a *AcceptanceCriterion) UnmarshalJSON(data []byte) error {
	type plain AcceptanceCriterion
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	if p.Number == 0 {
		if n, err := strconv.Atoi(strings.TrimPrefix(p.ID, "AC-")); err == nil && n > 0 {
			p.Number = n
		}
	}
	*a = AcceptanceCriterion(p)
	return nil
}
