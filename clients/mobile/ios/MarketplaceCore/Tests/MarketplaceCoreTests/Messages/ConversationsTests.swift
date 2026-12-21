import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/conversations"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ConversationsTests {
    private let server = FakeServer()

    @Test func theInboxAndItsUnreadCount() async throws {
        server[path] = Fixture.inbox(
            Fixture.summary("c1", unread: 2), Fixture.summary("c2", role: "seller", last: ""), Fixture.summary("c3", unread: 1, role: "agent")
        )
        let inbox = Conversations(session: await server.signedIn())
        await inbox.load()
        let rows = try #require(inbox.state.value)
        #expect(rows.map(\.id) == ["c1", "c2", "c3"] && inbox.unreadCount == 2)
        #expect(rows[0].preview == "Is it still for sale?" && rows[1].preview == "Sent a file")
        #expect(rows[0].about == "Invoicely · you are the buyer" && rows[1].about == "Invoicely · you are the seller")
        #expect(rows[2].role == .unknown && rows[2].about == "Invoicely")
        #expect(rows[0].other.displayName == "Sam Lee" && rows[0].listingId == "l1")

        inbox.markedRead("c1")
        #expect(inbox.unreadCount == 1 && inbox.state.value?.first?.unreadCount == 0)
    }

    @Test func theCountOnItsOwn() async {
        server["\(path)/unread"] = .json(#"{"count":4}"#)
        let inbox = Conversations(session: await server.signedIn())
        await inbox.loadUnreadCount()
        #expect(inbox.unreadCount == 4)
        server["\(path)/unread"] = .error(500, "INTERNAL", "Something went wrong.")
        await inbox.loadUnreadCount()
        #expect(inbox.unreadCount == 4)
    }

    @Test func aFailedReloadKeepsTheList() async {
        server[path] = Fixture.inbox(Fixture.summary())
        let inbox = Conversations(session: await server.signedIn())
        await inbox.load()
        server.failure = URLError(.notConnectedToInternet)
        await inbox.load()
        #expect(inbox.state.value?.count == 1 && inbox.reloadError == "Couldn't reach Product Exit. Check your connection and try again.")
        server.failure = nil
        await inbox.load()
        #expect(inbox.reloadError == nil)
    }

    @Test func aFirstLoadThatFailsCanBeRetried() async {
        let inbox = Conversations(session: await server.signedIn())
        server[path] = .error(500, "INTERNAL", "Something went wrong.")
        await inbox.load()
        guard case .failed(let message) = inbox.state else { Issue.record("not failed"); return }
        #expect(message == "Something went wrong.")
        server[path] = Fixture.inbox()
        await inbox.load()
        #expect(inbox.state.value?.isEmpty == true)
    }

    @Test func anInboxLoadedBeforeAnAccountChangeIsCleared() async {
        let session = await server.signedIn("u1")
        let inbox = Conversations(session: session)
        server[path] = Fixture.inbox(Fixture.summary(unread: 1))
        await inbox.load()
        #expect(inbox.state.value?.count == 1 && inbox.unreadCount == 1)
        await session.signOut()
        #expect(inbox.state.value == nil && inbox.unreadCount == 0)
        await server.signIn("u3", to: session)
        await inbox.load()
        #expect(inbox.state.value == nil && inbox.unreadCount == 0)
        guard case .failed(let message) = inbox.state else { Issue.record("not failed"); return }
        #expect(message == Conversations.otherAccount)
    }

    @Test func anotherPersonsInboxIsNeverShown() async {
        let session = await server.signedIn("u1")
        let inbox = Conversations(session: session)
        server[path] = Fixture.inbox(Fixture.summary())
        server.holdNextReply(to: path)
        async let load: Void = inbox.load()
        await server.waitForRequest(to: path)
        await session.signOut()
        await server.signIn("u3", to: session)
        server.releaseReply(to: path)
        await load
        #expect(inbox.state.value == nil && inbox.unreadCount == 0)
    }
}

@Suite struct MessageMarkdownTests {
    private func blocks(_ markdown: String) -> [LegalText.Block] { MessageMarkdown.blocks(markdown) }

    private func runs(_ markdown: String) -> [AttributedString.Runs.Run] {
        blocks(markdown).flatMap { block -> [AttributedString.Runs.Run] in
            switch block.kind {
            case .paragraph(let text), .listItem(_, _, let text), .heading(_, let text): Array(text.runs)
            default: []
            }
        }
    }

    @Test func boldItalicAndLinks() {
        let runs = runs("Is **this** *really* [ours](https://productexit.com/fees)?")
        #expect(runs.contains { $0.inlinePresentationIntent == .stronglyEmphasized })
        #expect(runs.contains { $0.inlinePresentationIntent == .emphasized })
        #expect(runs.compactMap(\.link) == [URL(string: "https://productexit.com/fees")!])
    }

    @Test func lists() {
        let shown = blocks("Included:\n\n- domain\n- code\n\n1. first\n2. second").map(\.kind)
        let markers = shown.compactMap { kind -> String? in
            if case .listItem(let marker, _, _) = kind { marker } else { nil }
        }
        #expect(markers == ["•", "•", "1.", "2."])
    }

    @Test func neverImages() {
        let shown = blocks("Look ![tracking pixel](https://evil.test/p.png) here\n\n![](https://evil.test/q.png)")
        #expect(shown.map(\.plainText) == ["Look  here"])
        #expect(runs("Look ![x](https://evil.test/p.png)").allSatisfy { $0.imageURL == nil && $0.link == nil })
    }

