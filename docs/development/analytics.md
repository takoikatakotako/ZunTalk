# 利用状況の計測

iOS アプリの利用状況を Firebase Analytics で計測する。イベントは `ios/ZunTalk/Utilities/AnalyticsEvent.swift` で定義し、`AnalyticsManager.log(_:)` で送る。

## 方針

- 送るのは**回数・時間・種別だけ**。会話や予定の内容、端末 ID などは送らない
- イベントを追加・変更したら、この一覧も更新する

## イベント一覧

| イベント | タイミング | パラメータ |
|---|---|---|
| `onboarding_completed` | 初回説明の完了 | - |
| `chat_started` | テキストチャットの開始 | - |
| `message_sent` | チャットの送信 | `message_count` |
| `call_started` | 通話の開始 | `call_source`, `ai_model` |
| `call_ended` | 通話の終了（1 通話に 1 回） | `call_source`, `end_reason`, `duration_sec`, `round_trips` |
| `call_scheduled` | 電話予約の作成 | `lead_minutes`（何分後の予約か） |
| `call_schedule_canceled` | 予約のキャンセル | - |
| `incoming_call_received` | 着信画面の表示 | - |
| `incoming_call_answered` | 着信への応答 | - |
| `incoming_call_declined` | 応答前の拒否 | - |
| `agent_message_sent` | エージェントへの送信（自動の挨拶は除く） | - |
| `agent_responded` | エージェントの応答 | `used_calendar` |
| `agent_rate_limited` | 1 日の回数上限に到達 | - |
| `agent_failed` | エージェントのエラー | - |

### パラメータの値

- `call_source`: `in_app`（アプリから発信） / `scheduled`（予約した電話）
- `ai_model`: `free_server` / `foundation_models`。設定値ではなく、実際に使ったモデル
- `used_calendar`: `yes`（カレンダーを読めた） / `no`（使っていない、またはアクセス拒否などで失敗）
- `end_reason`: `canceled`（つながる前に切断） / `user_hangup` / `time_limit` / `no_input` / `system_reset`（CallKit のリセット） / `error`
- `duration_sec`: つながってから終了が決まるまでの秒数。ずんだもんからの終了の挨拶は含まない

## Firebase 側の設定

パラメータをレポートで使うには、Google アナリティクスの「カスタム定義」に登録する。`call_source` / `ai_model` / `end_reason` / `used_calendar` はディメンション、`duration_sec` / `round_trips` / `lead_minutes` は指標にする。登録前のデータには反映されない。

Development ビルドの Firebase 設定は Analytics が無効のため、イベントの確認には注意が必要。
