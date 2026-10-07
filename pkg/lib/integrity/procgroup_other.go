//go:build windows

package integrity

import "os/exec"

func killTree(*exec.Cmd) {}
