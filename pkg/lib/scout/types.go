package scout

import (
	"errors"
	"io/fs"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Mode says why a scan runs.
type Mode string

// Declared Mode values.
const (
	// ModeSetup is the synchronous scan of the setup wizard; it must return within a minute.
	ModeSetup Mode = "setup"
	// ModeOnDemand is a scan requested by a person (bus scout.requested).
	ModeOnDemand Mode = "on_demand"
	// ModeNightly is the scheduled scan; it only proposes.
	ModeNightly Mode = "nightly"
)

// Default time budgets per mode.
const (
	SetupTimeBudget  = 60 * time.Second
	LongTimeBudget   = 10 * time.Minute
	maxEnvKeys       = 200
	maxMakeTargets   = 200
	maxTestRoots     = 25
	maxAreas         = 20
	maxDocCommands   = 12
	maxReadBytes     = 1 << 20
	maxListedFiles   = 10_000
	maxListedFilesFl = 200_000
	maxDepth         = 12
	maxDepthFull     = 32
)

// Errors returned by Scan and the engine.
var (
	// ErrNoRepos is returned when Scan gets no repository.
	ErrNoRepos = errors.New("scout: no repositories to scan")
	// ErrInvalidRepo is returned for a repository without a file system.
	ErrInvalidRepo = errors.New("scout: repository has no file system")
	// ErrNightlyDisabled is returned when a nightly run is asked for but scout.nightly is off.
	ErrNightlyDisabled = errors.New("scout: nightly scouting is not enabled for the project")
)

// Repo is one repository to scan. FS is read-only by construction: the scanner
// only calls fs.ReadDir and fs.ReadFile on it.
type Repo struct {
	// Name is the repository name, used as a path prefix when several repos are scanned.
	Name string
	// SCM is the source-control kind; empty means local_fs.
	SCM common.ScmKind
	// FS is the repository tree: os.DirFS over a cache or a read-only sandbox
	// mount, or ScmFS over a connector.
	FS fs.FS
	// Remotes are the git remote URLs, to propose the SCM connector.
	Remotes []string
	// CommitSubjects are recent commit subjects, to find the ticket key prefix.
	CommitSubjects []string
}

// Existing is what the project already has; the scan marks proposals against it.
type Existing struct {
	// Memory holds the active and proposed MEMORY entries.
	Memory []common.MemoryEntry
	// Areas, Environments, Connectors, Skills and TestCommands hold the current names or commands.
	Areas        []string
	Environments []string
	Connectors   []string
	Skills       []string
	TestCommands []string
}

// Options tunes Scan.
type Options struct {
	// Mode sets the default time budget; empty means on_demand.
	Mode Mode
	// Full lifts the file-count and depth limits. The time budget still applies.
	Full bool
	// TimeBudget bounds the scan; zero takes the mode default.
	TimeBudget time.Duration
	// Existing is the project state the proposals are diffed against.
	Existing Existing
	// Clock is the time source; nil means the real clock.
	Clock clock.Clock
	// Tables replaces the embedded detection tables.
	Tables *Tables
}

// DiffState says how a proposal relates to what the project already has.
type DiffState string

// Declared DiffState values.
const (
	// DiffNew is a fact the project does not have.
	DiffNew DiffState = "new"
	// DiffUnchanged is a fact the project already has; it is not proposed again.
	DiffUnchanged DiffState = "unchanged"
	// DiffConflict is a fact that differs from the project's single value.
	DiffConflict DiffState = "conflict"
)

// DiffEntry is one proposal compared with the project's current state.
type DiffEntry struct {
	Kind     string    `json:"kind"`
	Section  string    `json:"section,omitempty"`
	Key      string    `json:"key"`
	State    DiffState `json:"state"`
	Proposed string    `json:"proposed"`
	// Current is the project's own text for a conflict.
	Current string `json:"current,omitempty"`
}

// Service is one deployable unit found in a repository.
type Service struct {
	Name       string   `json:"name"`
	Repo       string   `json:"repo,omitempty"`
	Path       string   `json:"path"`
	Kinds      []string `json:"kinds"`
	Languages  []string `json:"languages,omitempty"`
	Frameworks []string `json:"frameworks,omitempty"`
	Ports      []string `json:"ports,omitempty"`
}

// ComposeService is one service of a compose file.
type ComposeService struct {
	Name         string   `json:"name"`
	File         string   `json:"file"`
	Image        string   `json:"image,omitempty"`
	Ports        []string `json:"ports,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

// TestRoot is a directory that holds tests and the frameworks that run them.
type TestRoot struct {
	Path       string   `json:"path"`
	Frameworks []string `json:"frameworks"`
}

// CommandStep is a command found in a CI file or a document.
type CommandStep struct {
	File    string `json:"file"`
	Heading string `json:"heading,omitempty"`
	Role    string `json:"role,omitempty"`
	Command string `json:"command"`
}

// Report is the scout result. It embeds the persisted ScoutReport
// (schemas/scout-report.json allows extra properties) and adds the detail the
// console and the proposals need.
type Report struct {
	common.ScoutReport
	Mode         Mode   `json:"mode,omitempty"`
	Truncated    bool   `json:"truncated"`
	TruncatedWhy string `json:"truncatedReason,omitempty"`
	FilesListed  int    `json:"filesListed"`

	Services        []Service         `json:"services,omitempty"`
	ComposeServices []ComposeService  `json:"composeServices,omitempty"`
	TestRootDetails []TestRoot        `json:"testRootDetails,omitempty"`
	CITestSteps     []CommandStep     `json:"ciTestSteps,omitempty"`
	DocCommands     []CommandStep     `json:"docCommands,omitempty"`
	Docs            []string          `json:"docs,omitempty"`
	EnvKeys         []string          `json:"envKeys,omitempty"`
	Signals         []string          `json:"signals,omitempty"`
	SkillReasons    map[string]string `json:"skillReasons,omitempty"`
	Diff            []DiffEntry       `json:"diff,omitempty"`
}