    @Test func rawHTMLShowsAsText() {
        let shown = blocks("Hi <b>there</b>\n\n<script>alert(1)</script>").map(\.plainText)
        #expect(shown.first == "Hi <b>there</b>")
        #expect(shown.joined().contains("<script>alert(1)</script>"))
    }

    @Test func onlyWebAndMailLinks() {
        let links = runs("[a](javascript:alert(1)) [b](/listings/x) [c](mailto:sam@x.test) [d](http://x.test)").compactMap(\.link)
        #expect(links.map(\.absoluteString) == ["mailto:sam@x.test", "http://x.test"])
    }

    @Test func writtenAddressesBecomeLinksButNotInCode() {
        let links = runs("See https://invoicely.test/pricing or `https://not.test`").compactMap(\.link)
        #expect(links == [URL(string: "https://invoicely.test/pricing")!])
    }

    @Test func previewsArePlainOneLiners() {
        #expect(MessageMarkdown.preview("**Hi** [there](https://x.test)\n\n- one\n- two") == "Hi there one two")
        #expect(MessageMarkdown.preview("```\ncode\n```") == "code")
        let long = MessageMarkdown.preview(String(repeating: "word ", count: 40))
        #expect(long.count == 90 && long.hasSuffix("…"))
    }
}

@Suite struct AttachmentTests {
    private func attachment(_ name: String, _ type: String, previewable: Bool) throws -> MessageAttachment {
        let json = #"{"id":"a1","filename":"\#(name)","contentType":"\#(type)","sizeBytes":1258291,"previewable":\#(previewable)}"#
        return try APIJSON.decoder().decode(MessageAttachment.self, from: Data(json.utf8))
    }

    @Test func imagesAndPDFsPreviewAndTheRestAreSaved() throws {
        #expect(try attachment("shot.png", "image/png", previewable: true).opening == .preview)
        #expect(try attachment("deck.pdf", "application/pdf", previewable: true).opening == .preview)
        #expect(try attachment("data.csv", "text/plain; charset=utf-8", previewable: false).opening == .download)
        // The server's word decides: a "picture" it didn't find safe is saved, not shown.
        #expect(try attachment("x.png", "text/html", previewable: false).opening == .download)
        #expect(try attachment("shot.png", "image/png", previewable: true).accessibilityLabel.hasPrefix("Preview shot.png, 1.3 MB"))
    }

    @Test func namesStayInTheirFolder() {
        #expect(AttachmentFile.safeName("../../etc/passwd", contentType: "text/plain", isPreview: false) == "etcpasswd.txt")
        #expect(AttachmentFile.safeName("..hidden.pdf", contentType: "application/pdf", isPreview: true) == "hidden.pdf")
        #expect(AttachmentFile.safeName("report", contentType: "application/pdf", isPreview: true) == "report.pdf")
        #expect(AttachmentFile.safeName("", contentType: "application/octet-stream", isPreview: false) == "file")
        #expect(AttachmentFile.safeName("photo.jpeg", contentType: "image/jpeg", isPreview: true) == "photo.jpeg")
    }

    /// The server's type comes from the bytes, which can't tell an Office file or JSON from a zip or text.
    @Test func aSavedFileKeepsTheSendersName() {
        #expect(AttachmentFile.safeName("Financials.xlsx", contentType: "application/zip", isPreview: false) == "Financials.xlsx")
        #expect(AttachmentFile.safeName("data.json", contentType: "text/plain; charset=utf-8", isPreview: false) == "data.json")
        #expect(AttachmentFile.safeName("README", contentType: "text/plain; charset=utf-8", isPreview: false) == "README.txt")
        // Quick Look goes by the extension, so a preview gets the one its bytes need.
        #expect(AttachmentFile.safeName("scan.png", contentType: "image/jpeg", isPreview: true) == "scan.png.jpeg")
    }

    @Test func aFileIsRemovedAfterwards() throws {
        let file = try AttachmentFile.write(Data("secret".utf8), for: try attachment("deck.pdf", "application/pdf", previewable: true))
        #expect(file.url.lastPathComponent == "deck.pdf" && file.url.path.hasPrefix(AttachmentFile.folder.path))
        #expect(try Data(contentsOf: file.url) == Data("secret".utf8))
        file.remove()
        #expect(!FileManager.default.fileExists(atPath: file.url.deletingLastPathComponent().path))
        file.remove() // already gone: nothing happens
    }

    @Test func photosAreSentAsJPEGWithoutTheirMetadata() throws {
        #expect(ComposerFile.photo(Data("not a picture".utf8), number: 1) == nil)
        // A 1×1 PNG.
        let png = Data(base64Encoded: "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")!
        let photo = try #require(ComposerFile.photo(png, number: 2))
        #expect(photo.name == "Photo 2.jpg" && photo.contentType == "image/jpeg" && photo.data.starts(with: [0xFF, 0xD8]))
    }
}

@Suite struct MessageTimeTests {
    @Test func todayYesterdayOrTheDate() {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        let locale = Locale(identifier: "en_US")
        let now = Date(timeIntervalSince1970: 1_797_704_688) // 19 Dec 2026, 18:24 UTC
        func time(_ secondsAgo: Double) -> String { now.addingTimeInterval(-secondsAgo).messageTime(now: now, calendar: calendar, locale: locale) }
        #expect(time(3600).hasPrefix("Today, 5:24"))
        #expect(time(86_400) == "Yesterday")
        #expect(time(86_400 * 5) == "Dec 14")
        #expect(time(86_400 * 400) == "Nov 14, 2025")
    }
}
