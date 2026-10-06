package common

import "encoding/json"

// The types in this file are the request and result structs of the ports in
// pkg/lib/ports. They carry no behaviour. None of them is stored in a JSONB
// column, so none has a JSON Schema under schemas/.

// RawIssue is a tracker issue as the adapter read it, before the one ticket
// parser normalizes it.
type RawIssue struct {
	Key         string          `json:"key"`
	Summary     string          `json:"summary"`
	Description string          `json:"description"`
	Status      string          `json:"status,omitempty"`
	Labels      []string        `json:"labels,omitempty"`
	Fields      map[string]any  `json:"fields,omitempty"`
	Raw         json.RawMessage `json:"raw,omitempty"`
}

// IssueComment is one tracker comment. Marker is the hidden idempotency marker
// the adapter wrote with UpsertComment; it is empty on comments written by people.
type IssueComment struct {
	ID        string     `json:"id"`
	Author    string     `json:"author,omitempty"`
	Body      string     `json:"body"`
	Marker    string     `json:"marker,omitempty"`
	CreatedAt *Timestamp `json:"createdAt,omitempty"`
}

// ConnectorProbe is the result of an authentication plus minimal read check.
type ConnectorProbe struct {
	OK        bool   `json:"ok"`
	Detail    string `json:"detail,omitempty"`
	LatencyMs int64  `json:"latencyMs,omitempty"`
}

// RepoFile is one entry of a repository listing.
type RepoFile struct {
	Path  string `json:"path"`
	Size  int64  `json:"size,omitempty"`
	IsDir bool   `json:"isDir,omitempty"`
}

// BlameLine attributes one line of a file to a commit.
type BlameLine struct {
	Line   int    `json:"line"`
	Author string `json:"author"`
	Commit string `json:"commit"`
}

// ChangedFile is one path of a diff. Status is added, modified, deleted or
// renamed; OldPath is set only for a rename.
type ChangedFile struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
	Status  string `json:"status"`
}

// DiffResult is a unified patch plus the rename-aware list of paths it touches.
type DiffResult struct {
	Patch string        `json:"patch,omitempty"`
	Files []ChangedFile `json:"files,omitempty"`
}

// PullRequest is a pull request on the SCM.
type PullRequest struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Head    string `json:"head"`
	Base    string `json:"base"`
	HeadSHA string `json:"headSha,omitempty"`
	URL     string `json:"url,omitempty"`
	State   string `json:"state,omitempty"`
}

// ScmEvent is a verified webhook delivery. Kind is pr_opened, pr_updated, push or comment.
type ScmEvent struct {
	Kind  string `json:"kind"`
	Repo  string `json:"repo,omitempty"`
	PRID  string `json:"prId,omitempty"`
	Ref   string `json:"ref,omitempty"`
	SHA   string `json:"sha,omitempty"`
	Actor string `json:"actor,omitempty"`
}

// SandboxMount mounts a host path into a sandbox.
type SandboxMount struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// SandboxSpec describes the isolated workspace a session runs in. Env never
// carries secrets: adapters inject them as 0600 files and unset them after use.
type SandboxSpec struct {
	Image       string            `json:"image,omitempty"`
	RepoURL     string            `json:"repoUrl,omitempty"`
	Ref         string            `json:"ref,omitempty"`
	Mounts      []SandboxMount    `json:"mounts,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	CPUMilli    int               `json:"cpuMilli,omitempty"`
	MemMiB      int               `json:"memMiB,omitempty"`
	TimeoutMin  int               `json:"timeoutMin,omitempty"`
	EgressAllow []string          `json:"egressAllow,omitempty"`
	WriteScope  WriteScope        `json:"writeScope"`
	ReadOnly    bool              `json:"readOnly,omitempty"`
}

// ExecOptions tunes one command run in a sandbox session.
type ExecOptions struct {
	Cwd        string            `json:"cwd,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	TimeoutSec int               `json:"timeoutSec,omitempty"`
}

