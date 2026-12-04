package ai

import (
	"sync"
	"testing"
	"time"
)

type blockingChatClient struct {
	started chan struct{}
	release chan struct{}
}

func (c *blockingChatClient) MakeRequest(_ string, _ map[string]string, _ string) (string, error) {
	close(c.started)
	<-c.release
	return `{"choices":[{"message":{"content":"stale reply"}}]}`, nil
}

func TestConversationHistoryResetDoesNotBlockDuringNetworkIO(t *testing.T) {
	history := NewConversationHistory()
	client := &blockingChatClient{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	settings := DefaultSettings()
	settings.Enabled = true
	settings.Model = "test-model"
	settings.HistoryEnabled = true
	settings.HistoryCount = 5

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = RunAssistWithHistory(client, settings, AssistRequest{
			Instruction: "hello",
		}, history)
	}()

	<-client.started

	resetDone := make(chan struct{})
	go func() {
		history.Reset()
		close(resetDone)
	}()

	select {
	case <-resetDone:
	case <-time.After(500 * time.Millisecond):
		close(client.release)
		t.Fatal("ConversationHistory.Reset() blocked while network request was in flight")
	}

	close(client.release)
	wg.Wait()

	history.mu.Lock()
	turns := len(history.openAITurns)
	history.mu.Unlock()
	if turns != 0 {
		t.Fatalf("expected stale in-flight response not to be committed after Reset(), got %d turns", turns)
	}
}
