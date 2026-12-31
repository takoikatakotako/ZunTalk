package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/takoikatakotako/ZunTalk/backend/model"
)

func newTestRequest() *model.ChatRequest {
	return &model.ChatRequest{
		Messages: []model.Message{
			{Role: "user", Content: "こんにちは"},
		},
	}
}

func newSuccessResponse() openAIResponse {
	return openAIResponse{
		Choices: []struct {
			Message model.Message `json:"message"`
		}{
			{Message: model.Message{Role: "assistant", Content: "やっほー！"}},
		},
		Usage: struct {
			TotalTokens int `json:"total_tokens"`
		}{TotalTokens: 10},
	}
}

func newTestService(baseURL string) *OpenAIService {
	svc := NewOpenAIService("test-api-key")
	// retryClientの内部HTTPClientのTransportを差し替え
	svc.retryClient.HTTPClient.Transport = &bufferingTransport{base: &urlRewriteTransport{
		baseURL:   baseURL,
		transport: http.DefaultTransport,
	}}
	return svc
}

type urlRewriteTransport struct {
	baseURL   string
	transport http.RoundTripper
}

func (t *urlRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	newReq, _ := http.NewRequestWithContext(req.Context(), req.Method, t.baseURL+"/", req.Body)
	newReq.Header = req.Header
	return t.transport.RoundTrip(newReq)
}

func TestCreateChatCompletion_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(newSuccessResponse())
	}))
	defer server.Close()

	resp, err := newTestService(server.URL).CreateChatCompletion(context.Background(), newTestRequest())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Message.Content != "やっほー！" {
		t.Errorf("expected 'やっほー！', got '%s'", resp.Message.Content)
	}
}

// 公開済みアプリが送ってくる旧モデル名は無視し、サーバー側のモデルを使う。
func TestCreateChatCompletion_IgnoresRequestedModel(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		json.NewEncoder(w).Encode(newSuccessResponse())
	}))
	defer server.Close()

	req := newTestRequest()
	req.Model = "gpt-4o-mini"
	req.MaxTokens = 300
	if _, err := newTestService(server.URL).CreateChatCompletion(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got["model"] != "gpt-6-luna" {
		t.Errorf("model = %v, want gpt-6-luna", got["model"])
	}
	if got["max_completion_tokens"] != float64(300) {
		t.Errorf("max_completion_tokens = %v, want 300", got["max_completion_tokens"])
	}
	if _, ok := got["max_tokens"]; ok {
		t.Error("deprecated max_tokens should not be sent")
	}
}

// チャット画面の最初の一言の要求にだけ、挨拶を促す指示を加える。
func TestCreateChatCompletion_AddsGreetingInstruction(t *testing.T) {
	system := func(content string) model.Message { return model.Message{Role: "system", Content: content} }
	chat := system(chatSystemPrompt)
	call := system(`あなたはずんだの妖精のずんだもんです。語尾に「なのだ」をつけ、親しみやすく楽しい口調で話してください。
今は電話がかかってきて受け取ったところから会話を始めます。
最初のセリフは必ず「電話を受けた感のある挨拶」にしてください。
例: 「もしもし〜？ずんだもんなのだ！」、「は〜い、ずんだもんなのだ！」、「お電話ありがとうなのだ！」など。
例を参考にしつつ、毎回少し違う言い回しにしてください。
暴力的・攻撃的・不快な発言はしないでください。`)
	custom := system("挨拶を省略して本題から始めてください。")
	user := model.Message{Role: "user", Content: "こんにちは"}

	tests := []struct {
		name string
		in   []model.Message
		want []model.Message
	}{
		{"チャットの最初の一言", []model.Message{chat}, []model.Message{chat, system(greetingInstruction)}},
		{"チャットの2回目以降", []model.Message{chat, user}, []model.Message{chat, user}},
		{"電話の最初の一言", []model.Message{call}, []model.Message{call}},
		{"任意の system 指示", []model.Message{custom}, []model.Message{custom}},
		{"チャットの設定文に別の指示を追加", []model.Message{chat, custom}, []model.Message{chat, custom}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got openAIRequest
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Error(err)
				}
				json.NewEncoder(w).Encode(newSuccessResponse())
			}))
			defer server.Close()

			if _, err := newTestService(server.URL).CreateChatCompletion(context.Background(), &model.ChatRequest{Messages: tt.in}); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(got.Messages, tt.want) {
				t.Errorf("messages = %+v, want %+v", got.Messages, tt.want)
			}
		})
	}
}

func TestCreateChatCompletion_RetryOn429(t *testing.T) {
	var callCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if callCount.Add(1) <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"error": "rate limited"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(newSuccessResponse())
	}))
	defer server.Close()

	resp, err := newTestService(server.URL).CreateChatCompletion(context.Background(), newTestRequest())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Message.Content != "やっほー！" {
		t.Errorf("expected 'やっほー！', got '%s'", resp.Message.Content)
	}
	if callCount.Load() != 3 {
		t.Errorf("expected 3 calls, got %d", callCount.Load())
	}
}

