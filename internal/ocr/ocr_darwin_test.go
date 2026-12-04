//go:build darwin

package ocr

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if RunWorkerIfRequested(os.Args[1:]) {
		return
	}
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "--ocr-test-worker=") {
			scenario := strings.TrimPrefix(arg, "--ocr-test-worker=")
			runTestWorkerScenario(scenario)
			return
		}
	}
	code := m.Run()
	Shutdown()
	os.Exit(code)
}

func runTestWorkerScenario(scenario string) {
	runWorkerLoop(os.Stdin, os.Stdout, func(req workerRequest) workerResponse {
		switch scenario {
		case "ok":
			return workerResponse{Text: "hello worker"}
		case "crash-once":
			marker := os.Getenv("DKST_OCR_TEST_MARKER")
			if marker != "" {
				if _, err := os.Stat(marker); os.IsNotExist(err) {
					_ = os.WriteFile(marker, []byte("1"), 0o600)
					os.Exit(2)
				}
			}
			return workerResponse{Text: "recovered after crash"}
		case "cpu-fallback":
			if !req.UsesCPUOnly {
				return workerResponse{Error: "Could not create Espresso context (VNErrorDomain:9)"}
			}
			return workerResponse{Text: "recovered on cpu"}
		case "hang-once":
			marker := os.Getenv("DKST_OCR_TEST_MARKER")
			if marker != "" {
				if _, err := os.Stat(marker); os.IsNotExist(err) {
					_ = os.WriteFile(marker, []byte("1"), 0o600)
					time.Sleep(10 * time.Second)
				}
			}
			return workerResponse{Text: "recovered after hang"}
		default:
			return workerResponse{Error: "unknown test scenario"}
		}
	})
}

func TestSupportedLanguagesReturnsVisionLanguages(t *testing.T) {
	languages, err := SupportedLanguages()
	if err != nil {
		t.Fatal(err)
	}
	if len(languages) == 0 {
		t.Fatal("SupportedLanguages returned no Apple Vision languages")
	}
}

func TestWarmUpIntegration(t *testing.T) {
	if os.Getenv("DKST_TEST_VISION_WARMUP") != "1" {
		t.Skip("set DKST_TEST_VISION_WARMUP=1 to exercise the native Vision model")
	}
	if err := WarmUp(LanguageAutomatic); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerRecoversAfterProcessCrash(t *testing.T) {
	marker := t.TempDir() + "/crashed"
	t.Setenv("DKST_OCR_TEST_MARKER", marker)

	mgr := newWorkerManager(time.Minute, os.Executable, []string{"--ocr-test-worker=crash-once"})
	defer mgr.Shutdown()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := mgr.Recognize(ctx, []byte("fake-png"), LanguageAutomatic)
	if err != nil {
		t.Fatalf("expected recovery after worker crash, got error: %v", err)
	}
	if res.Text != "recovered after crash" {
		t.Fatalf("Recognize() = %q, want %q", res.Text, "recovered after crash")
	}
}

func TestWorkerFallsBackToCPUOnly(t *testing.T) {
	mgr := newWorkerManager(time.Minute, os.Executable, []string{"--ocr-test-worker=cpu-fallback"})
	defer mgr.Shutdown()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := mgr.Recognize(ctx, []byte("fake-png"), LanguageAutomatic)
	if err != nil {
		t.Fatalf("expected CPU-only fallback to succeed, got error: %v", err)
	}
	if res.Text != "recovered on cpu" {
		t.Fatalf("Recognize() = %q, want %q", res.Text, "recovered on cpu")
	}
}

func TestWorkerTimeoutKillsHungWorkerAndUnblocksNextRequest(t *testing.T) {
	marker := t.TempDir() + "/hung"
	t.Setenv("DKST_OCR_TEST_MARKER", marker)

	mgr := newWorkerManager(time.Minute, os.Executable, []string{"--ocr-test-worker=hang-once"})
	defer mgr.Shutdown()

	shortCtx, shortCancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer shortCancel()
	if _, err := mgr.Recognize(shortCtx, []byte("fake-png"), LanguageAutomatic); err == nil {
		t.Fatal("expected timeout error on hung worker")
	}

	nextCtx, nextCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer nextCancel()
	res, err := mgr.Recognize(nextCtx, []byte("fake-png"), LanguageAutomatic)
	if err != nil {
		t.Fatalf("expected next request to succeed after killing hung worker, got: %v", err)
	}
	if res.Text != "recovered after hang" {
		t.Fatalf("Recognize() = %q, want %q", res.Text, "recovered after hang")
	}
}

func TestWorkerIdleShutdownAndRestart(t *testing.T) {
	mgr := newWorkerManager(100*time.Millisecond, os.Executable, []string{"--ocr-test-worker=ok"})
	defer mgr.Shutdown()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := mgr.Recognize(ctx, []byte("fake-png"), LanguageAutomatic); err != nil {
		t.Fatalf("first Recognize() failed: %v", err)
	}

	time.Sleep(250 * time.Millisecond)
	mgr.procMu.Lock()
	proc := mgr.proc
	mgr.procMu.Unlock()
	if proc != nil {
		t.Fatal("expected idle OCR worker to be stopped after idle TTL")
	}

	res, err := mgr.Recognize(ctx, []byte("fake-png"), LanguageAutomatic)
	if err != nil {
		t.Fatalf("Recognize() after idle shutdown failed: %v", err)
	}
	if res.Text != "hello worker" {
		t.Fatalf("Recognize() = %q, want %q", res.Text, "hello worker")
	}
}
