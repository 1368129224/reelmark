import XCTest
@testable import Reelmark

final class ReelmarkModelsTests: XCTestCase {
    func testHelperDerivationsMatchBackendConventions() {
        XCTAssertEqual(normalizeServerUrl("192.168.1.100:58097/"), "http://192.168.1.100:58097")
        XCTAssertEqual(normalizeServerUrl("https://rm.zooter.eu.org///"), "https://rm.zooter.eu.org")
        XCTAssertEqual(deriveDefaultTag("tags/走光/clip.mp4"), "走光")
        XCTAssertEqual(deriveDefaultTag("clip.mp4"), "未分类")
        XCTAssertEqual(deriveDefaultTitle("-1002265462358_11759_演示标题 (2).mp4"), "演示标题")
        XCTAssertEqual(deriveDefaultTitle("(85).mp4"), "(85)")

        var item = MediaItem(
            id: 1,
            relPath: "tags/走光/clip.mp4",
            name: "clip.mp4",
            title: "新娘伴娘",
            ext: ".mp4",
            rating: 4,
            orgTag: "走光"
        )
        XCTAssertEqual(item.organizedFileName, "4星-走光-新娘伴娘.mp4")
        item.rating = 0
        XCTAssertEqual(item.organizedFileName, "0星-走光-新娘伴娘.mp4")
    }

    func testFormattingHelpers() {
        XCTAssertEqual(formatFileSize(0), "0 B")
        XCTAssertEqual(formatFileSize(512), "512 B")
        XCTAssertEqual(formatFileSize(1536), "1.5 KB")
        XCTAssertEqual(formatDurationSec(65), "01:05")
        XCTAssertEqual(formatDurationSec(3661), "1:01:01")
    }

    func testTolerantDecodingHandlesMissingFields() throws {
        let json = #"{"id":42,"name":"demo.mp4"}"#.data(using: .utf8)!
        let item = try JSONDecoder().decode(MediaItem.self, from: json)
        XCTAssertEqual(item.id, 42)
        XCTAssertEqual(item.name, "demo.mp4")
        XCTAssertEqual(item.displayTitle, "demo")
        XCTAssertEqual(item.effectiveTag, "未分类")
        XCTAssertFalse(item.watched)
        XCTAssertEqual(item.rating, 0)
    }
}
