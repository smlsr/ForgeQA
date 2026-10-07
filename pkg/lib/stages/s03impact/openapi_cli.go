package s03impact

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/code"
)

// OasdiffCLI classifies spec changes with the oasdiff binary pinned in
// versions.yaml (qa-worker tools). Breaking is oasdiff's error level, plus any
// removed response property, which oasdiff reports as a warning when the
// property was optional.
type OasdiffCLI struct {
	// Bin is the binary name or path. Empty means "oasdiff".
	Bin    string
	Runner code.Runner
}

// Name implements APIDiffer.
func (OasdiffCLI) Name() string { return "oasdiff" }

func (o OasdiffCLI) bin() string {
	if o.Bin == "" {
		return "oasdiff"
	}
	return o.Bin
}

func (o OasdiffCLI) runner() code.Runner {
	if o.Runner == nil {
		return code.ExecRunner{}
	}
	return o.Runner
}

// Available reports whether the binary runs.
func (o OasdiffCLI) Available(ctx context.Context) bool {
	_, exit, err := o.runner().Run(ctx, "", []string{o.bin(), "--version"})
	return err == nil && exit == 0
}

type oasEntry struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Level     int    `json:"level"`
	Operation string `json:"operation"`
	Path      string `json:"path"`
}

// Diff implements APIDiffer.
func (o OasdiffCLI) Diff(ctx context.Context, base, head []byte) ([]OpChange, error) {
	dir, err := os.MkdirTemp("", "s03-oasdiff-")
	if err != nil {
		return nil, fmt.Errorf("s03impact: oasdiff temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	bp, hp := filepath.Join(dir, "base"), filepath.Join(dir, "head")
	if err := os.WriteFile(bp, base, 0o600); err != nil {
		return nil, fmt.Errorf("s03impact: write base spec: %w", err)
	}
	if err := os.WriteFile(hp, head, 0o600); err != nil {
		return nil, fmt.Errorf("s03impact: write head spec: %w", err)
	}
	out, exit, err := o.runner().Run(ctx, dir, []string{o.bin(), "changelog", bp, hp, "--format", "json"})
	if err != nil {
		return nil, fmt.Errorf("s03impact: oasdiff: %w", err)
	}
	if exit != 0 {
		return nil, fmt.Errorf("s03impact: oasdiff exited %d: %s", exit, strings.TrimSpace(string(out)))
	}
	var entries []oasEntry
	if len(strings.TrimSpace(string(out))) > 0 {
		if err := json.Unmarshal(out, &entries); err != nil {
			return nil, fmt.Errorf("s03impact: decode oasdiff output: %w", err)
		}
	}
	changes := classifyOasdiff(entries)

	// The changelog only lists changes oasdiff has a check for; an edited
	// summary or description appears in the plain diff, so add those as changed.
	dout, dexit, derr := o.runner().Run(ctx, dir, []string{o.bin(), "diff", bp, hp, "--format", "json"})
	if derr == nil && dexit == 0 {
		changes = addDiffedOperations(changes, dout)
	}
	return changes, nil
}

type oasDiff struct {
	Paths struct {
		Modified map[string]struct {
			Operations struct {
				Modified map[string]json.RawMessage `json:"modified"`
			} `json:"operations"`
		} `json:"modified"`
	} `json:"paths"`
}

func addDiffedOperations(changes []OpChange, raw []byte) []OpChange {
	var d oasDiff
	if json.Unmarshal(raw, &d) != nil {
		return changes
	}
	have := map[string]bool{}
	for _, c := range changes {
		have[c.Method+" "+c.Path] = true
	}
	for p, m := range d.Paths.Modified {
		for method := range m.Operations.Modified {
			if k := strings.ToUpper(method) + " " + p; !have[k] {
				have[k] = true
				changes = append(changes, OpChange{Method: strings.ToUpper(method), Path: p, Change: ChangeChanged})
			}
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].Path != changes[j].Path {
			return changes[i].Path < changes[j].Path
		}
		return changes[i].Method < changes[j].Method
	})
	return changes
}

func classifyOasdiff(entries []oasEntry) []OpChange {
	by := map[string]*OpChange{}
	for _, e := range entries {
		if e.Operation == "" || e.Path == "" {
			continue
		}
		key := e.Operation + " " + e.Path
		c, ok := by[key]
		if !ok {
			c = &OpChange{Method: strings.ToUpper(e.Operation), Path: e.Path, Change: ChangeChanged}
			by[key] = c
		}
		switch {
		case e.ID == "endpoint-added":
			c.Change = ChangeAdded
		case e.ID == "endpoint-removed" || strings.HasPrefix(e.ID, "api-path-removed") || strings.HasPrefix(e.ID, "api-removed"):
			c.Change = ChangeRemoved
			c.Reasons = append(c.Reasons, e.Text)
		case c.Change == ChangeAdded || c.Change == ChangeRemoved:
		case e.Level >= 3 || (strings.HasPrefix(e.ID, "response-") && strings.HasSuffix(e.ID, "-removed")):
			c.Change = ChangeBreaking
			c.Reasons = append(c.Reasons, e.Text)
		}
	}
	out := make([]OpChange, 0, len(by))
	for _, c := range by {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	return out
}
