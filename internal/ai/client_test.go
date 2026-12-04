package ai

import "testing"

func TestExtractAPIErrorMessage(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "openai nested error object",
			body: `{"error": {"message": "Invalid model identifier \"gemma-4-e2b-it-mlx\".", "type": "invalid_request", "param": "model", "code": "model_not_found"}}`,
			want: `Invalid model identifier "gemma-4-e2b-it-mlx".`,
		},
		{
			name: "string error field",
			body: `{"error": "model is not loaded"}`,
			want: "model is not loaded",
		},
		{
			name: "top-level message field",
			body: `{"message": "Unauthorized"}`,
			want: "Unauthorized",
		},
		{
			name: "top-level detail field",
			body: `{"detail": "Rate limit exceeded"}`,
			want: "Rate limit exceeded",
		},
		{
			name: "plain text fallback",
			body: "  Bad Gateway  ",
			want: "Bad Gateway",
		},
		{
			name: "empty body",
			body: "   ",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractAPIErrorMessage([]byte(tc.body)); got != tc.want {
				t.Fatalf("extractAPIErrorMessage(%q) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}

func TestFormatHTTPError(t *testing.T) {
	err := formatHTTPError("HTTP", 400, []byte(`{"error":{"message":"Invalid model"}}`))
	if got, want := err.Error(), "HTTP 400: Invalid model"; got != want {
		t.Fatalf("formatHTTPError() = %q, want %q", got, want)
	}

	emptyErr := formatHTTPError("HTTP", 502, nil)
	if got, want := emptyErr.Error(), "HTTP 502"; got != want {
		t.Fatalf("formatHTTPError(empty) = %q, want %q", got, want)
	}
}
