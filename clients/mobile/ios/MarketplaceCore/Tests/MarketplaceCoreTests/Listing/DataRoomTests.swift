import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

// data-room.json: Formwell's room as Marcus saw it after Priya approved his NDA, with "Financials" (a PDF) shared
// after an NDA and "Metrics" (a CSV) shared view only.

private let formwell = "20000002-0000-4000-8000-000000000002"
private let roomPath = "/api/v1/listings/\(formwell)/data-room"
private let pdf = "eea9f43d-c190-45d4-ad87-3aefd65fc11d"
private let csv = "82d378ca-7d18-42a6-bffc-21647845e9fa"
private let financials = "67de267d-3995-4cef-91b0-745221555935"

private extension FakeServer {
    static func withRoom() throws -> FakeServer {
        let server = FakeServer()
        server[roomPath] = HTTPResponse(status: 200, body: try fixture("data-room"))
        return server
    }

    func roomWithQuestion(status: String) throws -> HTTPResponse {
        let room = String(decoding: try fixture("data-room"), as: UTF8.self).replacing(
            #""questions":[]"#,
            with: #""questions":[{"id":"q1","dealId":"d1","askedBy":"u1","askerName":"Marcus","folderId":null,"folderName":"","#
                + #""question":"Churn by plan?","answer":"","answeredAt":null,"status":"\#(status)","#
                + #""createdAt":"2026-12-21T10:20:00-07:00","files":[]}]"#
        ).replacing(#""canAsk":false"#, with: #""canAsk":true"#)
        return .json(room)
    }
}

@MainActor
private func loadedRoom(_ server: FakeServer) async -> DataRoom {
    let room = DataRoom(listingID: formwell, client: server.session().client)
    await room.load()
    return room
}

@MainActor
@Suite struct DataRoomTests {
    @Test func theRoomListsWhatIsShared() async throws {
        let room = await loadedRoom(try .withRoom())
        #expect(room.folders.map(\.name) == ["Financials", "Metrics"])
        #expect(room.folders.map(\.accessLabel) == ["After an NDA", "After an NDA"])
        #expect(room.files(in: financials).map(\.name) == ["pl.pdf"])
        #expect(room.room?.canAsk == false)
        #expect(room.room?.questions.isEmpty == true)
    }

    /// A view-only folder's files can be read, never shared or saved.
    @Test func viewOnlyFilesHaveNoShare() async throws {
        let room = await loadedRoom(try .withRoom())
        #expect(room.folders.map(\.viewOnly) == [false, true])
        #expect(room.canShare(fileID: pdf))
        #expect(!room.canShare(fileID: csv))
        #expect(!room.canShare(fileID: "not-in-the-room"))
        #expect(DataRoom.viewOnlyText.contains("a deterrent, not a lock"))
    }

    /// Nothing shared with them, or the listing went: no section.
    @Test func aRoomThatIsNotThereShowsNothing() async throws {
        let server = FakeServer()
        server[roomPath] = .error(404, "NOT_FOUND", "Data room not found.")
        let room = await loadedRoom(server)
        #expect(room.state == .absent)

        let shown = try FakeServer.withRoom()
        let later = await loadedRoom(shown)
        shown[roomPath] = .error(404, "NOT_FOUND", "Data room not found.")
        await later.load()
        #expect(later.state == .absent)
    }

    @Test func aFailedReloadKeepsTheRoom() async throws {
        let server = try FakeServer.withRoom()
        let room = await loadedRoom(server)
        server[roomPath] = .error(500, "INTERNAL", "Something went wrong on our side.")
        await room.load()
        #expect(room.folders.count == 2)
        #expect(room.reloadError == "Something went wrong on our side.")

        let fresh = DataRoom(listingID: formwell, client: server.session().client)
        await fresh.load()
        #expect(fresh.state == .failed(message: "Something went wrong on our side."))
    }

