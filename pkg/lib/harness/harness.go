package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Harness is ports.Harness: it runs a coding agent in a session and returns the
// RESULT.json the agent wrote.
type Harness = ports.Harness

// Kinds of harness, as named in QA_HARNESS.
const (
	KindOpenCodeLocal = "opencode-local"
	KindCursorCLI     = "cursor-cli"
	KindClaudeCodeCLI = "claude-code-cli"
	KindForge         = "forge"
	KindFake          = "fake"
)

const (
	// TaskDir is the workspace folder that holds the read-only task bundle.
	TaskDir = ".qa-task"
	// ResultPath is where the agent writes its RESULT.json.
	ResultPath = "RESULT.json"
	// ModelName is the logical model every authoring call uses.
	ModelName = "qa-author"
)

// Errors a harness returns.
var (
	// ErrNoResult means the agent finished without writing RESULT.json.
	ErrNoResult = errors.New("harness: the agent wrote no RESULT.json")
	// ErrBadResult means RESULT.json exists but is not a valid result.
	ErrBadResult = errors.New("harness: RESULT.json is not valid")
	// ErrHarnessFailed means the agent process ended with a non-zero exit code.
	ErrHarnessFailed = errors.New("harness: the agent exited with an error")
)

// Usage is what one harness run spent.
type Usage struct {
	TokensIn      int   `json:"tokensIn"`
	TokensOut     int   `json:"tokensOut"`
	CostUsdMicros int64 `json:"costUsdMicros"`
	WallMs        int64 `json:"wallMs"`
}

// Meter collects the usage a harness reports during Run.
type Meter struct {
	mu sync.Mutex
	u  Usage
}

// Usage returns the total reported so far.
func (m *Meter) Usage() Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.u
}

type meterKey struct{}

// WithMeter returns a context whose harness runs report usage to the returned
// Meter. The caller reads the Meter after Run, also when Run fails.
func WithMeter(ctx context.Context) (context.Context, *Meter) {
	m := &Meter{}
	return context.WithValue(ctx, meterKey{}, m), m
}

// Report adds u to the Meter in ctx. Without a Meter it does nothing.
func Report(ctx context.Context, u Usage) {
	m, _ := ctx.Value(meterKey{}).(*Meter)
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.u.TokensIn += u.TokensIn
	m.u.TokensOut += u.TokensOut
	m.u.CostUsdMicros += u.CostUsdMicros
	m.u.WallMs += u.WallMs
}

// DeniedWritesError is returned by a harness whose writes the policy refused at
// the tool boundary. It matches ports.ErrPolicyDenied.
type DeniedWritesError struct {
	Paths []string
}

// Error implements error.
func (e *DeniedWritesError) Error() string {
	return fmt.Sprintf("harness: %d write(s) denied by policy: %s", len(e.Paths), strings.Join(e.Paths, ", "))
}

// Is makes errors.Is(err, ports.ErrPolicyDenied) true.
func (e *DeniedWritesError) Is(target error) bool { return target == ports.ErrPolicyDenied }

// ParseResult decodes and validates the content of a RESULT.json. Paths are
// cleaned; an absolute path or one that leaves the workspace is invalid.
func ParseResult(data []byte) (common.HarnessResult, error) {
	var r common.HarnessResult
	if err := json.Unmarshal(data, &r); err != nil {
		return common.HarnessResult{}, fmt.Errorf("%w: %v", ErrBadResult, err)
	}
	if strings.TrimSpace(r.Summary) == "" {
		return common.HarnessResult{}, fmt.Errorf("%w: summary is required", ErrBadResult)
	}
	for _, list := range []*[]string{&r.FilesChanged, &r.TestsAdded, &r.TestsAmended} {
		for i, p := range *list {
			c, err := cleanRel(p)
			if err != nil {
				return common.HarnessResult{}, fmt.Errorf("%w: %v", ErrBadResult, err)
			}
			(*list)[i] = c
		}
	}
	return r, nil
}

func cleanRel(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	c := path.Clean(p)
	switch {
	case p == "":
		return "", errors.New("empty path")
	case path.IsAbs(c) || c == ".." || strings.HasPrefix(c, "../"):
		return "", fmt.Errorf("path %q leaves the workspace", p)
	}
	return c, nil
}

// ReadResult reads RESULT.json from the session and parses it. A missing file
// is ErrNoResult.
func ReadResult(ctx context.Context, session ports.Session) (common.HarnessResult, error) {
	data, err := session.ReadFile(ctx, ResultPath)
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return common.HarnessResult{}, ErrNoResult
		}
		return common.HarnessResult{}, fmt.Errorf("harness: read %s: %w", ResultPath, err)
	}
	return ParseResult(data)
}

// StageBundle writes the task bundle into the session, in path order, so the
// agent can read it. The bundle is documentation for the agent, not product
// code: callers drop TaskDir from the diff.
func StageBundle(ctx context.Context, session ports.Session, task common.HarnessTask) error {
	paths := sortedKeys(task.Files)
	for _, p := range paths {
		if err := session.WriteFile(ctx, p, []byte(task.Files[p])); err != nil {
			return fmt.Errorf("harness: stage %s: %w", p, err)
		}
	}
	return nil
}
