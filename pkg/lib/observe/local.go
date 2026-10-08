package observe

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const maxCaptured = 100000

// lineMatcher turns a stdout or file query into a predicate: a substring, or a
// regular expression when the query starts with "re:".
func lineMatcher(query string) (func(string) bool, error) {
	if rest, ok := strings.CutPrefix(query, "re:"); ok {
		re, err := regexp.Compile(rest)
		if err != nil {
			return nil, fmt.Errorf("%w: query regex does not compile: %v", ErrRejected, err)
		}
		return re.MatchString, nil
	}
	return func(s string) bool { return strings.Contains(s, query) }, nil
}

// Capture records the output of the sandbox process under test, one LogLine per
// line, stamped with the clock when the line completes. S09 writes the exec
// output into it (it is an io.Writer, safe for concurrent use) and the stdout
// adapter reads from it.
type Capture struct {
	mu      sync.Mutex
	clock   clock.Clock
	lines   []LogLine
	partial bytes.Buffer
}

// NewCapture returns an empty Capture. A nil clock means the wall clock.
func NewCapture(c clock.Clock) *Capture {
	if c == nil {
		c = clock.Real{}
	}
	return &Capture{clock: c}
}

// Write implements io.Writer.
func (c *Capture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.partial.Write(p)
	for {
		i := bytes.IndexByte(c.partial.Bytes(), '\n')
		if i < 0 {
			break
		}
		line := string(c.partial.Next(i + 1))
		c.add(strings.TrimRight(line, "\r\n"))
	}
	return len(p), nil
}

// Flush records an unterminated last line, for when the process has exited.
func (c *Capture) Flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.partial.Len() > 0 {
		c.add(strings.TrimRight(c.partial.String(), "\r\n"))
		c.partial.Reset()
	}
}

func (c *Capture) add(text string) {
	if len(c.lines) >= maxCaptured {
		c.lines = c.lines[len(c.lines)-maxCaptured+1:]
	}
	c.lines = append(c.lines, newLine(text, c.clock.Now()))
}

// Lines returns a copy of the captured lines.
func (c *Capture) Lines() []LogLine {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]LogLine(nil), c.lines...)
}

// Stdout answers log assertions from a Capture.
type Stdout struct{ capture *Capture }

var _ ObservationAdapter = (*Stdout)(nil)

// NewStdout returns the adapter for the stdout source.
func NewStdout(c *Capture) *Stdout { return &Stdout{capture: c} }

// Source implements ObservationAdapter.
func (*Stdout) Source() Source { return SourceStdout }

// Fetch implements ObservationAdapter.
func (s *Stdout) Fetch(ctx context.Context, req Request) (Result, error) {
	match, err := lineMatcher(req.Query)
	if err != nil {
		return Result{}, err
	}
	var res Result
	for _, l := range s.capture.Lines() {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if match(l.Text) {
			res.Lines = append(res.Lines, l)
		}
	}
	return res, nil
}
