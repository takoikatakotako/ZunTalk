package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

const (
	// lambdaContextHeader は Lambda Web Adapter が付与する Lambda の実行コンテキスト（JSON）。
	lambdaContextHeader = "x-amzn-lambda-context"
	// lambdaResponseMargin はエラー応答を返し終えるために残しておく時間。
	lambdaResponseMargin = 2 * time.Second
)

// withLambdaDeadline は Lambda の実行期限から余裕を引いた期限を context に設定する。
// ヘッダーが無い・不正な場合（ローカル実行など）は期限を設定しない。
func withLambdaDeadline(r *http.Request) (context.Context, context.CancelFunc) {
	var lambdaContext struct {
		// DeadlineMs は実行期限（Unix ミリ秒）。
		DeadlineMs int64 `json:"deadline"`
	}
	err := json.Unmarshal([]byte(r.Header.Get(lambdaContextHeader)), &lambdaContext)
	if err != nil || lambdaContext.DeadlineMs <= 0 {
		return context.WithCancel(r.Context())
	}
	return context.WithDeadline(r.Context(), time.UnixMilli(lambdaContext.DeadlineMs).Add(-lambdaResponseMargin))
}
