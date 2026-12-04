package flowengine

import (
	"sync/atomic"
	"testing"

	"dkst-text-flow/internal/storage"
)

func TestInvalidatePendingExpansionResetsMatcherAndGeneration(t *testing.T) {
	keyboardEngine.mu.Lock()
	originalGeneration := keyboardEngine.generation
	keyboardEngine.matcher.Reset()
	keyboardEngine.matcher.Push("stale shortcut")
	keyboardEngine.mu.Unlock()

	InvalidatePendingExpansion()

	keyboardEngine.mu.Lock()
	defer keyboardEngine.mu.Unlock()
	if got := keyboardEngine.matcher.Buffer(); got != "" {
		t.Fatalf("matcher buffer was not reset: %q", got)
	}
	if want := originalGeneration + 1; keyboardEngine.generation != want {
		t.Fatalf("generation = %d, want %d", keyboardEngine.generation, want)
	}
}

type countingSnippetStore struct {
	calls atomic.Int64
}

func (s *countingSnippetStore) ListSnippets(string) ([]storage.Snippet, error) {
	count := s.calls.Add(1)
	return []storage.Snippet{{ID: count, Shortcut: ";test", Content: "ok", Enabled: true}}, nil
}

func (s *countingSnippetStore) LogExpansion(int64, string) error { return nil }
func (s *countingSnippetStore) LogTyping(int64) error            { return nil }

func TestSnippetCacheHitsAndInvalidates(t *testing.T) {
	store := &countingSnippetStore{}
	InvalidateSnippetsCache()

	first, err := keyboardEngine.cachedSnippets(store)
	if err != nil {
		t.Fatalf("first cachedSnippets() failed: %v", err)
	}
	second, err := keyboardEngine.cachedSnippets(store)
	if err != nil {
		t.Fatalf("second cachedSnippets() failed: %v", err)
	}
	if got := store.calls.Load(); got != 1 {
		t.Fatalf("store.ListSnippets called %d times, want 1", got)
	}
	if len(first) != 1 || len(second) != 1 || first[0].ID != second[0].ID {
		t.Fatalf("unexpected cached snippets: first=%v second=%v", first, second)
	}

	InvalidateSnippetsCache()
	third, err := keyboardEngine.cachedSnippets(store)
	if err != nil {
		t.Fatalf("third cachedSnippets() failed: %v", err)
	}
	if got := store.calls.Load(); got != 2 {
		t.Fatalf("store.ListSnippets called %d times after invalidation, want 2", got)
	}
	if len(third) != 1 || third[0].ID != 2 {
		t.Fatalf("expected refreshed snippet ID=2, got %v", third)
	}
}
