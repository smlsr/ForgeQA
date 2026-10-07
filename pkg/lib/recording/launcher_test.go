package recording

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

func unixOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}
}

func TestRecording_AC5_execLauncherStopsOnQuitInput(t *testing.T) {
	unixOnly(t)
	p, err := ExecLauncher{Grace: 5 * time.Second}.Start(context.Background(), Cmd{Argv: []string{"sh", "-c", "read x; echo got $x >&2"}, Quit: "q"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Exited() {
		t.Fatal("exited before Stop")
	}
	stderr, err := p.Stop(context.Background())
	if err != nil || !strings.Contains(stderr, "got q") {
		t.Errorf("Stop = %q, %v", stderr, err)
	}
	if !p.Exited() {
		t.Error("not exited after Stop")
	}
	again, err2 := p.Stop(context.Background())
	if again != stderr || err2 != err {
		t.Error("a second Stop must return the first result")
	}
}

func TestRecording_AC5_execLauncherFallsBackToSIGINT(t *testing.T) {
	unixOnly(t)
	p, err := ExecLauncher{Grace: 200 * time.Millisecond}.Start(context.Background(), Cmd{Argv: []string{"sleep", "30"}, Quit: "q"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := p.Stop(context.Background()); err != nil {
		t.Errorf("Stop = %v: a process ended by SIGINT after the quit was ignored is a clean stop", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("Stop waited too long")
	}
}

func TestRecording_AC5_execLauncherKillsAProcessThatIgnoresEverything(t *testing.T) {
	unixOnly(t)
	p, err := ExecLauncher{Grace: 200 * time.Millisecond}.Start(context.Background(), Cmd{Argv: []string{"sh", "-c", "trap '' INT; while true; do sleep 1; done"}})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := p.Stop(context.Background()); err == nil || !strings.Contains(err.Error(), "killed") {
		t.Errorf("Stop = %v, want a killed error", err)
	}
}

func TestRecording_AC5_execLauncherReportsRealFailures(t *testing.T) {
	unixOnly(t)
	p, err := ExecLauncher{}.Start(context.Background(), Cmd{Argv: []string{"sh", "-c", "echo broken >&2; exit 3"}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && !p.Exited(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	stderr, err := p.Stop(context.Background())
	if err == nil || !strings.Contains(stderr, "broken") {
		t.Errorf("Stop = %q, %v, want the failure", stderr, err)
	}
}

func TestRecording_AC5_execLauncherRejectsBadCommands(t *testing.T) {
	if _, err := (ExecLauncher{}).Start(context.Background(), Cmd{}); err == nil {
		t.Error("empty command")
	}
	if _, err := (ExecLauncher{}).Start(context.Background(), Cmd{Argv: []string{"/nonexistent/binary"}}); err == nil {
		t.Error("missing binary")
	}
}

func TestRecording_AC5_execLauncherStopHonoursTheContext(t *testing.T) {
	unixOnly(t)
	p, err := ExecLauncher{Grace: time.Minute}.Start(context.Background(), Cmd{Argv: []string{"sh", "-c", "trap '' INT; while true; do sleep 1; done"}})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := p.Stop(ctx); err == nil {
		t.Error("Stop with an expired context must fail")
	}
	if time.Since(start) > 5*time.Second {
		t.Error("Stop ignored the context")
	}
}
