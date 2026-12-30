// Package llm は OpenAI API を呼ぶ薄いラッパ。
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	defaultEndpoint = "https://api.openai.com/v1/chat/completions"
	// 1試行あたりの上限。全体の期限は呼び出し側が ctx で渡す。
	attemptTimeout = 15 * time.Second
	maxAttempts    = 3
	// 推論トークンを含む出力上限。暴走時のコスト保護。
	maxCompletionTokens = 1000
)

// Schema は Structured Outputs（strict）で使う JSON スキーマのサブセット。
type Schema struct {
	Type       string             `json:"type"`
	Properties map[string]*Schema `json:"properties,omitempty"`
	Items      *Schema            `json:"items,omitempty"`
	Enum       []string           `json:"enum,omitempty"`
	Required   []string           `json:"required,omitempty"`
	// AdditionalProperties は strict モードの object で false の明示が必須。
	AdditionalProperties *bool `json:"additionalProperties,omitempty"`
}

// Object は strict モードの制約（全プロパティ required・追加プロパティ禁止）を満たす
// object スキーマを作る。required の順序は names で固定する。
func Object(properties map[string]*Schema, names ...string) *Schema {
	additional := false
	return &Schema{
		Type:                 "object",
		Properties:           properties,
		Required:             names,
		AdditionalProperties: &additional,
	}
}

// OpenAI は Chat Completions API のクライアント。
type OpenAI struct {
	apiKey     string
	model      string
	endpoint   string
	httpClient *http.Client
	retryWait  time.Duration
}

// NewOpenAI は OpenAI クライアントを生成する。
func NewOpenAI(apiKey, model string) *OpenAI {
	return &OpenAI{
		apiKey:     apiKey,
		model:      model,
		endpoint:   defaultEndpoint,
		httpClient: &http.Client{Timeout: attemptTimeout},
		retryWait:  time.Second,
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type jsonSchemaFormat struct {
	Name   string  `json:"name"`
	Strict bool    `json:"strict"`
	Schema *Schema `json:"schema"`
}

type responseFormat struct {
	Type       string           `json:"type"`
	JSONSchema jsonSchemaFormat `json:"json_schema"`
}

type chatRequest struct {
	Model               string         `json:"model"`
	Messages            []chatMessage  `json:"messages"`
	MaxCompletionTokens int            `json:"max_completion_tokens"`
	ReasoningEffort     string         `json:"reasoning_effort"`
	Temperature         float64        `json:"temperature"`
	ResponseFormat      responseFormat `json:"response_format"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
			Refusal string `json:"refusal"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

// GenerateJSON は Structured Outputs で構造を強制した JSON 文字列を生成する。
func (o *OpenAI) GenerateJSON(ctx context.Context, systemPrompt, userPrompt string, schema *Schema) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model: o.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		MaxCompletionTokens: maxCompletionTokens,
		// 音声会話の応答速度を優先して推論を切る。temperature は none のときだけ指定できる。
		ReasoningEffort: "none",
		Temperature:     0.2,
		ResponseFormat: responseFormat{
			Type:       "json_schema",
			JSONSchema: jsonSchemaFormat{Name: "output", Strict: true, Schema: schema},
		},
	})
	if err != nil {
		return "", fmt.Errorf("リクエストの生成に失敗: %w", err)
	}

	body, err := o.post(ctx, payload)
	if err != nil {
		return "", fmt.Errorf("JSON生成に失敗: %w", err)
	}

	var out chatResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("OpenAI レスポンスのパースに失敗: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", errors.New("OpenAI レスポンスに choices が無い")
	}
	choice := out.Choices[0]
	if choice.Message.Refusal != "" {
		return "", fmt.Errorf("OpenAI が応答を拒否: %s", choice.Message.Refusal)
	}
	if choice.FinishReason != "stop" {
		return "", fmt.Errorf("OpenAI の応答が途中で終了: finish_reason=%s", choice.FinishReason)
	}
	return choice.Message.Content, nil
}

// post は 429・5xx・通信エラーのときだけ間隔を空けて再試行する。
// ctx の期限までに次の試行を始められない場合は、待たずに直前のエラーを返す。
func (o *OpenAI) post(ctx context.Context, payload []byte) ([]byte, error) {
	var lastErr error
	for attempt := range maxAttempts {
		if attempt > 0 {
			wait := o.retryWait << (attempt - 1)
			if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= wait {
				break
			}
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("%w (直前のエラー: %w)", ctx.Err(), lastErr)
			case <-time.After(wait):
			}
		}
		body, retryable, err := o.postOnce(ctx, payload)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retryable || ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}

func (o *OpenAI) postOnce(ctx context.Context, payload []byte) (body []byte, retryable bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.apiKey)

	resp, err := o.httpClient.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()

	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	if resp.StatusCode != http.StatusOK {
		retryable = resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError
		return nil, retryable, fmt.Errorf("OpenAI API error (status %d): %s", resp.StatusCode, body)
	}
	return body, false, nil
}
