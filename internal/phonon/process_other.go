//go:build !windows

package phonon

import "os/exec"

func configureCommand(cmd *exec.Cmd) {}
func windowsVersionSupported() bool  { return true }