    @Test func questionsAreAtMost4000Characters() async throws {
        let server = try FakeServer.withRoom()
        let room = await loadedRoom(server)
        let path = roomPath + "/questions"
        #expect(!(await room.ask(question: "   \n ", folderID: nil)))
        #expect(room.questionProblem == "Type your question.")
        #expect(!(await room.ask(question: String(repeating: "é", count: 4001), folderID: nil)))
        #expect(room.questionProblem == "Use at most 4,000 characters.")
        #expect(server.requests(to: path).isEmpty)

        server.answer("POST \(path)", with: try server.roomWithQuestion(status: "open"))
        #expect(await room.ask(question: String(repeating: "é", count: 4000), folderID: nil))
        #expect(room.questionProblem == nil)
        #expect(server.bodies(to: path).last?.keys.sorted() == ["question"]) // the whole room: no folder
        #expect(await room.ask(question: "  Churn by plan?  ", folderID: financials.uppercased()))
        let body = try #require(server.bodies(to: path).last)
        #expect(body["question"] as? String == "Churn by plan?")
        #expect(body["folderId"] as? String == financials)
        #expect(room.room?.questions.map(\.question) == ["Churn by plan?"])
    }

    /// Before diligence the server refuses a question: its reason goes on the field.
    @Test func aRefusedQuestionSaysWhyOnTheField() async throws {
        let server = try FakeServer.withRoom()
        let room = await loadedRoom(server)
        let message = "You can ask due-diligence questions once a letter of intent is signed and diligence is underway."
        server.answer("POST \(roomPath)/questions", with: .error(400, "VALIDATION_FAILED", message))
        #expect(!(await room.ask(question: "Hi?", folderID: nil)))
        #expect(room.questionProblem == message)
        server.answer("POST \(roomPath)/questions", with: .error(403, "USER_BLOCKED", "You can't contact this person."))
        #expect(!(await room.ask(question: "Hi?", folderID: nil)))
        #expect(room.notice == "You can't contact this person.")
        #expect(room.folders.count == 2)
    }

    @Test func closingAQuestion() async throws {
        let server = try FakeServer.withRoom()
        server[roomPath] = try server.roomWithQuestion(status: "answered")
        let room = await loadedRoom(server)
        let question = try #require(room.room?.questions.first)
        #expect(question.canClose)
        #expect(question.status.label == "Answered")
        let path = "\(roomPath)/questions/q1/close"
        server.answer("POST \(path)", with: try server.roomWithQuestion(status: "closed"))
        #expect(await room.close(questionID: "q1"))
        #expect(server.requests(to: path).count == 1)
        #expect(room.room?.questions.first?.canClose == false)
    }

    @Test func aFileOpensAsAProtectedTemporaryFile() async throws {
        let server = try FakeServer.withRoom()
        let path = "/api/v1/data-room/files/\(csv)"
        server[path] = .json("month,mrr\n2026-11,4800\n")
        let room = await loadedRoom(server)
        let url = try await room.file(id: csv)
        #expect(url.lastPathComponent == "metrics.csv")
        #expect(try String(contentsOf: url, encoding: .utf8) == "month,mrr\n2026-11,4800\n")
        #expect(server.requests(to: path).first?.url?.query == nil) // viewing is not downloading
        ProtectedFile.remove(url)
        #expect(!FileManager.default.fileExists(atPath: url.path))
    }

    /// The seller made the folder view only since the room was read: the share is refused and the room read again.
    @Test func aRefusedDownloadSaysSoAndReadsTheRoomAgain() async throws {
        let server = try FakeServer.withRoom()
        let path = "/api/v1/data-room/files/\(pdf)"
        server[path] = .error(403, "VIEW_ONLY", "This folder is view only. Downloading is turned off.")
        let room = await loadedRoom(server)
        await #expect(throws: APIError.self) { try await room.file(id: pdf, download: true) }
        #expect(server.requests(to: path).first?.url?.query == "download=1")
        #expect(server.requests(to: roomPath).count == 2)
        let error = APIError.response(.init(status: 403, code: .viewOnly, message: "x"))
        #expect(DataRoom.fileError(error) == "This folder is view only: downloading and sharing are turned off.")
    }

