package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/takoikatakotako/ZunTalk/agent/llm"
	"github.com/takoikatakotako/ZunTalk/agent/orchestrator"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// OpenAI が応答しなくても、全体の期限でエラーを返す。
func TestHandleAgentReturnsWithinTimeout(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})

	h := NewAgentHandler(orchestrator.New(llm.NewOpenAI("test-key", "gpt-6-luna")), nil, 0)
	h.timeout = 50 * time.Millisecond

	req := httptest.NewRequest(http.MethodPost, "/agent", strings.NewReader(`{"message":"こんにちは"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()

	start := time.Now()
	if err := h.HandleAgent(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("took %v, want about %v", elapsed, h.timeout)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestNormalizeAgentDeviceID(t *testing.T) {
	tests := []struct {
		name     string
		deviceID string
		want     string
	}{
		{name: "uuid is kept as-is", deviceID: "1B9D6BCD-BBFD-4B2D-9B5D-AB8DFBBD4BED", want: "1B9D6BCD-BBFD-4B2D-9B5D-AB8DFBBD4BED"},
		{name: "surrounding spaces are trimmed", deviceID: "  abc-123  ", want: "abc-123"},
		{name: "empty falls back to anonymous", deviceID: "", want: "anonymous"},
		{name: "slash is rejected", deviceID: "a/b", want: "anonymous"},
		{name: "dot-only id is rejected", deviceID: "..", want: "anonymous"},
		{name: "multibyte is rejected", deviceID: "ずんだもん", want: "anonymous"},
		{name: "too long id is rejected", deviceID: strings.Repeat("a", 65), want: "anonymous"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeAgentDeviceID(tt.deviceID); got != tt.want {
				t.Fatalf("normalizeAgentDeviceID(%q) = %q, want %q", tt.deviceID, got, tt.want)
			}
		})
	}
}
