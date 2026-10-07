package brief

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// ReasonOutsideWriteScope is the reason code of the error logged when the
// researcher tries to write: the read-only session has an empty write scope.
const ReasonOutsideWriteScope = "outside_write_scope"

// Why a loop stopped before the researcher returned its brief.
const (
	StopTokens    = "token budget"
	StopTime      = "time budget"
	StopToolCalls = "tool-call cap"
)

const maxBadActions = 3

// ErrTooManyBadActions means the researcher answered with invalid actions
// several times in a row.
var ErrTooManyBadActions = errors.New("brief: researcher keeps answering with invalid actions")

// Worker runs the research loop for one task.
type Worker struct {
	Researcher Researcher
	Tools      *Toolbox
	Limits     Limits
	// Clock times the loop; nil means the wall clock.
	Clock  clock.Clock
	Logger zerolog.Logger
}

// Result is what a loop produced.
type Result struct {
	Brief Brief
	// Usage is the sum of every researcher call, the final one included.
	Usage     Usage
	ToolCalls int
	Wall      time.Duration
	// StoppedBy is empty when the researcher finished, else why the loop stopped.
	StoppedBy string
	Denials   []Denial
}

// Run drives the researcher until it returns a brief or a budget runs out. The
// token budget stops the loop before a call that, going by the previous one,
// would cross it, so the spend stays within MaxTokens plus the final call. A
// stopped loop asks the researcher once more for a partial brief and marks it
// truncated. Run never lets a write through: the toolbox forwards it to the
// read-only session, and every denial is logged and noted in the brief.
func (w *Worker) Run(ctx context.Context, task Task) (Result, error) {
	if w.Researcher == nil || w.Tools == nil {
		return Result{}, errors.New("brief: a researcher and a toolbox are required")
	}
	lim := w.Limits.withDefaults()
	clk := w.Clock
	if clk == nil {
		clk = clock.Real{}
	}
	task.Limits, task.Tools = lim, Specs()
	start := clk.Now()
	loopCtx, cancel := context.WithTimeout(ctx, lim.Wall())
	defer cancel()

	var (
		res      Result
		history  []Observation
		final    *Brief
		bad      int
		last     int
		stopped  string
		finished bool
	)
	turn := func() Turn {
		return Turn{Task: task, History: history,
			TokensLeft: max(lim.MaxTokens-res.Usage.Total(), 0), ToolCallsLeft: max(lim.MaxToolCalls-res.ToolCalls, 0)}
	}
	for !finished {
		switch {
		case res.Usage.Total()+last > lim.MaxTokens:
			stopped = StopTokens
		case !clk.Now().Before(start.Add(lim.Wall())):
			stopped = StopTime
		case res.ToolCalls >= lim.MaxToolCalls:
			stopped = StopToolCalls
		}
		if stopped != "" {
			break
		}
		step, use, err := w.Researcher.Next(loopCtx, turn())
		res.Usage = addUsage(res.Usage, use)
		last = use.Total()
		switch {
		case errors.Is(err, ErrBadAction):
			if bad++; bad >= maxBadActions {
				return res, ErrTooManyBadActions
			}
			history = append(history, Observation{Call: ToolCall{Name: "invalid_action"}, Error: "answer a tool call or a final brief as the JSON action described"})
			continue
		case err != nil && loopCtx.Err() != nil && ctx.Err() == nil:
			stopped = StopTime
			continue
		case err != nil:
			return res, fmt.Errorf("brief: researcher: %w", err)
		}
		switch {
		case step.Final != nil:
			b := *step.Final
			b.Normalize()
			if verr := b.Validate(); verr != nil {
				if bad++; bad >= maxBadActions {
					return res, fmt.Errorf("%w: the last brief was invalid: %v", ErrTooManyBadActions, verr)
				}
				history = append(history, Observation{Call: ToolCall{Name: "final"}, Error: verr.Error()})
				continue
			}
			final, finished = &b, true
		case step.Call != nil:
			bad = 0
			res.ToolCalls++
			r, err := w.Tools.Call(loopCtx, *step.Call)
			if err != nil {
				if loopCtx.Err() != nil && ctx.Err() == nil {
					stopped = StopTime
					continue
				}
				return res, err
			}
			if r.Denied != nil {
				res.Denials = append(res.Denials, *r.Denied)
				w.Logger.Error().Str("reason", ReasonOutsideWriteScope).Str("tool", r.Denied.Tool).
					Str("path", r.Denied.Path).Str("run_id", task.RunID).Msg("brief write denied")
			}
			history = append(history, Observation{Call: *step.Call, Output: r.Output, Error: r.Err})
		default:
			return res, fmt.Errorf("%w: empty step", ErrBadAction)
		}
	}

	if final == nil {
		res.StoppedBy = stopped
		final = w.partial(ctx, turn(), &res)
	}
	res.Wall = clk.Now().Sub(start)
	w.seal(final, task, &res)
	res.Brief = *final
	return res, nil
}

