package ai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubChatClient struct {
	lastEndpoint string
	lastHeaders  map[string]string
	lastBody     string
	response     string
	err          error
}

func (s *stubChatClient) MakeRequest(endpoint string, headers map[string]string, body string) (string, error) {
	s.lastEndpoint = endpoint
	s.lastHeaders = headers
	s.lastBody = body
	if s.err != nil {
		return "", s.err
	}
	return s.response, nil
}

func TestNormalizeProviderAnthropicAndOMLXAllPlatforms(t *testing.T) {
	for _, goos := range []string{"darwin", "windows", "linux"} {
		if got := normalizeProvider(ProviderAnthropic, goos); got != ProviderAnthropic {
			t.Fatalf("goos=%s: got %q, want %q", goos, got, ProviderAnthropic)
		}
		if got := normalizeProvider(ProviderOMLX, goos); got != ProviderOMLX {
			t.Fatalf("goos=%s: got %q, want %q", goos, got, ProviderOMLX)
		}
	}

	if got := NormalizeSettings(Settings{Provider: ProviderAnthropic}).Endpoint; got != DefaultAnthropicEndpoint {
		t.Fatalf("anthropic default endpoint = %q, want %q", got, DefaultAnthropicEndpoint)
	}
	if got := NormalizeSettings(Settings{Provider: ProviderOMLX}).Endpoint; got != DefaultOMLXEndpoint {
		t.Fatalf("omlx default endpoint = %q, want %q", got, DefaultOMLXEndpoint)
	}
}

func TestRunAssistAnthropicVisionAndHistory(t *testing.T) {
	client := &stubChatClient{
		response: `{"content":[{"type":"text","text":"First answer"}]}`,
	}
	history := NewConversationHistory()
	settings := Settings{
		Enabled:        true,
		Provider:       ProviderAnthropic,
		Endpoint:       "https://api.anthropic.com",
		Model:          "claude-sonnet-4-5",
		APIKey:         "sk-ant-test",
		Temperature:    1.4, // should clamp to 1.0
		HistoryEnabled: true,
		HistoryCount:   5,
	}

	res, err := RunAssistWithHistory(client, settings, AssistRequest{
		Instruction:  "Describe screenshot",
		ImageDataURL: "data:image/png;base64,iVBORw0KGgo=",
	}, history)
	if err != nil {
		t.Fatalf("first turn failed: %v", err)
	}
	if res.SupportReport != "First answer" {
		t.Fatalf("got supportReport %q, want %q", res.SupportReport, "First answer")
	}
	if client.lastEndpoint != "https://api.anthropic.com/v1/messages" {
		t.Fatalf("endpoint = %q", client.lastEndpoint)
	}
	if client.lastHeaders["x-api-key"] != "sk-ant-test" {
		t.Fatalf("missing x-api-key header: %#v", client.lastHeaders)
	}
	if client.lastHeaders["anthropic-version"] != AnthropicAPIVersion {
		t.Fatalf("missing anthropic-version header: %#v", client.lastHeaders)
	}
	if _, hasAuth := client.lastHeaders["Authorization"]; hasAuth {
		t.Fatalf("unexpected Authorization header on Anthropic request")
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(client.lastBody), &payload); err != nil {
		t.Fatalf("invalid json body: %v", err)
	}
	if payload["max_tokens"] != float64(defaultAnthropicMaxTokens) {
		t.Fatalf("max_tokens = %v", payload["max_tokens"])
	}
	if payload["temperature"] != float64(1) {
		t.Fatalf("temperature = %v, want clamped 1", payload["temperature"])
	}
	msgs, _ := payload["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 message, got %d", len(msgs))
	}
	firstMsg := msgs[0].(map[string]any)
	blocks, _ := firstMsg["content"].([]any)
	if len(blocks) != 2 || blocks[0].(map[string]any)["type"] != "image" {
		t.Fatalf("expected image+text blocks, got %#v", blocks)
	}

	// Second turn should replay history
	client.response = `{"content":[{"type":"text","text":"Second answer"}]}`
	res2, err := RunAssistWithHistory(client, settings, AssistRequest{
		Instruction: "Follow up",
	}, history)
	if err != nil {
		t.Fatalf("second turn failed: %v", err)
	}
	if res2.SupportReport != "Second answer" {
		t.Fatalf("got supportReport %q, want %q", res2.SupportReport, "Second answer")
	}
	if err := json.Unmarshal([]byte(client.lastBody), &payload); err != nil {
		t.Fatalf("invalid json body: %v", err)
	}
	msgs, _ = payload["messages"].([]any)
	if len(msgs) != 3 {
		t.Fatalf("expected 3 messages with history, got %d", len(msgs))
	}
}

