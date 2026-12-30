package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/takoikatakotako/ZunTalk/backend/config"
	"github.com/takoikatakotako/ZunTalk/backend/service"
)

func TestWithLambdaDeadline(t *testing.T) {
	lambdaDeadline := time.UnixMilli(time.Now().Add(10 * time.Second).UnixMilli())

	tests := []struct {
		name   string
		header string
		want   time.Time
	}{
		{"deadline minus margin", fmt.Sprintf(`{"request_id":"id","deadline":%d}`, lambdaDeadline.UnixMilli()), lambdaDeadline.Add(-lambdaResponseMargin)},
		{"missing header", "", time.Time{}},
		{"invalid JSON", "{", time.Time{}},
		{"zero deadline", `{"deadline":0}`, time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/chat", nil)
			if tt.header != "" {
				req.Header.Set(lambdaContextHeader, tt.header)
			}
			ctx, cancel := withLambdaDeadline(req)
			defer cancel()

			got, ok := ctx.Deadline()
			if ok != !tt.want.IsZero() || !got.Equal(tt.want) {
				t.Fatalf("deadline = %v (set=%v), want %v", got, ok, tt.want)
			}
		})
	}
}

// Lambda の残り時間が無いときは、OpenAI を待たずに JSON のエラーを返す。
func TestHandleChatReturnsErrorWhenLambdaDeadlineIsNear(t *testing.T) {
	h := NewChatHandler(service.NewOpenAIService("test-api-key"), &config.Config{})

	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(`{"messages":[{"role":"user","content":"こんにちは"}]}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set(lambdaContextHeader, fmt.Sprintf(`{"deadline":%d}`, time.Now().Add(time.Second).UnixMilli()))
	rec := httptest.NewRecorder()

	start := time.Now()
	if err := h.HandleChat(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("took %v, should return immediately", elapsed)
	}
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "INTERNAL_ERROR") {
		t.Fatalf("response = %d %s", rec.Code, rec.Body.String())
	}
}
