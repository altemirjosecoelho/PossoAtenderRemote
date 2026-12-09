//go:build !windows

package par

import "os/exec"

func hideWindow(_ *exec.Cmd) {}