// partial asks for the brief of a stopped loop. When the researcher cannot
// answer, the brief is empty apart from what it could not establish.
func (w *Worker) partial(ctx context.Context, t Turn, res *Result) *Brief {
	b, use, err := w.Researcher.Finalize(ctx, t)
	res.Usage = addUsage(res.Usage, use)
	if err == nil {
		b.Normalize()
		if err = b.Validate(); err == nil {
			return &b
		}
	}
	w.Logger.Warn().Err(err).Str("stopped_by", res.StoppedBy).Msg("partial brief unavailable")
	return &Brief{}
}

// seal sets what only the worker may set: the budget flags, the denial note,
// the spend, the memory-sourced commands and the run guard.
func (w *Worker) seal(b *Brief, task Task, res *Result) {
	b.Truncated = res.StoppedBy != ""
	b.IntegrityNote = integrityNote(res.Denials)
	b.Tokens, b.WallMs = res.Usage.Total(), res.Wall.Milliseconds()
	if b.Truncated {
		b.Unknowns = append(b.Unknowns, fmt.Sprintf("the brief is partial: the %s was reached", res.StoppedBy))
	}
	memory := append(memoryBodies(task.Memory), w.Tools.MemoryBodies()...)
	for _, k := range HowToKeys {
		if b.HowTo.Sources[k] != SourceMemory {
			continue
		}
		if !inMemory(b.HowTo.Command(k), memory) {
			b.HowTo.Sources[k] = SourceDiscovered
		}
	}
	guardRun(b, task.Ticket)
	b.Normalize()
}

func memoryBodies(entries []common.MemoryEntry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Body)
	}
	return out
}

func inMemory(cmd string, bodies []string) bool {
	cmd = strings.TrimSpace(cmd)
	for _, b := range bodies {
		if cmd != "" && strings.Contains(b, cmd) {
			return true
		}
	}
	return false
}

// guardRun makes sure a brief that cannot say how to run the system, for a
// ticket with criteria, asks about it: the criteria are checked against the
// running system. The researcher's own blocking question wins.
func guardRun(b *Brief, t common.Ticket) {
	if strings.TrimSpace(b.HowTo.Run) != "" || len(t.AcceptanceCriteria) == 0 || len(b.BlockingQuestions()) > 0 {
		return
	}
	q := Question{
		Text: "How is the system under test started so its acceptance criteria can be run against it?",
		Why:  "The brief found no run command in MEMORY or in the repository, and the criteria are verified against the running system.",
	}
	for _, ac := range t.AcceptanceCriteria {
		q.Blocks = append(q.Blocks, ac.ID)
	}
	b.UnknownQuestions = append(b.UnknownQuestions, q)
}

func integrityNote(denied []Denial) string {
	if len(denied) == 0 {
		return ""
	}
	var paths []string
	for i, d := range denied {
		if i == 5 {
			paths = append(paths, fmt.Sprintf("and %d more", len(denied)-i))
			break
		}
		paths = append(paths, d.Path)
	}
	return fmt.Sprintf("the researcher tried %d write(s) in a read-only session and the sandbox denied them: %s", len(denied), strings.Join(paths, ", "))
}

func addUsage(a, b Usage) Usage {
	return Usage{TokensIn: a.TokensIn + b.TokensIn, TokensOut: a.TokensOut + b.TokensOut, CostUSDMicros: a.CostUSDMicros + b.CostUSDMicros}
}
