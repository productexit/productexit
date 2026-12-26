import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/export"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct DataExportTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let defaults: UserDefaults
    private let folder = FileManager.default.temporaryDirectory.appending(path: "data-export-\(UUID().uuidString)")

    init() async throws {
        session = await server.signedIn()
        defaults = try #require(UserDefaults(suiteName: "DataExportTests.\(UUID().uuidString)"))
        server[path] = .json(#"{"id":"e1","status":"queued"}"#, status: 202)
        server["\(path)/e1"] = .json(#"{"id":"e1","status":"queued"}"#, status: 202)
    }

    private func export() throws -> DataExport {
        let export = DataExport(session: session, user: try #require(session.user), defaults: defaults, folder: folder)
        export.password = "my password"
        return export
    }

    @Test func needsThePassword() async throws {
        let export = try export()
        export.password = ""
        await export.request()
        #expect(export.step == .none && export.notice == "Enter your password." && server.requests(to: path).isEmpty)
    }

    private let zip = HTTPResponse(status: 200, body: Data("PK\u{3}\u{4}zip".utf8))

    @Test func waitsForItThenHoldsAFileOnlyUntilItIsShared() async throws {
        let export = try export()
        await export.request()
        #expect(export.step == .building)
        var waits = 0
        await export.watch { _ in
            waits += 1
            if waits == 2 { server["\(path)/e1"] = zip }
        }
        guard case .ready(let file) = export.step else { Issue.record("not ready"); return }
        #expect(try Data(contentsOf: file) == zip.body)
        #expect(file.pathExtension == "zip")
        export.shared()
        #expect(export.step == .shared && !FileManager.default.fileExists(atPath: folder.path))
        export.fetchAgain()
        await export.watch { _ in }
        export.leave()
        #expect(export.step == .building && !FileManager.default.fileExists(atPath: folder.path))
    }

    @Test func leavingWhileItIsBuiltAndComingBack() async throws {
        await (try export()).request()
        let later = try export()
        #expect(later.step == .building)
        server["\(path)/e1"] = .error(404, "NOT_FOUND", "This export has expired. Request a new one.")
        await later.watch { _ in }
        #expect(later.step == .none && later.notice == "This export has expired. Request a new one.")
        #expect(try export().step == .none)
        await server.signIn("u2", to: session)
        #expect(try export().step == .none)
    }

    @Test func oneADay() async throws {
        server[path] = HTTPResponse(
            status: 429, headers: ["Retry-After": "86401"], body: Data(#"{"error":{"code":"RATE_LIMITED","message":"Too many."}}"#.utf8)
        )
        let export = try export()
        await export.request()
        #expect(export.step == .none && export.notice?.contains("25 hours") == true)
    }

    @Test func aLostConnectionKeepsTrying() async throws {
        let export = try export()
        await export.request()
        server.failure = URLError(.notConnectedToInternet)
        var notice: String?
        await export.watch { _ in
            notice = notice ?? export.notice
            server.failure = nil
            server["\(path)/e1"] = zip
        }
        #expect(notice?.hasPrefix("Still trying.") == true && export.notice == nil)
        guard case .ready = export.step else { Issue.record("not ready"); return }
        export.leave()
    }

    @Test func aFileThatCannotBeKeptStopsAndSaysSo() async throws {
        let blocked = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        try Data().write(to: blocked)
        defer { try? FileManager.default.removeItem(at: blocked) }
        let export = DataExport(session: session, user: try #require(session.user), defaults: defaults, folder: blocked.appending(path: "x"))
        export.password = "my password"
        await export.request()
        server["\(path)/e1"] = zip
        await export.watch { _ in Issue.record("it asked again") }
        #expect(export.step == .unstored && export.notice != nil)
    }
}
