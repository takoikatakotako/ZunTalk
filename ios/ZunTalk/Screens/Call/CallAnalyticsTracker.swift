import Foundation

/// 1回の通話の開始・終了を計測する。終了イベントは通話ごとに1度だけ送る。
@MainActor
final class CallAnalyticsTracker {
    private let source: AnalyticsEvent.CallSource
    private let now: () -> Date
    private let logEvent: (AnalyticsEvent) -> Void

    private var connectedAt: Date?
    private var roundTrips = 0
    private var isActive = false

    init(
        mode: CallMode,
        now: @escaping () -> Date = Date.init,
        logEvent: @escaping (AnalyticsEvent) -> Void
    ) {
        source = mode == .callKit ? .scheduled : .inApp
        self.now = now
        self.logEvent = logEvent
    }

    func start(aiModel: AIModelType) {
        isActive = true
        logEvent(.callStarted(source: source, aiModel: aiModel))
    }

    /// ずんだもんが電話に出た（最初の応答を用意できた）。
    func connected() {
        connectedAt = now()
    }

    /// ユーザーの発話に1回応答した。
    func completedRoundTrip() {
        roundTrips += 1
    }

    /// ユーザーが切断した。
    func hungUp() {
        end(connectedAt == nil ? .canceled : .userHangup)
    }

    func end(_ reason: AnalyticsEvent.CallEndReason) {
        guard isActive else { return }
        isActive = false
        let duration = connectedAt.map { now().timeIntervalSince($0) } ?? 0
        logEvent(.callEnded(
            source: source,
            reason: reason,
            durationSeconds: Int(duration),
            roundTrips: roundTrips
        ))
    }
}
