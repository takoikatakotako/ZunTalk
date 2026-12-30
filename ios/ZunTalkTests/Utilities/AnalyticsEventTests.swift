import Foundation
import Testing
@testable import ZunTalk

struct AnalyticsEventTests {

    /// Firebase の制約: 名前は英字始まりの英数字と _ で40文字以内。
    @Test func testNamesAreValidForFirebase() {
        let events: [AnalyticsEvent] = [
            .onboardingCompleted, .chatStarted, .messageSent(messageCount: 1),
            .callStarted(source: .inApp, aiModel: .freeServer),
            .callEnded(source: .inApp, reason: .error, durationSeconds: 0, roundTrips: 0),
            .callScheduled(leadMinutes: 1), .callScheduleCanceled,
            .incomingCallReceived, .incomingCallAnswered, .incomingCallDeclined,
            .agentMessageSent, .agentResponded(usedCalendar: true), .agentRateLimited, .agentFailed
        ]

        let parameterNames = events.compactMap(\.parameters).flatMap(\.keys)
        for name in events.map(\.name) + parameterNames {
            #expect(name.range(of: "^[a-z][a-z0-9_]{0,39}$", options: .regularExpression) != nil, "\(name)")
        }
        #expect(Set(events.map(\.name)).count == events.count)
    }

    @Test func testCallEndedParameters() {
        let event = AnalyticsEvent.callEnded(source: .scheduled, reason: .timeLimit, durationSeconds: 125, roundTrips: 6)

        #expect(event.parameters as NSDictionary? == [
            "call_source": "scheduled", "end_reason": "time_limit", "duration_sec": 125, "round_trips": 6
        ])
    }
}
