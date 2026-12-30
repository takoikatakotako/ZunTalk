import Foundation

/// Firebase Analytics に送るイベント。
///
/// 送るのは回数・時間・種別だけ。会話や予定の内容、端末IDなどの自由入力や識別子は
/// パラメータに入れないこと（一覧は docs/development/analytics.md）。
enum AnalyticsEvent: Equatable {
    // オンボーディング・チャット
    case onboardingCompleted
    case chatStarted
    case messageSent(messageCount: Int)

    // 通話
    case callStarted(source: CallSource, aiModel: AIModelType)
    case callEnded(source: CallSource, reason: CallEndReason, durationSeconds: Int, roundTrips: Int)

    // 電話予約・着信
    case callScheduled(leadMinutes: Int)
    case callScheduleCanceled
    case incomingCallReceived
    case incomingCallAnswered
    case incomingCallDeclined

    // エージェント
    case agentMessageSent
    case agentResponded(usedCalendar: Bool)
    case agentRateLimited
    case agentFailed

    enum CallSource: String {
        /// 連絡先画面からの発信。
        case inApp = "in_app"
        /// 予約した電話への応答。
        case scheduled
    }

    enum CallEndReason: String {
        /// つながる前にユーザーが切った。
        case canceled
        /// 会話中にユーザーが切った。
        case userHangup = "user_hangup"
        /// 会話時間の上限に達した。
        case timeLimit = "time_limit"
        /// ユーザーの声を聞き取れなかった。
        case noInput = "no_input"
        /// CallKit のリセットでシステムに終了された。
        case systemReset = "system_reset"
        case error
    }

    var name: String {
        switch self {
        case .onboardingCompleted: return "onboarding_completed"
        case .chatStarted: return "chat_started"
        case .messageSent: return "message_sent"
        case .callStarted: return "call_started"
        case .callEnded: return "call_ended"
        case .callScheduled: return "call_scheduled"
        case .callScheduleCanceled: return "call_schedule_canceled"
        case .incomingCallReceived: return "incoming_call_received"
        case .incomingCallAnswered: return "incoming_call_answered"
        case .incomingCallDeclined: return "incoming_call_declined"
        case .agentMessageSent: return "agent_message_sent"
        case .agentResponded: return "agent_responded"
        case .agentRateLimited: return "agent_rate_limited"
        case .agentFailed: return "agent_failed"
        }
    }

    var parameters: [String: Any]? {
        switch self {
        case .messageSent(let messageCount):
            return ["message_count": messageCount]
        case .callStarted(let source, let aiModel):
            return ["call_source": source.rawValue, "ai_model": aiModel.rawValue]
        case .callEnded(let source, let reason, let durationSeconds, let roundTrips):
            return [
                "call_source": source.rawValue,
                "end_reason": reason.rawValue,
                "duration_sec": durationSeconds,
                "round_trips": roundTrips
            ]
        case .callScheduled(let leadMinutes):
            return ["lead_minutes": leadMinutes]
        case .agentResponded(let usedCalendar):
            // GA4 はアプリイベントの整数をカスタムディメンションとして扱えないため文字列で送る
            return ["used_calendar": usedCalendar ? "yes" : "no"]
        default:
            return nil
        }
    }
}