// ExecOutput is what a command printed and how it ended.
type ExecOutput struct {
	ExitCode   int    `json:"exitCode"`
	Stdout     string `json:"stdout,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
}

// SandboxArtifact is a file collected from a session workspace.
type SandboxArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
	Data   []byte `json:"-"`
}

// PolicyRun names the run an evaluation belongs to.
type PolicyRun struct {
	ProjectID string   `json:"projectId,omitempty"`
	TicketRef string   `json:"ticketRef,omitempty"`
	Stage     StageID  `json:"stage,omitempty"`
	SkillKeys []string `json:"skillKeys,omitempty"`
}

// PolicyInput is one question for the policy engine. Kind is write, exec,
// network or delete.
type PolicyInput struct {
	Kind     string    `json:"kind"`
	Path     string    `json:"path,omitempty"`
	RealPath string    `json:"realpath,omitempty"`
	Command  string    `json:"command,omitempty"`
	Argv     []string  `json:"argv,omitempty"`
	Host     string    `json:"host,omitempty"`
	Run      PolicyRun `json:"run"`
}

// PolicyDecision is the engine's answer. Reasons explain a denial.
type PolicyDecision struct {
	Allow   bool     `json:"allow"`
	Reasons []string `json:"reasons,omitempty"`
}

// ObjectInfo describes a stored object.
type ObjectInfo struct {
	Key         string `json:"key"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
}

// ObjectPage is one page of a prefix listing; NextCursor is empty on the last page.
type ObjectPage struct {
	Items      []ObjectInfo `json:"items"`
	NextCursor string       `json:"nextCursor,omitempty"`
}

// ModelMessage is one turn of a model conversation. Role is user or assistant.
type ModelMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ModelRequest asks a logical model for a completion. Logical is a route name
// such as qa-planner, never a vendor model id. JSONSchema, when set, asks for
// structured output.
type ModelRequest struct {
	Logical     string         `json:"logical"`
	System      string         `json:"system,omitempty"`
	Messages    []ModelMessage `json:"messages"`
	JSONSchema  *string        `json:"jsonSchema,omitempty"`
	MaxTokens   int            `json:"maxTokens,omitempty"`
	Temperature float64        `json:"temperature,omitempty"`
	RunID       string         `json:"runId,omitempty"`
	Stage       StageID        `json:"stage,omitempty"`
}

// ModelResponse is a completion with its cost.
type ModelResponse struct {
	Text          string          `json:"text,omitempty"`
	JSON          json.RawMessage `json:"json,omitempty"`
	TokensIn      int             `json:"tokensIn"`
	TokensOut     int             `json:"tokensOut"`
	CostUsdMicros int64           `json:"costUsdMicros"`
	Model         string          `json:"model,omitempty"`
	Provider      string          `json:"provider,omitempty"`
	LatencyMs     int64           `json:"latencyMs,omitempty"`
}

// ConfigSources maps a dotted config key to the layer that supplied its value
// (flag, env, server, db, repo or default).
type ConfigSources map[string]string

// SelectionFacts is what the strategy selector knows about a case: a signal
// strength per skill key, higher is stronger.
type SelectionFacts struct {
	ProjectID string             `json:"projectId,omitempty"`
	Signals   map[string]float64 `json:"signals,omitempty"`
}

// StepChange is one difference between two revisions of a test step set.
// Change is added, removed or changed.
type StepChange struct {
	StepID string `json:"stepId"`
	Change string `json:"change"`
}

// StepsDiff lists what changed between two step-set revisions.
type StepsDiff struct {
	Changes []StepChange `json:"changes,omitempty"`
}

// ApprovalRequest opens an approval. Payload is the subject-specific detail.
type ApprovalRequest struct {
	ProjectID   string          `json:"projectId"`
	RunID       string          `json:"runId,omitempty"`
	Kind        ApprovalKind    `json:"kind"`
	Subject     string          `json:"subject"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	RequestedBy string          `json:"requestedBy,omitempty"`
}

// ApprovalDecision is an approver's answer to an approval.
type ApprovalDecision struct {
	Approve bool   `json:"approve"`
	Actor   string `json:"actor"`
	Reason  string `json:"reason,omitempty"`
}

// HarnessTask is the work handed to an authoring harness inside a session.
type HarnessTask struct {
	TicketMarkdown string            `json:"ticketMarkdown"`
	Instructions   string            `json:"instructions,omitempty"`
	AllowedPaths   []string          `json:"allowedPaths,omitempty"`
	SkillKeys      []string          `json:"skillKeys,omitempty"`
	Files          map[string]string `json:"files,omitempty"`
}

// HarnessResult is the RESULT.json a harness writes.
type HarnessResult struct {
	Summary       string   `json:"summary"`
	FilesChanged  []string `json:"filesChanged,omitempty"`
	TestsAdded    []string `json:"testsAdded,omitempty"`
	TestsAmended  []string `json:"testsAmended,omitempty"`
	OpenQuestions []string `json:"openQuestions,omitempty"`
}

// IntegrityOptions carries the rules an integrity check applies.
type IntegrityOptions struct {
	WriteScope WriteScope `json:"writeScope"`
	// OnlyTests, when set, restricts changes to the named tests (test_fix mode).
	OnlyTests []string `json:"onlyTests,omitempty"`
}

// IntegrityReport is the outcome of an integrity check; Passed is false when
// any check failed.
type IntegrityReport struct {
	Passed bool             `json:"passed"`
	Checks []IntegrityCheck `json:"checks"`
}

// ObserveAssertion is one thing to look for in logs, traces or metrics.
type ObserveAssertion struct {
	CaseID string `json:"caseId,omitempty"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Query  string `json:"query"`
}

