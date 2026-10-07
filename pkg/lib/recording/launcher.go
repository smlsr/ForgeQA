package recording

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// Cmd is a long-running process.
type Cmd struct {
	Argv []string
	Env  []string
	// Quit is written to the process's stdin first when Stop is called (ffmpeg
	// ends cleanly on "q"). Empty means Stop starts with SIGINT.
	Quit string
}

// Proc is a started process.
type Proc interface {
	// Exited reports, without blocking, whether the process has ended.
	Exited() bool
	// Stop asks the process to finish cleanly, waits for it and returns what
	// it printed on stderr. Calling it again returns the same result.
	Stop(ctx context.Context) (stderr string, err error)
}

// Launcher starts the processes of a desktop capture: Xvfb and ffmpeg.
type Launcher interface {
	Start(ctx context.Context, c Cmd) (Proc, error)
}

// ExecLauncher starts processes on this machine with os/exec. Stop writes
// Cmd.Quit to stdin, which makes ffmpeg write the end of the file, then sends
// SIGINT, then kills the process; each step waits Grace.
type ExecLauncher struct {
	// Grace is how long Stop waits after each step. Zero means 10 seconds.
	Grace time.Duration
}

var _ Launcher = ExecLauncher{}

type limited struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

const maxStderr = 8 << 10

func (l *limited) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if room := maxStderr - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (l *limited) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

type execProc struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr *limited
	done   chan struct{}
	grace  time.Duration
	quit   string
	killed bool

	once    sync.Once
	waitErr error
	stopErr error
}

// Start implements Launcher.
func (l ExecLauncher) Start(_ context.Context, c Cmd) (Proc, error) {
	if len(c.Argv) == 0 {
		return nil, fmt.Errorf("recording: empty command")
	}
	// The process outlives the Start call's context: it ends through Stop.
	cmd := exec.Command(c.Argv[0], c.Argv[1:]...)
	cmd.Env = append(os.Environ(), c.Env...)
	stderr := &limited{}
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("recording: start %s: %w", c.Argv[0], err)
	}
	grace := l.Grace
	if grace <= 0 {
		grace = 10 * time.Second
	}
	p := &execProc{cmd: cmd, stdin: stdin, stderr: stderr, done: make(chan struct{}), grace: grace, quit: c.Quit}
	go func() {
		p.waitErr = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

func (p *execProc) Exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *execProc) Stop(ctx context.Context) (string, error) {
	p.once.Do(func() { p.stopErr = p.stop(ctx) })
	return p.stderr.String(), p.stopErr
}

func (p *execProc) stop(ctx context.Context) error {
	if p.Exited() {
		return p.exitError()
	}
	var steps []func()
	if p.quit != "" {
		steps = append(steps, func() { _, _ = io.WriteString(p.stdin, p.quit); _ = p.stdin.Close() })
	}
	steps = append(steps,
		func() { _ = p.cmd.Process.Signal(syscall.SIGINT) },
		func() { p.killed = true; _ = p.cmd.Process.Kill() },
	)
	for _, step := range steps {
		step()
		t := time.NewTimer(p.grace)
		select {
		case <-p.done:
			t.Stop()
			if p.killed {
				return fmt.Errorf("recording: %s had to be killed", p.cmd.Path)
			}
			return p.exitError()
		case <-ctx.Done():
			t.Stop()
			_ = p.cmd.Process.Kill()
			<-p.done
			return ctx.Err()
		case <-t.C:
		}
	}
	<-p.done
	return fmt.Errorf("recording: %s had to be killed", p.cmd.Path)
}

// exitError turns an exit caused by Stop (a quit that ffmpeg or Xvfb reports as
// a signal) into nil and keeps real failures.
func (p *execProc) exitError() error {
	err := p.waitErr
	if err == nil {
		return nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			switch ws.Signal() {
			case syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL:
				return nil
			}
		}
		if ee.ExitCode() == 255 {
			return nil
		}
	}
	return fmt.Errorf("recording: %s: %w", p.cmd.Path, err)
}
