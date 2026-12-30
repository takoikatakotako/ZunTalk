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

    @Test(arguments: [
        ("calendar", nil, "yes"),
        ("calendar", "アクセス拒否", "no"),
        ("unknown", nil, "no")
    ] as [(String, String?, String)])
    func testUsedCalendarReflectsToolResult(capability: String, error: String?, expected: String) {
        let result = AgentRunResult(
            reply: "",
            emotion: nil,
            plan: [AgentPlanStep(capability: "calendar", query: "", reason: nil)],
            results: [AgentStepResult(capability: capability, query: nil, content: "", error: error)]
        )

        let event = AnalyticsEvent.agentResponded(usedCalendar: result.usedCalendar)

        #expect(event.parameters?["used_calendar"] as? String == expected)
    }
}
