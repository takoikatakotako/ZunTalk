import Foundation
import Testing
@testable import ZunTalk

@MainActor
struct LaunchViewModelTests {

    @Test func testOpenAppStoreOpensProductPage() {
        var openedURLs: [URL] = []
        let viewModel = LaunchViewModel(openURL: { openedURLs.append($0) })

        viewModel.openAppStore()

        #expect(openedURLs.map(\.absoluteString) == ["https://apps.apple.com/app/id6756733202"])
    }
}
