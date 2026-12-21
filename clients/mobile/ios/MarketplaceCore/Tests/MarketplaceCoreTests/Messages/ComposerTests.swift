import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let reply = "/api/v1/conversations/c1/messages"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ComposerTests {
    private let server = FakeServer()

    private func composer(_ destination: MessageDestination = .conversation("c1")) async -> Composer {
        Composer(session: await server.signedIn(), destination: destination)
    }

    private func file(_ name: String, bytes: Int = 3) -> ComposerFile {
        ComposerFile(name: name, contentType: "application/pdf", data: Data(repeating: 7, count: bytes))
    }

    @Test func theFormHasTheBodyAndOneFilesPartPerFile() async throws {
        let composer = await composer()
        server[reply] = Fixture.sent
        composer.body = "Is the **domain** included?"
        composer.add([file("a.pdf"), file("b.pdf", bytes: 5)])
        let sent = try #require(await composer.send())
        #expect(sent == SentMessage(conversationId: "c1", messageId: "m9"))

        let request = try #require(server.requests(to: reply).first)
        #expect(request.httpMethod == "POST")
        let parts = request.formParts
        #expect(parts.map(\.name) == ["body", "files", "files"])
        #expect(parts.map(\.filename) == [nil, "a.pdf", "b.pdf"])
        #expect(String(decoding: parts[0].data, as: UTF8.self) == "Is the **domain** included?")
        #expect(parts[2].data == Data(repeating: 7, count: 5))
        #expect(composer.body.isEmpty && composer.files.isEmpty && composer.sendProblem == nil)
    }

    @Test func aQuestionToTheSellerGoesToTheListing() async throws {
        let composer = await composer(.listing("l1"))
        server["/api/v1/listings/l1/conversations"] = Fixture.sent
        composer.body = "Hi"
        #expect(await composer.send()?.conversationId == "c1")
        #expect(server.requests(to: "/api/v1/listings/l1/conversations").count == 1)
    }

    @Test func aSixthFileIsRefusedByName() async {
        let composer = await composer()
        composer.add((1...6).map { file("f\($0).pdf") })
        #expect(composer.files.map(\.name) == ["f1.pdf", "f2.pdf", "f3.pdf", "f4.pdf", "f5.pdf"])
        #expect(composer.fileProblem == "\"f6.pdf\" wasn't added: a message can have up to 5 files.")
    }

    @Test func severalRefusedFilesAreEachNamed() async {
        let composer = await composer()
        composer.add([
            file("big.mov", bytes: Composer.maxFileBytes + 1), file("huge.mov", bytes: Composer.maxFileBytes + 1), file("a.pdf"),
            file("empty.txt", bytes: 0),
        ])
        #expect(composer.files.map(\.name) == ["a.pdf"])
        #expect(composer.fileProblem == "3 files weren't added. \"big.mov\" and \"huge.mov\" are larger than 10 MB. \"empty.txt\" is empty.")
        composer.add((1...7).map { file("f\($0).pdf") })
        #expect(composer.files.count == 5)
        #expect(composer.fileProblem == "3 files weren't added. \"f5.pdf\", \"f6.pdf\" and \"f7.pdf\" weren't added: a message can have up to 5 files.")
    }

    @Test func aFileOver10MBIsRefusedByNameBeforeSending() async {
        let composer = await composer()
        composer.add([file("big.mov", bytes: Composer.maxFileBytes + 1), file("ok.pdf")])
        #expect(composer.files.map(\.name) == ["ok.pdf"])
        #expect(composer.fileProblem == "\"big.mov\" is larger than 10 MB.")
        composer.add([file("exact.pdf", bytes: Composer.maxFileBytes)])
        #expect(composer.files.count == 2 && composer.fileProblem == nil)
        composer.add([file("empty.txt", bytes: 0)])
        #expect(composer.fileProblem == "\"empty.txt\" is empty.")
        #expect(server.requests(to: reply).isEmpty)
    }

    /// Its size is read first, so a large file is never loaded into memory.
    @Test func aLargeFileFromFilesIsRefusedWithoutReadingIt() async throws {
        let composer = await composer()
        let folder = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: folder) }
        let big = folder.appending(path: "recording.mov"), small = folder.appending(path: "notes.txt")
        FileManager.default.createFile(atPath: big.path, contents: nil)
        let handle = try FileHandle(forWritingTo: big)
        try handle.truncate(atOffset: UInt64(Composer.maxFileBytes) + 1) // sparse: nothing written
        try handle.close()
        try Data("hello".utf8).write(to: small)

        await composer.add(filesAt: [big, small])
        #expect(composer.files.map(\.name) == ["notes.txt"] && composer.files.first?.contentType == "text/plain")
        #expect(composer.fileProblem == "\"recording.mov\" is larger than 10 MB.")
        await composer.add(filesAt: [small])
        #expect(composer.files.count == 2 && composer.fileProblem == nil)
    }

    @Test(arguments: [
        (URLError.notConnectedToInternet, "Couldn't reach Product Exit. Check your connection and try again."),
        (URLError.timedOut, Composer.unconfirmed),
    ])
    func aFailedSendKeepsTheTextAndFiles(_ failure: URLError.Code, _ problem: String) async {
        let composer = await composer()
        composer.body = "Written offline"
        composer.add([file("a.pdf")])
        server.failure = URLError(failure)
        #expect(await composer.send() == nil)
        #expect(composer.body == "Written offline" && composer.files.map(\.name) == ["a.pdf"])
        #expect(composer.sendProblem == problem && !composer.isSending)

        server.failure = nil
        server[reply] = Fixture.sent
        #expect(await composer.send() != nil)
        #expect(composer.body.isEmpty && composer.files.isEmpty && composer.sendProblem == nil)
    }

    @Test func theServersRefusalIsOnTheComposer() async {
        let composer = await composer()
        composer.body = "Hello"
        server[reply] = .error(403, "USER_BLOCKED", "You can't message this person.")
        #expect(await composer.send() == nil)
        #expect(composer.sendProblem == "You can't message this person." && composer.body == "Hello")
    }

    @Test func sendingTwiceQuicklySendsOnce() async {
        let composer = await composer()
        server[reply] = Fixture.sent
        composer.body = "Once"
        server.hold(reply)
        async let first = composer.send()
        await server.waitForRequest(to: reply)
        #expect(composer.isSending && !composer.canSend)
        #expect(await composer.send() == nil)
        composer.add([file("late.pdf")])
        #expect(composer.files.isEmpty) // nothing changes while it goes
        server.release(reply)
        #expect(await first != nil)
        #expect(server.requests(to: reply).count == 1)
    }

    @Test func emptyOrTooLongIsNotSent() async {
        let composer = await composer()
        composer.body = "   \n"
        #expect(!composer.canSend && !composer.hasDraft)
        composer.body = String(repeating: "a", count: 4000)
        #expect(composer.canSend && composer.bodyProblem == nil && composer.remaining == 0)
        composer.body += "é"
        #expect(!composer.canSend && composer.bodyProblem == "Messages can be up to 4,000 characters.")
        #expect(await composer.send() == nil && server.requests(to: reply).isEmpty)
        composer.body = ""
        composer.add([file("only-a-file.pdf")])
        #expect(composer.canSend)
    }

    // MARK: Formatting

    private func format(_ format: MarkdownFormat, _ text: String, selecting word: String?) -> (String, String) {
        let range = word.flatMap { text.range(of: $0) } ?? text.endIndex..<text.endIndex
        let (result, selected) = format.apply(to: text, selection: range)
        return (result, String(result[selected]))
    }

    @Test func theFormattingBarWrapsTheSelection() {
        #expect(format(.bold, "make this bold", selecting: "this") == ("make **this** bold", "this"))
        #expect(format(.italic, "an aside", selecting: "aside") == ("an *aside*", "aside"))
        #expect(format(.code, "run make", selecting: "make") == ("run `make`", "make"))
        #expect(format(.bold, "make **this** bold", selecting: "this") == ("make this bold", "this"))
        #expect(format(.link, "our site", selecting: "site") == ("our [site](https://)", "https://"))
        #expect(format(.bold, "end ", selecting: nil) == ("end ****", ""))
    }

    @Test func italicInsideBoldKeepsTheBold() {
        #expect(format(.italic, "**bold**", selecting: "bold") == ("***bold***", "bold"))
        #expect(format(.italic, "***bold***", selecting: "bold") == ("**bold**", "bold"))
        #expect(format(.bold, "***both***", selecting: "both") == ("*both*", "both"))
        #expect(format(.bold, "*it*", selecting: "it") == ("***it***", "it"))
        #expect(format(.italic, "*it*", selecting: "it") == ("it", "it"))
    }

    @Test func listsAndQuotesMarkEveryLine() {
        let text = "Included:\n\ndomain\ncode"
        let lines = text.range(of: "domain\ncode")!
        #expect(MarkdownFormat.bulletedList.apply(to: text, selection: lines).0 == "Included:\n\n- domain\n- code")
        #expect(MarkdownFormat.numberedList.apply(to: text, selection: lines).0 == "Included:\n\n1. domain\n2. code")
        let joined = "Included:\ndomain"
        #expect(MarkdownFormat.quote.apply(to: joined, selection: joined.range(of: "dom")!).0 == "Included:\n\n> domain")
    }

    @Test func formattingChangesTheBody() async {
        let composer = await composer()
        composer.body = "hello"
        let selected = composer.format(.bold, selection: composer.body.startIndex..<composer.body.endIndex)
        #expect(composer.body == "**hello**" && composer.body[selected] == "hello")
    }
}