func TestCreateChatCompletion_RetryOn500(t *testing.T) {
	var callCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if callCount.Add(1) <= 1 {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error": "internal server error"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(newSuccessResponse())
	}))
	defer server.Close()

	resp, err := newTestService(server.URL).CreateChatCompletion(context.Background(), newTestRequest())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected response, got nil")
	}
	if callCount.Load() != 2 {
		t.Errorf("expected 2 calls, got %d", callCount.Load())
	}
}

func TestCreateChatCompletion_NoRetryOn400(t *testing.T) {
	var callCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "bad request"}`))
	}))
	defer server.Close()

	_, err := newTestService(server.URL).CreateChatCompletion(context.Background(), newTestRequest())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if callCount.Load() != 1 {
		t.Errorf("expected 1 call (no retry), got %d", callCount.Load())
	}
}

func TestCreateChatCompletion_NoRetryOn401(t *testing.T) {
	var callCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "unauthorized"}`))
	}))
	defer server.Close()

	_, err := newTestService(server.URL).CreateChatCompletion(context.Background(), newTestRequest())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if callCount.Load() != 1 {
		t.Errorf("expected 1 call (no retry), got %d", callCount.Load())
	}
}

// ヘッダーを受信したあとに本文が止まった場合も再試行する。
func TestCreateChatCompletion_RetryOnBodyTimeout(t *testing.T) {
	var callCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if callCount.Add(1) == 1 {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		json.NewEncoder(w).Encode(newSuccessResponse())
	}))
	defer server.Close()

	svc := newTestService(server.URL)
	svc.retryClient.HTTPClient.Timeout = 300 * time.Millisecond
	svc.retryClient.RetryWaitMin = time.Millisecond

	resp, err := svc.CreateChatCompletion(context.Background(), newTestRequest())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Message.Content != "やっほー！" {
		t.Errorf("expected 'やっほー！', got '%s'", resp.Message.Content)
	}
	if callCount.Load() != 2 {
		t.Errorf("expected 2 calls, got %d", callCount.Load())
	}
}

// 429 の本文が止まっても、Retry-After に従って待つ（通常の間隔で再送しない）。
func TestCreateChatCompletion_KeepsRetryAfterWhenBodyStalls(t *testing.T) {
	var callCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()

	svc := newTestService(server.URL)
	svc.timeout = time.Second
	svc.retryClient.HTTPClient.Timeout = 100 * time.Millisecond
	svc.retryClient.RetryWaitMin = time.Millisecond

	_, err := svc.CreateChatCompletion(context.Background(), newTestRequest())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if callCount.Load() != 1 {
		t.Errorf("expected 1 call, got %d", callCount.Load())
	}
}

// 再試行の待機中でも、全体の期限でエラーを返す。
func TestCreateChatCompletion_StopsAtTimeout(t *testing.T) {
	var callCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	svc := newTestService(server.URL)
	svc.timeout = 200 * time.Millisecond

	start := time.Now()
	_, err := svc.CreateChatCompletion(context.Background(), newTestRequest())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("took %v, want about %v", elapsed, svc.timeout)
	}
	if callCount.Load() != 1 {
		t.Errorf("expected 1 call, got %d", callCount.Load())
	}
}

func TestOpenAIRetryPolicy(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantRetry  bool
	}{
		{"429 should retry", http.StatusTooManyRequests, true},
		{"500 should retry", http.StatusInternalServerError, true},
		{"502 should retry", http.StatusBadGateway, true},
		{"503 should retry", http.StatusServiceUnavailable, true},
		{"504 should retry", http.StatusGatewayTimeout, true},
		{"400 should not retry", http.StatusBadRequest, false},
		{"401 should not retry", http.StatusUnauthorized, false},
		{"403 should not retry", http.StatusForbidden, false},
		{"200 should not retry", http.StatusOK, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &http.Response{StatusCode: tt.statusCode}
			retry, _ := openAIRetryPolicy(context.Background(), resp, nil)
			if retry != tt.wantRetry {
				t.Errorf("got retry=%v, want %v", retry, tt.wantRetry)
			}
		})
	}

	t.Run("canceled context should not retry", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if retry, _ := openAIRetryPolicy(ctx, nil, fmt.Errorf("connection refused")); retry {
			t.Error("expected no retry after context is canceled")
		}
	})

	t.Run("network error should retry", func(t *testing.T) {
		retry, _ := openAIRetryPolicy(context.Background(), nil, fmt.Errorf("connection refused"))
		if !retry {
			t.Error("expected retry on network error")
		}
	})
}
