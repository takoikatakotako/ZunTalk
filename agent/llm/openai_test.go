package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testSchema() *Schema {
	return Object(map[string]*Schema{"reply": {Type: "string"}}, "reply")
}

func newTestClient(t *testing.T, h http.HandlerFunc) *OpenAI {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	c := NewOpenAI("test-key", "gpt-6-luna")
	c.endpoint = server.URL
	c.retryWait = time.Millisecond
	return c
}

func TestGenerateJSONSendsStrictSchema(t *testing.T) {
	var got map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected Authorization header")
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"reply\":\"なのだ\"}"},"finish_reason":"stop"}]}`)
	})

	raw, err := c.GenerateJSON(context.Background(), "sys", "user", testSchema())
	if err != nil {
		t.Fatal(err)
	}
	if raw != `{"reply":"なのだ"}` {
		t.Fatalf("raw = %s", raw)
	}
	if got["model"] != "gpt-6-luna" || got["reasoning_effort"] != "none" {
		t.Fatalf("model/reasoning_effort = %v/%v", got["model"], got["reasoning_effort"])
	}
	if _, ok := got["max_tokens"]; ok {
		t.Fatal("deprecated max_tokens should not be sent")
	}
	format := got["response_format"].(map[string]any)["json_schema"].(map[string]any)
	if format["strict"] != true {
		t.Fatal("strict should be true")
	}
	if v, ok := format["schema"].(map[string]any)["additionalProperties"]; !ok || v != false {
		t.Fatalf("additionalProperties = %v (present=%v), want false", v, ok)
	}
}

// 期限内に次の試行を始められないときは、待たずに直前のエラーを返す。
func TestGenerateJSONStopsRetryingNearDeadline(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	c.retryWait = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	start := time.Now()
	_, err := c.GenerateJSON(ctx, "s", "u", testSchema())
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err = %v, want the last API error", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("took %v, should return without waiting", elapsed)
	}
}

func TestGenerateJSONErrors(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		wantCalls int
	}{
		{"429 is retried", 429, `{}`, maxAttempts},
		{"500 is retried", 500, `{}`, maxAttempts},
		{"400 is not retried", 400, `{}`, 1},
		{"truncated output", 200, `{"choices":[{"message":{"content":"{"},"finish_reason":"length"}]}`, 1},
		{"refusal", 200, `{"choices":[{"message":{"refusal":"no"},"finish_reason":"stop"}]}`, 1},
		{"no choices", 200, `{"choices":[]}`, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			})
			if _, err := c.GenerateJSON(context.Background(), "s", "u", testSchema()); err == nil {
				t.Fatal("expected error")
			}
			if calls != tt.wantCalls {
				t.Fatalf("calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}
