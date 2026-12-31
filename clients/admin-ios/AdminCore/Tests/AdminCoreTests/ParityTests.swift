import Foundation
import Testing

/// The app must do whatever the web admin can. This reads the API contract and the app's own source.
struct ParityTests {
    private static let root = URL(filePath: #filePath).deletingLastPathComponent().appending(path: "../../../../..").standardizedFileURL

    /// The web admin has no screen for these either.
    private static let excluded: Set<String> = [
        "POST /api/v1/admin/users/{}/mfa/reset", "POST /api/v1/admin/deals/agreements/reissue", "POST /api/v1/admin/service-requests/{}/cancel",
    ]

    /// Designing emails needs a wide screen and a live preview, so it is done on the web. The app edits the text of the others.
    private static let webOnly: Set<String> = [
        "GET /api/v1/admin/email-design", "PUT /api/v1/admin/email-design", "DELETE /api/v1/admin/email-design",
        "POST /api/v1/admin/email-design/preview", "POST /api/v1/admin/email-design/test", "POST /api/v1/admin/email-images",
    ]

    private static func swift(in folder: String) throws -> String {
        let files = FileManager.default.enumerator(at: root.appending(path: folder), includingPropertiesForKeys: nil)!.compactMap { $0 as? URL }.filter { $0.pathExtension == "swift" }
        #expect(files.count > 10)
        return try files.map { try String(contentsOf: $0, encoding: .utf8) }.joined(separator: "\n")
    }

    /// "GET /api/v1/admin/users/{}" for every admin operation in openapi.yaml.
    static func contract() throws -> Set<String> {
        let yaml = try String(contentsOf: root.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        var path = "", found: Set<String> = []
        for line in yaml.split(separator: "\n") {
            if let match = line.wholeMatch(of: /\ \ (\/\S+):\s*/) { path = String(match.1) }
            else if line.first != " " { path = "" }
            else if path.hasPrefix("/api/v1/admin/"), let match = line.firstMatch(of: /^\ {4}(get|post|put|patch|delete):/) {
                found.insert("\(match.1.uppercased()) \(path.replacing(/\{[^}]+\}/, with: "{}"))")
            }
        }
        return found
    }

    @Test func everyAdminEndpointIsCalled() async throws {
        let contract = try Self.contract()
        #expect(contract.count > 100)
        #expect(Self.excluded.union(Self.webOnly).isSubset(of: contract))
        let called = try await EveryCall.record()
        let missing = contract.subtracting(called).subtracting(Self.excluded).subtracting(Self.webOnly)
        #expect(missing.isEmpty, "Not in the app: \(missing.sorted())")
        let unknown = called.filter { $0.contains("/admin/") }.subtracting(contract)
        #expect(unknown.isEmpty, "Not in the API: \(unknown.sorted())")
    }

    @Test func everySectionHasAScreen() throws {
        let app = try Self.swift(in: "clients/admin-ios/ProductExitAdmin")
        #expect(!app.contains("Coming in this update") && !app.contains("Not built yet"))
    }
}
