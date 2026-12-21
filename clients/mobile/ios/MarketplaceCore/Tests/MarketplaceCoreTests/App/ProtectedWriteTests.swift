import Foundation
import Testing
@testable import MarketplaceCore

@Suite struct ProtectedWriteTests {
    /// Protected writes must work where the tests run (macOS refuses `.completeFileProtection` to a plain process).
    @Test func aProtectedWriteSucceedsHere() throws {
        let url = FileManager.default.temporaryDirectory.appending(path: "protected-write-\(UUID().uuidString).txt")
        defer { try? FileManager.default.removeItem(at: url) }
        try Data("hello".utf8).write(to: url, options: ProtectedWrite.options)
        #expect(try Data(contentsOf: url) == Data("hello".utf8))
        let other = url.appendingPathExtension("2")
        defer { try? FileManager.default.removeItem(at: other) }
        try Data("x".utf8).write(to: other, options: ProtectedWrite.options(.withoutOverwriting))
        #expect(throws: (any Error).self) { try Data("y".utf8).write(to: other, options: ProtectedWrite.options(.withoutOverwriting)) }
        #if os(iOS)
        #expect(ProtectedWrite.options.contains(.completeFileProtection))
        #else
        #expect(!ProtectedWrite.options.contains(.completeFileProtection))
        #endif
        #expect(ProtectedWrite.options.contains(.atomic))
    }
}
