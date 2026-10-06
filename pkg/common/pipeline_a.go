package common

// IntakeResult is the S00 output: the run was created (or skipped) and the ticket normalized.
type IntakeResult struct {
	RunID         string       `json:"runId" desc:"Run created by intake."`
	TicketRef     string       `json:"ticketRef" desc:"Ticket under test."`
	Source        TicketSource `json:"source" desc:"Where the ticket was read from."`
	Pass          int          `json:"pass" minimum:"1" desc:"Pass number assigned to the run."`
	Mode          RunMode      `json:"mode" desc:"Run mode resolved by intake."`
	PreviousRunID string       `json:"previousRunId,omitempty" desc:"Previous pass of the same ticket."`
	Locked        bool         `json:"locked,omitempty" desc:"True when another run holds the per-ticket lock; the stage is then skipped with reason locked."`
	Reason        string       `json:"reason,omitempty" desc:"Why the stage was skipped or failed."`
}

// MissingField is one failure of the S01 structural gate.
type MissingField struct {
	Field    string `json:"field" desc:"Ticket section that failed, for example why or acceptanceCriteria."`
	Kind     string `json:"kind" enum:"absent,empty,malformed,placeholder" desc:"absent, empty, malformed or placeholder."`
	Expected string `json:"expected,omitempty" desc:"What the template requires."`
	Found    string `json:"found,omitempty" desc:"What the ticket contains."`
	Fix      string `json:"fix,omitempty" desc:"Paste-ready fix the author can apply."`
}

// CompletenessReport is the S01 output.
type CompletenessReport struct {
	Passed   bool           `json:"passed" desc:"True when the ticket passes the completeness gate."`
	Missing  []MissingField `json:"missing,omitempty" desc:"Sections that failed the gate."`
	Warnings []string       `json:"warnings,omitempty" desc:"Non-blocking findings."`
	Score    float64        `json:"score" minimum:"0" maximum:"1" desc:"Completeness score from 0 to 1."`
}

// AcScores holds the five S02 rubric dimensions for one criterion, each 0 to 5.
type AcScores struct {
	Unambiguous int `json:"unambiguous" minimum:"0" maximum:"5" desc:"One reading only."`
	Observable  int `json:"observable" minimum:"0" maximum:"5" desc:"The outcome can be observed."`
	Bounded     int `json:"bounded" minimum:"0" maximum:"5" desc:"Scope is limited."`
	Coverage    int `json:"coverage" minimum:"0" maximum:"5" desc:"Negative and edge cases are covered in the set."`
	Measurable  int `json:"measurable" minimum:"0" maximum:"5" desc:"Numbers carry a unit and a percentile."`
}

// AcVerdict values used by AcAssessmentItem.
const (
	AcVerdictOK      = "ok"
	AcVerdictRewrite = "rewrite"
	AcVerdictSplit   = "split"
)

// AcAssessmentItem is the S02 judgement of one criterion.
type AcAssessmentItem struct {
	ACID    string   `json:"acId" desc:"Criterion id."`
	Scores  AcScores `json:"scores" desc:"Rubric scores."`
	Verdict string   `json:"verdict" enum:"ok,rewrite,split" desc:"ok, rewrite or split."`
	Rewrite string   `json:"rewrite,omitempty" desc:"Proposed replacement in paste-ready AC-n syntax."`
	Reasons []string `json:"reasons,omitempty" desc:"Why the criterion scored as it did."`
}

// ProposedAC is a criterion S02 suggests adding. It is tagged (proposed) when written back.
type ProposedAC struct {
	Kind AcKind `json:"kind" desc:"Kind of the proposed criterion."`
	Text string `json:"text" desc:"Given/When/Then text."`
}

// AcAssessment is the S02 output.
type AcAssessment struct {
	Passed         bool               `json:"passed" desc:"True when every dimension is at least 3 and the mean at least 3.8."`
	Mean           float64            `json:"mean,omitempty" minimum:"0" maximum:"5" desc:"Mean of all dimension scores."`
	PerAC          []AcAssessmentItem `json:"perAc,omitempty" desc:"One entry per criterion."`
	ProposedNewACs []ProposedAC       `json:"proposedNewAcs,omitempty" desc:"Criteria worth adding."`
	SetIssues      []string           `json:"setIssues,omitempty" desc:"Problems with the criteria as a set."`
}
