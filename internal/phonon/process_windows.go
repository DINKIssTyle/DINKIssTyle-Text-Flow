package phonon

import (
	"golang.org/x/sys/windows"
	"os/exec"
	"syscall"
)

func configureCommand(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func windowsVersionSupported() bool  { return windows.RtlGetVersion().MajorVersion >= 10 }
