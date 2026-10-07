package recording

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	defaultSettle = 300 * time.Millisecond
	startAttempts = 20
)

// xvfbArgs starts a virtual display of the capture size.
func xvfbArgs(cfg Config) []string {
	return []string{"Xvfb", cfg.Display, "-screen", "0", fmt.Sprintf("%dx%dx24", cfg.Width, cfg.Height), "-nolisten", "tcp"}
}

// captureArgs is the ffmpeg command line for a desktop capture on goos. The
// sandbox always runs on Linux with Xvfb; a developer machine (HostMode) uses
// the platform's own screen grabber.
func captureArgs(goos string, cfg Config, out string) []string {
	size := fmt.Sprintf("%dx%d", cfg.Width, cfg.Height)
	fps := strconv.Itoa(cfg.FPS)
	args := []string{"ffmpeg", "-y", "-hide_banner", "-nostats", "-v", "error"}
	switch {
	case goos == "darwin" && cfg.HostMode:
		device := "1"
		if cfg.Display != "" && cfg.Display != DefaultDisplay {
			device = cfg.Display
		}
		args = append(args, "-f", "avfoundation", "-framerate", fps, "-capture_cursor", "1", "-i", device+":none",
			"-vf", fmt.Sprintf("scale=%d:%d", cfg.Width, cfg.Height))
	case goos == "windows" && cfg.HostMode:
		args = append(args, "-f", "gdigrab", "-framerate", fps, "-i", "desktop",
			"-vf", fmt.Sprintf("scale=%d:%d", cfg.Width, cfg.Height))
	default:
		args = append(args, "-f", "x11grab", "-video_size", size, "-framerate", fps, "-i", cfg.Display)
	}
	args = append(args, vp8()...)
	return append(args, out)
}

// capture is a running desktop recording.
type capture struct {
	xvfb      Proc
	ffmpeg    Proc
	out       string
	startedAt time.Time
}

// startCapture starts the virtual display (unless the host screen is used) and
// ffmpeg on it. ffmpeg fails at once while the display is not up yet, so it is
// started again until it stays running for the settle time.
func startCapture(ctx context.Context, l Launcher, clk Clock, sleep func(context.Context, time.Duration) error, cfg Config, settle time.Duration, dir string) (*capture, error) {
	c := &capture{out: filepath.Join(dir, "desktop.webm")}
	if !cfg.HostMode {
		x, err := l.Start(ctx, Cmd{Argv: xvfbArgs(cfg)})
		if err != nil {
			return nil, err
		}
		c.xvfb = x
	}
	ffArgs := captureArgs(runtime.GOOS, cfg, c.out)
	var lastErr string
	for attempt := 0; attempt < startAttempts; attempt++ {
		p, err := l.Start(ctx, Cmd{Argv: ffArgs, Quit: "q"})
		if err != nil {
			c.stopXvfb(ctx)
			return nil, err
		}
		started := clk.Now()
		if settle > 0 {
			if err := sleep(ctx, settle); err != nil {
				_, _ = p.Stop(context.WithoutCancel(ctx))
				c.stopXvfb(context.WithoutCancel(ctx))
				return nil, err
			}
		}
		if !p.Exited() {
			c.ffmpeg, c.startedAt = p, started
			return c, nil
		}
		stderr, _ := p.Stop(ctx)
		lastErr = strings.TrimSpace(stderr)
		if c.xvfb != nil && c.xvfb.Exited() {
			xerr, _ := c.xvfb.Stop(ctx)
			return nil, fmt.Errorf("recording: Xvfb %s exited: %s", cfg.Display, strings.TrimSpace(xerr))
		}
		if settle <= 0 {
			break
		}
	}
	c.stopXvfb(context.WithoutCancel(ctx))
	return nil, fmt.Errorf("recording: ffmpeg could not capture %s: %s", cfg.Display, lastErr)
}

func (c *capture) stopXvfb(ctx context.Context) {
	if c.xvfb != nil {
		_, _ = c.xvfb.Stop(ctx)
	}
}

// stop ends ffmpeg first, so the file is complete, then the display.
func (c *capture) stop(ctx context.Context) error {
	_, err := c.ffmpeg.Stop(ctx)
	c.stopXvfb(ctx)
	if err != nil {
		return fmt.Errorf("recording: stop capture: %w", err)
	}
	return nil
}