func TestRunAssistOMLXNoAuthWhenKeyEmpty(t *testing.T) {
	client := &stubChatClient{
		response: `{"choices":[{"message":{"content":"Hello from oMLX"}}]}`,
	}
	settings := Settings{
		Enabled:  true,
		Provider: ProviderOMLX,
		Model:    "mlx-community/Qwen2.5-7B",
	}
	res, err := RunAssist(client, settings, AssistRequest{Instruction: "Hi"})
	if err != nil {
		t.Fatalf("oMLX assist failed: %v", err)
	}
	if res.SupportReport != "Hello from oMLX" {
		t.Fatalf("got %q", res.SupportReport)
	}
	if client.lastEndpoint != "http://localhost:8000/v1/chat/completions" {
		t.Fatalf("endpoint = %q", client.lastEndpoint)
	}
	if _, hasAuth := client.lastHeaders["Authorization"]; hasAuth {
		t.Fatalf("expected no Authorization header when API key is empty")
	}
}

func TestFetchAndUnloadModelsAnthropicAndOMLX(t *testing.T) {
	t.Run("anthropic", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/models" {
				t.Errorf("unexpected path %q", r.URL.Path)
			}
			if r.Header.Get("x-api-key") != "sk-ant-1" || r.Header.Get("anthropic-version") != AnthropicAPIVersion {
				t.Errorf("unexpected headers: %#v", r.Header)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"claude-sonnet-4-5","display_name":"Claude Sonnet 4.5","type":"model"}]}`))
		}))
		defer srv.Close()

		models, err := FetchModels(ProviderAnthropic, srv.URL, "sk-ant-1")
		if err != nil {
			t.Fatalf("FetchModels failed: %v", err)
		}
		if len(models) != 1 || models[0].ID != "claude-sonnet-4-5" || models[0].Loaded {
			t.Fatalf("unexpected models: %#v", models)
		}
		if err := UnloadModel(ProviderAnthropic, srv.URL, "sk-ant-1", "claude-sonnet-4-5"); err == nil {
			t.Fatalf("expected unload error for Anthropic")
		}
	})

	t.Run("omlx admin and unload", func(t *testing.T) {
		var unloadedPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				t.Errorf("expected empty Authorization header, got %q", r.Header.Get("Authorization"))
			}
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/admin/api/models":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"models":[{"id":"mlx-org/model-a","display_name":"Model A","loaded":true}]}`))
			case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/admin/api/models/") && strings.HasSuffix(r.URL.Path, "/unload"):
				unloadedPath = r.URL.RawPath
				if unloadedPath == "" {
					unloadedPath = r.URL.Path
				}
				w.WriteHeader(http.StatusOK)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		models, err := FetchModels(ProviderOMLX, srv.URL, "")
		if err != nil {
			t.Fatalf("FetchModels oMLX failed: %v", err)
		}
		if len(models) != 1 || !models[0].Loaded || models[0].InstanceID != "mlx-org/model-a" {
			t.Fatalf("unexpected oMLX models: %#v", models)
		}
		if err := UnloadModel(ProviderOMLX, srv.URL, "", models[0].InstanceID); err != nil {
			t.Fatalf("UnloadModel oMLX failed: %v", err)
		}
		if !strings.Contains(unloadedPath, "mlx-org%2Fmodel-a/unload") {
			t.Fatalf("unexpected unload path: %q", unloadedPath)
		}
	})

	t.Run("omlx fallback to v1 models", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/admin/api/models" {
				http.NotFound(w, r)
				return
			}
			if r.URL.Path == "/v1/models" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"data":[{"id":"qwen-mlx"}]}`))
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()

		models, err := FetchModels(ProviderOMLX, srv.URL, "")
		if err != nil {
			t.Fatalf("FetchModels fallback failed: %v", err)
		}
		if len(models) != 1 || models[0].ID != "qwen-mlx" {
			t.Fatalf("unexpected fallback models: %#v", models)
		}
	})
}
