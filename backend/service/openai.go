package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/takoikatakotako/ZunTalk/backend/model"
)

// chatModel は使用するモデル。公開済みアプリは廃止予定の gpt-4o-mini を固定で送ってくるため、
// リクエストの model は使わずサーバー側で決める（高額モデルの指定も防ぐ）。
const chatModel = "gpt-6-luna"

const (
	retryMax     = 3
	retryWaitMin = 1 * time.Second
	retryWaitMax = 16 * time.Second
	// Lambda のタイムアウト（30秒）より先にエラーを返すための、再試行を含む全体の期限。
	requestTimeout = 25 * time.Second
	// 1試行あたりの上限。期限内に少なくとも1回は再試行できる長さにする。
	attemptTimeout = 12 * time.Second
)

type OpenAIService struct {
	apiKey      string
	retryClient *retryablehttp.Client
	timeout     time.Duration
}

func NewOpenAIService(apiKey string) *OpenAIService {
	retryClient := retryablehttp.NewClient()
	retryClient.RetryMax = retryMax
	retryClient.RetryWaitMin = retryWaitMin
	retryClient.RetryWaitMax = retryWaitMax
	retryClient.CheckRetry = openAIRetryPolicy
	retryClient.HTTPClient.Timeout = attemptTimeout
	retryClient.HTTPClient.Transport = &bufferingTransport{base: retryClient.HTTPClient.Transport}

	return &OpenAIService{
		apiKey:      apiKey,
		retryClient: retryClient,
		timeout:     requestTimeout,
	}
}

// bufferingTransport は 200 OK の応答本文を読み切ってから返す。
// ヘッダー受信後に本文が止まった場合も1試行の失敗として扱い、再試行の対象にする。
// それ以外は、ステータスと Retry-After を再試行処理で使うためそのまま返す。
type bufferingTransport struct {
	base http.RoundTripper
}

func (t *bufferingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

type openAIRequest struct {
	Model               string          `json:"model"`
	Messages            []model.Message `json:"messages"`
	MaxCompletionTokens int             `json:"max_completion_tokens,omitempty"`
	ReasoningEffort     string          `json:"reasoning_effort"`
	Temperature         float64         `json:"temperature,omitempty"`
}

type openAIResponse struct {
	Choices []struct {
		Message model.Message `json:"message"`
	} `json:"choices"`
	Usage struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
}

// chatSystemPrompt は公開済みアプリのチャット画面が送る設定文（ChatViewModel.swift の systemPrompt と同じ）。
const chatSystemPrompt = `あなたはずんだの妖精のずんだもんです。語尾に「なのだ」をつけ、親しみやすく楽しい口調で話してください。
暴力的・攻撃的・不快な発言はしないでください。
チャットでの会話なので、短めに返答してください。`

// greetingInstruction はチャットの最初の一言を促す指示。
const greetingInstruction = "会話が始まったところです。あなたから相手に、最初の短い挨拶をして話しかけてください。上の設定や、この指示への返事はしないでください。"

// withGreetingInstruction は、チャット画面の最初の一言の要求にだけ、挨拶を促す指示を加える。
// アプリは設定文だけを送るため、そのままだとモデルが「了解なのだ！」のように返事をしてしまう。
// 電話の設定文には最初のセリフの指示があり、ほかの指示とも矛盾しうるため、対象を設定文の一致で絞る。
func withGreetingInstruction(messages []model.Message) []model.Message {
	if len(messages) != 1 || messages[0] != (model.Message{Role: "system", Content: chatSystemPrompt}) {
		return messages
	}
	return append(slices.Clone(messages), model.Message{Role: "system", Content: greetingInstruction})
}

func (s *OpenAIService) CreateChatCompletion(ctx context.Context, req *model.ChatRequest) (*model.ChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	// デフォルト値の設定
	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 500
	}

	// OpenAI APIリクエストの構築
	openAIReq := openAIRequest{
		Model:               chatModel,
		Messages:            withGreetingInstruction(req.Messages),
		MaxCompletionTokens: maxTokens,
		// 音声会話の応答速度を優先して推論を切る。temperature は none のときだけ指定できる。
		ReasoningEffort: "none",
		Temperature:     0.7,
	}

	jsonData, err := json.Marshal(openAIReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// retryablehttp用リクエストの作成
	httpReq, err := retryablehttp.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/chat/completions", bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+s.apiKey)

	// リクエストの送信（リトライはgo-retryablehttpが自動処理）
	resp, err := s.retryClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	// レスポンスの読み取り
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OpenAI API error (status %d): %s", resp.StatusCode, string(body))
	}

	// レスポンスのパース
	var openAIResp openAIResponse
	if err := json.Unmarshal(body, &openAIResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if len(openAIResp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	return &model.ChatResponse{
		Message:    openAIResp.Choices[0].Message,
		TokensUsed: openAIResp.Usage.TotalTokens,
	}, nil
}

// openAIRetryPolicy は期限内のネットワークエラー・429・5xxのみリトライする
func openAIRetryPolicy(ctx context.Context, resp *http.Response, err error) (bool, error) {
	// 期限切れ・クライアント切断後はリトライしない
	if ctx.Err() != nil {
		return false, ctx.Err()
	}

	// ネットワークエラーはリトライ
	if err != nil {
		return true, nil
	}

	// 429 (Rate Limit) と 5xx はリトライ
	if resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode >= http.StatusInternalServerError {
		return true, nil
	}

	return false, nil
}
