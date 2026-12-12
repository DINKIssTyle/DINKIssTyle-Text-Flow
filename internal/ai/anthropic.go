package ai

import (
	"encoding/json"
	"errors"
	"strings"
)

const (
	AnthropicAPIVersion       = "2023-06-01"
	defaultAnthropicMaxTokens = 8192
)

type anthropicMessageRequest struct {
	Model       string             `json:"model"`
	MaxTokens   int                `json:"max_tokens"`
	System      string             `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	Temperature *float64           `json:"temperature,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type anthropicContentBlock struct {
	Type   string                `json:"type"`
	Text   string                `json:"text,omitempty"`
	Source *anthropicImageSource `json:"source,omitempty"`
}

type anthropicImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type anthropicMessageResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

func AnthropicMessagesEndpoint(endpoint string) string {
	base := modelAPIBaseForProvider(ProviderAnthropic, endpoint)
	return base + "/v1/messages"
}

func runAnthropicAssist(
	client ChatClient,
	settings Settings,
	request AssistRequest,
	history *ConversationHistory,
) (AssistResult, error) {
	userPrompt := BuildUserPrompt(request)
	systemPrompt := BuildSystemPromptForRequest(request)

	messages := make([]anthropicMessage, 0, 8)
	var snapshotGen uint64
	var snapshotSig string
	var snapshotScope string
	if history != nil {
		history.mu.Lock()
		history.prepareLocked(settings)
		history.prepareRequestLocked(request)
		for _, msg := range history.openAIMessagesLocked(settings.HistoryCount) {
			messages = append(messages, anthropicMessage{
				Role:    msg.Role,
				Content: msg.Content,
			})
		}
		snapshotGen = history.generation
		snapshotSig = history.signature
		snapshotScope = history.requestScope
		history.mu.Unlock()
	}

	userContent := any(userPrompt)
	if request.ImageDataURL != "" {
		mediaType, encoded, ok := parseImageDataURL(request.ImageDataURL)
		if !ok {
			return AssistResult{}, errors.New("screen capture image data is invalid")
		}
		userContent = []anthropicContentBlock{
			{
				Type: "image",
				Source: &anthropicImageSource{
					Type:      "base64",
					MediaType: mediaType,
					Data:      encoded,
				},
			},
			{
				Type: "text",
				Text: userPrompt,
			},
		}
	}
	messages = append(messages, anthropicMessage{
		Role:    "user",
		Content: userContent,
	})

	payload := anthropicMessageRequest{
		Model:     settings.Model,
		MaxTokens: defaultAnthropicMaxTokens,
		System:    systemPrompt,
		Messages:  messages,
	}
	if settings.Temperature > 0 {
		temperature := settings.Temperature
		if temperature > 1 {
			temperature = 1
		}
		payload.Temperature = &temperature
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return AssistResult{}, err
	}

	headers := map[string]string{
		"Content-Type":      "application/json",
		"anthropic-version": AnthropicAPIVersion,
	}
	if apiKey := strings.TrimSpace(settings.APIKey); apiKey != "" {
		headers["x-api-key"] = apiKey
	}

	responseText, err := client.MakeRequest(AnthropicMessagesEndpoint(settings.Endpoint), headers, string(body))
	if err != nil {
		return AssistResult{}, err
	}

	content, err := ExtractAnthropicContent(responseText)
	if err != nil {
		return AssistResult{}, err
	}

	if history != nil {
		history.mu.Lock()
		if history.generation == snapshotGen &&
			history.signature == snapshotSig &&
			history.requestScope == snapshotScope {
			history.appendOpenAITurnLocked(userPrompt, content, settings.HistoryCount)
		}
		history.mu.Unlock()
	}

	return ParseAssistResultForRequest(content, request), nil
}

func ExtractAnthropicContent(responseText string) (string, error) {
	var response anthropicMessageResponse
	if err := json.Unmarshal([]byte(responseText), &response); err != nil {
		return "", err
	}
	parts := make([]string, 0, len(response.Content))
	for _, block := range response.Content {
		if block.Type != "" && block.Type != "text" {
			continue
		}
		if text := strings.TrimSpace(block.Text); text != "" {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return "", errors.New("Anthropic response did not include text content")
	}
	return strings.Join(parts, "\n"), nil
}

func parseImageDataURL(value string) (string, string, bool) {
	const prefix = "data:"
	const marker = ";base64,"
	if !strings.HasPrefix(value, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(value, prefix)
	idx := strings.Index(rest, marker)
	if idx <= 0 {
		return "", "", false
	}
	mediaType := strings.TrimSpace(rest[:idx])
	data := strings.TrimSpace(rest[idx+len(marker):])
	if mediaType == "" || data == "" {
		return "", "", false
	}
	return mediaType, data, true
}