// GeneratedDataset is a dataset header plus its rows, keyed by table name.
type GeneratedDataset struct {
	Dataset Dataset                     `json:"dataset"`
	Rows    map[string][]map[string]any `json:"rows"`
}

// RunBundle is the content every rendering (Jira comment, PR comment, console,
// report) is produced from.
type RunBundle struct {
	Index   Bundle        `json:"index"`
	Ticket  *Ticket       `json:"ticket,omitempty"`
	Stages  []StageResult `json:"stages,omitempty"`
	Verdict *Verdict      `json:"verdict,omitempty"`
}

// BundleEvent is one line of the bundle event log.
type BundleEvent struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data,omitempty"`
	At   *Timestamp     `json:"at,omitempty"`
}

// CodeSymbol is a named symbol in the code index. Kind is function, type,
// method, route or similar.
type CodeSymbol struct {
	Name string `json:"name"`
	Kind string `json:"kind,omitempty"`
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

// SynthRequest asks a text-to-speech adapter for one utterance.
type SynthRequest struct {
	Text       string `json:"text"`
	Language   string `json:"language"`
	Voice      string `json:"voice,omitempty"`
	SampleRate int    `json:"sampleRate,omitempty"`
}

// AudioClip is encoded audio. Format is wav-pcm16 for everything the mixer reads.
type AudioClip struct {
	Format     string `json:"format"`
	SampleRate int    `json:"sampleRate"`
	Channels   int    `json:"channels"`
	DurationMs int64  `json:"durationMs"`
	Data       []byte `json:"-"`
}

// WavMeta is the metadata of the authored WAV a twoway template points at.
type WavMeta struct {
	Filename  string  `json:"filename"`
	LengthSec float64 `json:"lengthSec"`
	Packets   int     `json:"packets"`
}

// ArtifactSource is one entry of the twoway artifact registry: a source such
// as TRANSCRIPT and the paths an expectation may address inside it.
type ArtifactSource struct {
	Name           string   `json:"name"`
	WellKnownPaths []string `json:"wellKnownPaths,omitempty"`
}

// LintReport is the linter's verdict on a compiled template. Unexpressible
// lists expectations no registered source can carry.
type LintReport struct {
	Errors        []string `json:"errors,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
	Unexpressible []string `json:"unexpressible,omitempty"`
}

// TwowayRunSpec tells the driver what to run for one route.
type TwowayRunSpec struct {
	Route       string `json:"route"`
	WavKey      string `json:"wavKey"`
	TemplateKey string `json:"templateKey"`
	Bucket      string `json:"bucket,omitempty"`
	OutPrefix   string `json:"outPrefix,omitempty"`
	TimeoutSec  int    `json:"timeoutSec,omitempty"`
}

// TwowayRunResult is what one twoway call produced. Artifacts maps a source
// name to its object key; Missing lists required sources that never arrived.
type TwowayRunResult struct {
	TransactionID      string            `json:"transactionId,omitempty"`
	ServerCID          string            `json:"serverCid,omitempty"`
	ClientCID          string            `json:"clientCid,omitempty"`
	NativeResults      []TestResult      `json:"nativeResults,omitempty"`
	Artifacts          map[string]string `json:"artifacts,omitempty"`
	Missing            []string          `json:"missing,omitempty"`
	ClassificationHint string            `json:"classificationHint,omitempty"`
}

// VoiceAssertions is the agent-side assessment of a voice call.
type VoiceAssertions struct {
	WER     float64      `json:"wer"`
	Passed  bool         `json:"passed"`
	Results []TestResult `json:"results,omitempty"`
}
