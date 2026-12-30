import Foundation
import Testing
@testable import ZunTalk

@MainActor
struct ScheduleCallViewModelTests {

    @Test func testScheduleAndCancelAreLogged() async {
        var events: [AnalyticsEvent] = []
        let viewModel = ScheduleCallViewModel(repository: MockCallScheduleRepository()) { events.append($0) }
        viewModel.selectedDate = Date().addingTimeInterval(60 * 60)

        await viewModel.scheduleCall()
        await viewModel.cancelCall(viewModel.calls[0])

        #expect(events == [.callScheduled(leadMinutes: 60), .callScheduleCanceled])
    }

    @Test func testFailedScheduleIsNotLogged() async {
        var events: [AnalyticsEvent] = []
        let viewModel = ScheduleCallViewModel(repository: MockCallScheduleRepository(shouldThrow: true)) { events.append($0) }

        await viewModel.scheduleCall()

        #expect(events.isEmpty)
        #expect(viewModel.errorMessage != nil)
    }
}

private struct MockCallScheduleRepository: CallScheduleRepository {
    var shouldThrow = false

    func registerDevice(voipToken: String) async throws {}

    func scheduleCall(at date: Date) async throws -> ScheduledCall {
        if shouldThrow { throw URLError(.badServerResponse) }
        return ScheduledCall(
            id: "call-1",
            deviceId: "device-1",
            scheduledAt: ISO8601DateFormatter().string(from: date),
            status: "scheduled"
        )
    }

    func fetchCalls() async throws -> [ScheduledCall] { [] }
    func cancelCall(id: String) async throws {}
}
