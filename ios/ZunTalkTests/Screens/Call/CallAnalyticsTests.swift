import Foundation
import Testing
@testable import ZunTalk

@MainActor
struct CallAnalyticsTests {

    // MARK: - CallAnalyticsTracker

    @Test func testHangupAfterConversation() {
        var events: [AnalyticsEvent] = []
        var now = Date(timeIntervalSince1970: 0)
        let tracker = CallAnalyticsTracker(mode: .callKit, now: { now }, logEvent: { events.append($0) })

        tracker.start(aiModel: .freeServer)
        now.addTimeInterval(5) // 呼び出し中の時間は通話時間に含めない
        tracker.connected()
        tracker.completedRoundTrip()
        tracker.completedRoundTrip()
        now.addTimeInterval(42.9)
        tracker.hungUp()

        #expect(events == [
            .callStarted(source: .scheduled, aiModel: .freeServer),
            .callEnded(source: .scheduled, reason: .userHangup, durationSeconds: 42, roundTrips: 2)
        ])
    }

    /// ずんだもん側から終わった通話の画面を閉じても、終了を二重に数えない。
    @Test func testEndIsLoggedOnlyOnce() {
        var events: [AnalyticsEvent] = []
        let tracker = CallAnalyticsTracker(mode: .simulated, logEvent: { events.append($0) })

        tracker.start(aiModel: .freeServer)
        tracker.connected()
        tracker.end(.timeLimit)
        tracker.hungUp()

        #expect(events.count == 2)
        #expect(events.last == .callEnded(source: .inApp, reason: .timeLimit, durationSeconds: 0, roundTrips: 0))
    }

    // MARK: - CallViewModel

    @Test func testDismissBeforeConnectedIsCanceled() {
        var events: [AnalyticsEvent] = []
        let viewModel = CallViewModel(
            voicevoxRepository: StubTextToSpeechRepository(),
            textGenerationRepository: StubTextGenerationRepository(),
            logEvent: { events.append($0) }
        )

        viewModel.onAppear()
        viewModel.requestDismiss()

        // ai_model は設定値ではなく、実際に使うリポジトリの種別になる
        #expect(events == [
            .callStarted(source: .inApp, aiModel: .foundationModels),
            .callEnded(source: .inApp, reason: .canceled, durationSeconds: 0, roundTrips: 0)
        ])
    }

    @Test(arguments: [
        (CallKitManager.EndCause.providerReset, AnalyticsEvent.CallEndReason.systemReset),
        (.endAction, .canceled)
    ])
    func testSystemEndCause(cause: CallKitManager.EndCause, reason: AnalyticsEvent.CallEndReason) {
        var events: [AnalyticsEvent] = []
        let viewModel = CallViewModel(
            voicevoxRepository: StubTextToSpeechRepository(),
            textGenerationRepository: StubTextGenerationRepository(),
            logEvent: { events.append($0) }
        )

        viewModel.onAppear()
        viewModel.handleSystemEndCall(cause)

        #expect(events.count == 2)
        #expect(events.last == .callEnded(source: .inApp, reason: reason, durationSeconds: 0, roundTrips: 0))
        #expect(viewModel.shouldDismiss)
    }

    @Test func testSetupFailureIsLoggedAsError() async throws {
        var events: [AnalyticsEvent] = []
        let viewModel = CallViewModel(
            voicevoxRepository: StubTextToSpeechRepository(shouldThrow: true),
            textGenerationRepository: StubTextGenerationRepository(),
            logEvent: { events.append($0) }
        )

        viewModel.onAppear()
        for _ in 0..<200 where events.count < 2 {
            try await Task.sleep(for: .milliseconds(50))
        }
        viewModel.requestDismiss()

        #expect(events.count == 2)
        #expect(events.last == .callEnded(source: .inApp, reason: .error, durationSeconds: 0, roundTrips: 0))
    }
}

private struct StubTextToSpeechRepository: TextToSpeechRepository {
    var shouldThrow = false

    func installVoicevox() async throws {
        if shouldThrow { throw URLError(.cannotOpenFile) }
    }
    func setupSynthesizer() throws {}
    func synthesize(text: String) async throws -> Data { Data() }
    func cleanupSynthesizer() {}
}

private struct StubTextGenerationRepository: TextGenerationRepository {
    let modelType = AIModelType.foundationModels
    func generateResponse(inputs: [ChatMessage]) async throws -> String { "テストなのだ" }
}
