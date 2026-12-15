package app

import (
	"testing"
	"time"

	"dkst-text-flow/internal/ai"
	"dkst-text-flow/internal/storage"
)

func openTestAppWithStore(t *testing.T) *App {
	t.Helper()
	store, err := storage.Open(t.TempDir() + "/settings.sqlite3")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	a := New(nil, nil)
	a.store = store
	return a
}

func TestSupertonicUnloadsWhenSwitchingEngine(t *testing.T) {
	a := openTestAppWithStore(t)
	a.supertonicEngine = &ai.SupertonicEngine{}

	settings := ai.DefaultSettings()
	settings.TTSEnabled = true
	settings.TTSEngine = "os"
	if _, err := a.SaveAISettings(settings); err != nil {
		t.Fatalf("SaveAISettings failed: %v", err)
	}

	a.supertonicEngineMu.Lock()
	loaded := a.supertonicEngine != nil
	a.supertonicEngineMu.Unlock()
	if loaded {
		t.Fatal("expected Supertonic engine to unload when switching to OS TTS")
	}
}

func TestSupertonicUnloadsWhenTTSDisabled(t *testing.T) {
	a := openTestAppWithStore(t)
	a.supertonicEngine = &ai.SupertonicEngine{}

	settings := ai.DefaultSettings()
	settings.TTSEnabled = false
	settings.TTSEngine = "supertonic3"
	if _, err := a.SaveAISettings(settings); err != nil {
		t.Fatalf("SaveAISettings failed: %v", err)
	}

	a.supertonicEngineMu.Lock()
	loaded := a.supertonicEngine != nil
	a.supertonicEngineMu.Unlock()
	if loaded {
		t.Fatal("expected Supertonic engine to unload when TTS is disabled")
	}
}

func TestSupertonicStaysLoadedWhenSupertonicRemainsSelected(t *testing.T) {
	a := openTestAppWithStore(t)
	a.supertonicEngine = &ai.SupertonicEngine{}

	settings := ai.DefaultSettings()
	settings.TTSEnabled = true
	settings.TTSEngine = "supertonic3"
	if _, err := a.SaveAISettings(settings); err != nil {
		t.Fatalf("SaveAISettings failed: %v", err)
	}

	a.supertonicEngineMu.Lock()
	loaded := a.supertonicEngine != nil
	a.supertonicEngineMu.Unlock()
	if !loaded {
		t.Fatal("expected Supertonic engine to remain loaded while enabled and selected")
	}
}

func TestSupertonicUnloadsOnSaveApplicationSettings(t *testing.T) {
	a := openTestAppWithStore(t)
	a.supertonicEngine = &ai.SupertonicEngine{}

	general := DefaultGeneralSettings()
	settings := ai.DefaultSettings()
	settings.TTSEnabled = true
	settings.TTSEngine = "os"
	if _, err := a.SaveApplicationSettings(general, settings); err != nil {
		t.Fatalf("SaveApplicationSettings failed: %v", err)
	}

	a.supertonicEngineMu.Lock()
	loaded := a.supertonicEngine != nil
	a.supertonicEngineMu.Unlock()
	if loaded {
		t.Fatal("expected Supertonic engine to unload on SaveApplicationSettings engine switch")
	}
}

func TestSupertonicUnloadsAfterIdleTimeout(t *testing.T) {
	a := New(nil, nil)
	a.supertonicIdleTimeout = 25 * time.Millisecond
	a.supertonicEngine = &ai.SupertonicEngine{}

	a.scheduleSupertonicIdleUnload()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		a.supertonicEngineMu.Lock()
		loaded := a.supertonicEngine != nil
		a.supertonicEngineMu.Unlock()
		if !loaded {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected Supertonic engine to unload after idle timeout")
}

func TestSupertonicIdleUnloadRespectsGeneration(t *testing.T) {
	a := New(nil, nil)
	a.supertonicIdleTimeout = time.Hour
	a.supertonicEngine = &ai.SupertonicEngine{}

	a.scheduleSupertonicIdleUnload()
	a.supertonicEngineMu.Lock()
	staleGeneration := a.supertonicIdleGeneration
	a.cancelSupertonicIdleUnloadLocked()
	a.supertonicEngineMu.Unlock()

	a.unloadSupertonicEngineIfGeneration(staleGeneration)

	a.supertonicEngineMu.Lock()
	loaded := a.supertonicEngine != nil
	a.supertonicEngineMu.Unlock()
	if !loaded {
		t.Fatal("stale idle timer unloaded a newly active Supertonic engine")
	}
}
