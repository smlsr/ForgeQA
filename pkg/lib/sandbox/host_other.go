//go:build !unix

package sandbox

import "os/exec"

func killGroup(*exec.Cmd) {}

func exitCodeOf(ee *exec.ExitError) int { return ee.ExitCode() }
