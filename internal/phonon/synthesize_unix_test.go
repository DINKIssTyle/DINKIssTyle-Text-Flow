//go:build !windows

package phonon

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSynthesisKillsCancelledProcessAndUsesOfflineEnvironment(t *testing.T) {
	s := New(t.TempDir())
	s.supported = true
	model, _ := findModel("ko")
	os.MkdirAll(modelDirectory(s.root, model), 0o700)
	for _, file := range model.Files {
		f, err := os.Create(filepath.Join(modelDirectory(s.root, model), file.Name))
		if err != nil {
			t.Fatal(err)
		}
		f.Truncate(file.Size)
		f.Close()
	}
	os.MkdirAll(filepath.Dir(s.runtimePath()), 0o700)
	started := filepath.Join(s.root, "started")
	script := "#!/bin/sh\n[ -z \"$HF_TOKEN\" ] || exit 5\n[ \"$HF_HUB_OFFLINE\" = 1 ] || exit 6\ntouch '" + started + "'\nexec sleep 30\n"
	if err := os.WriteFile(s.runtimePath(), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HF_TOKEN", "must-not-reach-child")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := s.Synthesize(ctx, "テスト", "ko", 0); done <- err }()
	deadline := time.Now().Add(3 * time.Second)
	for !regularFile(started, 0) && time.Now().Before(deadline) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := os.Stat(started); err != nil {
		t.Fatal("child did not start with offline environment")
	}
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("cancel: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("child was not killed")
	}
}

// Opt-in, token-free smoke test using an existing, verified local model. The
// official runtime is downloaded into a temporary directory, never app settings.
func TestOfficialRuntimeSmoke(t *testing.T) {
	source := os.Getenv("PHONON_SMOKE_MODEL_DIR")
	if source == "" {
		t.Skip("set PHONON_SMOKE_MODEL_DIR to an installed Phonon ko model")
	}
	s := New(t.TempDir())
	if !s.supported {
		t.Skip("host is outside official runtime support")
	}
	model, _ := findModel("ko")
	dir := modelDirectory(s.root, model)
	os.MkdirAll(dir, 0o700)
	for _, file := range model.Files {
		path := filepath.Join(source, file.Name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if int64(len(data)) != file.Size {
			t.Fatalf("wrong source size for %s", file.Name)
		}
		var digest, expected string
		if file.SHA256 != "" {
			sum := sha256.Sum256(data)
			digest = hex.EncodeToString(sum[:])
			expected = file.SHA256
		} else {
			sum := sha1.Sum(append([]byte(fmt.Sprintf("blob %d\x00", len(data))), data...))
			digest = hex.EncodeToString(sum[:])
			expected = file.GitBlob
		}
		if digest != expected {
			t.Fatalf("wrong source hash for %s", file.Name)
		}
		if err := os.Symlink(path, filepath.Join(dir, file.Name)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := s.installRuntime(ctx, "ko"); err != nil {
		t.Fatal(err)
	}
	for _, speed := range []int{-5, 0, 5} {
		data, err := s.Synthesize(ctx, "안녕하세요. 음성 테스트입니다.", "ko", speed)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) < 1000 || !strings.HasPrefix(string(data[:4]), "RIFF") {
			t.Fatal("runtime did not produce audio")
		}
		t.Logf("speed %d: WAV %d bytes", speed, len(data))
	}
}
