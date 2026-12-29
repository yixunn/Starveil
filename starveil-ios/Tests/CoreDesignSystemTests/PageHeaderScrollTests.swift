@testable import CoreDesignSystem
import CoreGraphics
import XCTest

final class PageHeaderScrollTests: XCTestCase {
    func testCollapsedHeaderStaysCollapsedAtTop() {
        let next = StarveilHeaderScrollPresentation.collapsed.advancing(to: 0)
        XCTAssertEqual(next, .collapsed)
        XCTAssertEqual(next.blurProgress, 0)
    }

    func testBlurFoldsIntoBoundedSteps() {
        let light = StarveilHeaderScrollPresentation.collapsed.advancing(to: 13)
        XCTAssertEqual(light.blurStep, 1)
        let full = StarveilHeaderScrollPresentation.collapsed.advancing(to: 80)
        XCTAssertEqual(full.blurStep, 4)
        XCTAssertEqual(full.blurProgress, 1)
        let capped = StarveilHeaderScrollPresentation.collapsed.advancing(to: 999)
        XCTAssertEqual(capped.blurStep, 4)
    }

    func testTitleRevealUsesHysteresis() {
        let revealed = StarveilHeaderScrollPresentation.collapsed.advancing(to: 53)
        XCTAssertTrue(revealed.showsTitle)
        let holding = revealed.advancing(to: 48)
        XCTAssertTrue(holding.showsTitle)
        let hidden = holding.advancing(to: 40)
        XCTAssertFalse(hidden.showsTitle)
    }
}
