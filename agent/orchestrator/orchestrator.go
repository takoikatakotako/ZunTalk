// Package orchestrator はずんだもんエージェントの司令塔。
//
// サーバー側は AI のオーケストレーション（planner と responder）のみを担う。
// カレンダーの実際の読み取りは端末(iOS)が EventKit で行うため、
// ここには実行ワーカー（ツールの API クライアント）は存在しない。
package orchestrator

import "github.com/takoikatakotako/ZunTalk/agent/llm"

// Orchestrator は planner / responder をまとめる。
type Orchestrator struct {
	llm *llm.OpenAI
}

// New は Orchestrator を生成する。
func New(client *llm.OpenAI) *Orchestrator {
	return &Orchestrator{llm: client}
}