    @Test func fileNamesNeverMakeAPath() {
        #expect(ProtectedFile.safeName("../../etc/passwd") == "_.._etc_passwd")
        #expect(ProtectedFile.safeName("  ") == "file")
        #expect(ProtectedFile.safeName("Q4 report.pdf") == "Q4 report.pdf")
        #expect(ProtectedFile.safeName(".pdf") == "file.pdf") // an extension, not a name
    }

    /// QuickLook goes by the extension: from the name, else the type, else the bytes.
    @Test func aFileWithoutAnExtensionStillPreviews() throws {
        let pdfData = Data("%PDF-1.4 x".utf8)
        let named = try ProtectedFile.write(pdfData, named: "report", mime: "application/pdf")
        #expect(named.lastPathComponent == "report.pdf")
        let sniffed = try ProtectedFile.write(pdfData, named: "report", mime: nil)
        #expect(sniffed.lastPathComponent == "report.pdf")
        let png = try ProtectedFile.write(Data([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0]), named: "shot", mime: "")
        #expect(png.lastPathComponent == "shot.png")
        let kept = try ProtectedFile.write(Data("a,b".utf8), named: "figures.csv", mime: "application/pdf")
        #expect(kept.lastPathComponent == "figures.csv")
        for url in [named, sniffed, png, kept] { ProtectedFile.remove(url) }
    }

    /// Left by a crash or a kill: removed at launch and when the person changes.
    @Test func everyProtectedFileCanBeSwept() throws {
        let one = try ProtectedFile.write(Data("1".utf8), named: "a.txt", mime: nil)
        let two = try ProtectedFile.write(Data("2".utf8), named: "b.txt", mime: nil)
        #expect(one.path.hasPrefix(ProtectedFile.root.path))
        #expect(one.deletingLastPathComponent() != two.deletingLastPathComponent())
        ProtectedFile.removeAll()
        #expect(!FileManager.default.fileExists(atPath: one.path) && !FileManager.default.fileExists(atPath: two.path))
        #expect(!FileManager.default.fileExists(atPath: ProtectedFile.root.path))
        ProtectedFile.remove(try ProtectedFile.write(Data("3".utf8), named: "c.txt", mime: nil)) // works again after
    }

    /// The question went (the seller removed it, or it closed elsewhere): the room is read again, not hidden.
    @Test func aQuestionThatIsGoneReadsTheRoomAgain() async throws {
        let server = try FakeServer.withRoom()
        server[roomPath] = try server.roomWithQuestion(status: "open")
        let room = await loadedRoom(server)
        server.answer("POST \(roomPath)/questions/q1/close", with: .error(404, "NOT_FOUND", "Data room not found."))
        server[roomPath] = HTTPResponse(status: 200, body: try fixture("data-room"))
        #expect(!(await room.close(questionID: "q1")))
        #expect(room.folders.count == 2)
        #expect(room.room?.questions.isEmpty == true)
        #expect(server.requests(to: roomPath).count == 2)
    }

    @Test func aQuestionIsCappedWithACount() {
        #expect(DataRoom.capped(String(repeating: "é", count: 4005)).unicodeScalars.count == 4000)
        #expect(DataRoom.capped("Hi") == "Hi")
        #expect(DataRoom.count("Hi") == "2 of 4,000")
    }

    @Test func onlyASignedInBuyerHasADataRoomSection() throws {
        let buyer: [String: Any] = ["isSeller": false, "watching": false, "productId": NSNull(), "pendingOffer": NSNull(), "dealId": NSNull()]
        let signedIn = ListingSections(try detail("nda-anon") { $0["viewer"] = buyer })
        #expect(signedIn.sections.contains(.dataRoom(listingID: formwell)))
        #expect(!ListingSections(try detail("nda-anon")).sections.contains { $0.id == "dataRoom" })
        #expect(!ListingSections(try detail("nda-seller")).sections.contains { $0.id == "dataRoom" })
    }
}
