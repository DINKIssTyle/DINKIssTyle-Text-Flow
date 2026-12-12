package phonon

import (
	"context"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func support() (bool, string) {
	if _, ok := assetFor(runtime.GOOS, runtime.GOARCH); !ok {
		return false, "platform"
	}
	if runtime.GOARCH == "amd64" && !supportsX86V3() {
		return false, "cpu"
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		data, err := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-productVersion").Output()
		major, parseErr := strconv.Atoi(strings.Split(strings.TrimSpace(string(data)), ".")[0])
		if err != nil || parseErr != nil || major < 15 {
			return false, "macos"
		}
	}
	if !windowsVersionSupported() {
		return false, "windows"
	}
	return true, ""
}
