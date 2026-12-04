package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Client struct {
	mu       sync.Mutex
	activeID int64
	cancel   context.CancelFunc
}

func NewClient() *Client {
	return &Client{}
}

func (c *Client) MakeRequest(endpoint string, headers map[string]string, body string) (string, error) {
	ctx, cancel, requestID := c.beginRequest()
	defer cancel()
	defer c.finishRequest(requestID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return "", context.Canceled
		}
		return "", err
	}
	defer resp.Body.Close()

	const maxResponseBodyBytes = 32 << 20
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes+1))
	if err != nil {
		return "", err
	}
	if len(respBody) > maxResponseBodyBytes {
		return "", fmt.Errorf("AI response exceeded maximum size (%d MiB)", maxResponseBodyBytes>>20)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return string(respBody), formatHTTPError("HTTP", resp.StatusCode, respBody)
	}
	return string(respBody), nil
}

func formatHTTPError(prefix string, statusCode int, body []byte) error {
	detail := extractAPIErrorMessage(body)
	if detail == "" {
		return fmt.Errorf("%s %d", prefix, statusCode)
	}
	return fmt.Errorf("%s %d: %s", prefix, statusCode, detail)
}

func extractAPIErrorMessage(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return ""
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(trimmed), &payload); err == nil && payload != nil {
		if rawErr, ok := payload["error"]; ok {
			switch typed := rawErr.(type) {
			case string:
				if msg := strings.TrimSpace(typed); msg != "" {
					return msg
				}
			case map[string]any:
				if msg, ok := typed["message"].(string); ok && strings.TrimSpace(msg) != "" {
					return strings.TrimSpace(msg)
				}
				if msg, ok := typed["detail"].(string); ok && strings.TrimSpace(msg) != "" {
					return strings.TrimSpace(msg)
				}
			}
		}
		for _, key := range []string{"message", "detail"} {
			if msg, ok := payload[key].(string); ok && strings.TrimSpace(msg) != "" {
				return strings.TrimSpace(msg)
			}
		}
	}

	return trimmed
}

func (c *Client) Cancel() {
	c.mu.Lock()
	cancel := c.cancel
	c.cancel = nil
	c.activeID++
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (c *Client) beginRequest() (context.Context, context.CancelFunc, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cancel != nil {
		c.cancel()
	}

	ctx, cancel := context.WithCancel(context.Background())
	c.activeID++
	c.cancel = cancel
	return ctx, cancel, c.activeID
}

func (c *Client) finishRequest(requestID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.activeID == requestID {
		c.cancel = nil
	}
}
