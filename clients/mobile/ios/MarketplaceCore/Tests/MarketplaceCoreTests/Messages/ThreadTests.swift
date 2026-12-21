import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/conversations/c1"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ThreadTests {
    private let server = FakeServer()

    private func thread(onRead: @escaping @MainActor (String) -> Void = { _ in }) async -> MessageThread {
        MessageThread(session: await server.signedIn("u1"), id: "c1", onRead: onRead)
    }

    private func messages(_ thread: MessageThread) throws -> [ChatMessage] { try #require(thread.conversation?.messages) }

    @Test func itIsMarkedReadWhenShown() async throws {
        server[path] = Fixture.conversation(unread: 2, messages: [Fixture.message("m1", from: "u2")])
        server["\(path)/read"] = Fixture.done
        var read: [String] = []
        let thread = await thread { read.append($0) }
        await thread.load()
        #expect(server.requests(to: "\(path)/read").map(\.httpMethod) == ["POST"])
        #expect(thread.conversation?.summary.unreadCount == 0 && read == ["c1"])

        server[path] = Fixture.conversation(unread: 0, messages: [Fixture.message("m1", from: "u2")])
        await thread.load()
        #expect(server.requests(to: "\(path)/read").count == 1) // nothing new to read
    }

    @Test func aConversationThatIsntTheirsSaysSo() async {
        let thread = await thread()
        await thread.load()
        guard case .failed(let message) = thread.state else { Issue.record("not failed"); return }
        #expect(message == "This conversation doesn't exist, or it isn't yours.")
    }

    @Test func onlyOthersMessagesCanBeLiked() async throws {
        server[path] = Fixture.conversation(messages: [
            Fixture.message("m1", from: "u1"), Fixture.message("m2", from: "u2", likes: 1), Fixture.message("m3", from: "u2", removed: true),
        ])
        server["/api/v1/messages/m2/like"] = Fixture.done
        let thread = await thread()
        await thread.load()
        let (mine, theirs, removed) = try (messages(thread)[0], messages(thread)[1], messages(thread)[2])
        #expect(!thread.canLike(mine) && thread.canLike(theirs) && !thread.canLike(removed))
        #expect(!thread.canReport(mine) && thread.canReport(theirs) && !thread.canReport(removed))

        await thread.toggleLike(mine)
        await thread.toggleLike(removed)
        #expect(server.requests(to: "/api/v1/messages/m1/like").isEmpty && server.requests(to: "/api/v1/messages/m3/like").isEmpty)

        await thread.toggleLike(theirs)
        #expect(try messages(thread)[1].likedByMe && messages(thread)[1].likeCount == 2)
        await thread.toggleLike(try messages(thread)[1])
        #expect(try !messages(thread)[1].likedByMe && messages(thread)[1].likeCount == 1)
        #expect(server.requests(to: "/api/v1/messages/m2/like").map(\.httpMethod) == ["PUT", "DELETE"])
    }

    @Test func aRefusedLikeSaysWhy() async throws {
        server[path] = Fixture.conversation(messages: [Fixture.message("m2", from: "u2")])
        server["/api/v1/messages/m2/like"] = .error(403, "USER_BLOCKED", "You can't contact this person.")
        let thread = await thread()
        await thread.load()
        await thread.toggleLike(try messages(thread)[0])
        let shown = try messages(thread)[0]
        #expect(thread.notice == "Couldn't like it. You can't contact this person." && !shown.likedByMe)
    }

    @Test func reportingSendsAReasonAndDetails() async throws {
        #expect(ReportReason.allCases.map(\.rawValue) == ["spam", "harassment", "scam", "inappropriate", "other"])
        server[path] = Fixture.conversation(messages: [Fixture.message("m2", from: "u2")])
        server["/api/v1/messages/m2/report"] = Fixture.done
        let thread = await thread()
        await thread.load()
        let form = thread.reportForm(for: try messages(thread)[0])
        #expect(try messages(thread)[0].reportPreview == "Hello")

        #expect(await !form.submit())
        #expect(form.reasonProblem == "Choose a reason.")
        form.reason = .scam
        #expect(form.reasonProblem == nil)
        form.details = String(repeating: "x", count: 501)
        #expect(form.detailsProblem == "Details can be up to 500 characters.")
        #expect(await !form.submit())
        #expect(server.requests(to: "/api/v1/messages/m2/report").isEmpty)

        form.details = "  Asked me to pay outside escrow.  "
        #expect(form.detailsProblem == nil)
        #expect(await form.submit())
        #expect(server.bodies(to: "/api/v1/messages/m2/report").first as? [String: String]
            == ["reason": "scam", "details": "Asked me to pay outside escrow."])
        let reported = try messages(thread)[0]
        #expect(reported.reportedByMe && !thread.canReport(reported))
    }

    @Test func aMessageWithOnlyFilesSaysWhenAndWhich() async throws {
        let file = #"{"id":"a1","filename":"deck.pdf","contentType":"application/pdf","sizeBytes":10,"previewable":true}"#
        server[path] = Fixture.conversation(messages: [Fixture.message("m2", from: "u2", body: "", attachments: file)])
        let thread = await thread()
        await thread.load()
        let preview = try messages(thread)[0].reportPreview
        #expect(preview.hasPrefix("Sent ") && preview.hasSuffix(": deck.pdf"))
    }

    @Test func aRefusedReportStaysOpenWithTheReason() async throws {
        server[path] = Fixture.conversation(messages: [Fixture.message("m2", from: "u2")])
        server["/api/v1/messages/m2/report"] = .error(429, "RATE_LIMITED", "Too many reports. Try again later.")
        let thread = await thread()
        await thread.load()
        let form = thread.reportForm(for: try messages(thread)[0])
        form.reason = .spam
        #expect(await !form.submit())
        #expect(form.problem == "Too many reports. Try again later." && form.reason == .spam)
    }

    @Test func blockingThemReplacesTheComposer() async {
        server[path] = Fixture.conversation(blocked: true, messages: [Fixture.message("m1", from: "u2")])
        let thread = await thread()
        await thread.load()
        #expect(thread.blockedLine == "You blocked Sam Lee, so neither of you can send messages here. Unblock them to reply.")
        thread.composer.body = "Hello?"
        #expect(await !thread.send())
        #expect(server.requests(to: "\(path)/messages").isEmpty)

        server[path] = Fixture.conversation(blocked: false, messages: [Fixture.message("m1", from: "u2")])
        await thread.load() // after Unblock
        #expect(thread.blockedLine == nil)
    }

    @Test func aReplyShowsOnceSent() async throws {
        server[path] = Fixture.conversation(messages: [Fixture.message("m1", from: "u2")])
        server["\(path)/messages"] = Fixture.sent
        server.after("\(path)/messages", path, answers: Fixture.conversation(messages: [
            Fixture.message("m1", from: "u2"), Fixture.message("m9", from: "u1", body: "Yes"),
        ]))
        let thread = await thread()
        await thread.load()
        thread.composer.body = "Yes"
        #expect(await thread.send())
        #expect(try messages(thread).map(\.id) == ["m1", "m9"] && thread.composer.body.isEmpty)
    }

    @Test func theSellerSeesTheBuyersCard() async throws {
        server[path] = Fixture.conversation(role: "seller", buyer: Fixture.buyer, messages: [])
        server["/api/v1/settings"] = .json(#"{"backgroundChecks":true}"#)
        let thread = await thread()
        await thread.load()
        let buyer = try #require(thread.conversation?.buyer)
        #expect(thread.backgroundChecksOffered)
        let card = BuyerCardText(buyer, backgroundChecksOffered: true, locale: Locale(identifier: "en_US"))
        #expect(card.summary == "Company · $50,000–$250,000 · member since 2024 · 2 completed acquisitions on Product Exit · 85% response rate")
        #expect(card.rating == "4.5 (3 reviews)")
        #expect(card.checks.map(\.text) == ["Identity verified", "No background check", "Proof of funds $50k–$250k"])
        #expect(card.checks.map(\.isMet) == [true, false, true])
        #expect(BuyerCardText(buyer, backgroundChecksOffered: false).checks.count == 2)
    }

    /// One `BuyerType` and `ProofTier` with the buyer profile: unset and unknown values say nothing on the card.
    @Test func anUnsetTypeAndTierAreLeftOut() throws {
        let json = Fixture.buyer.replacingOccurrences(of: #""company""#, with: #""""#)
            .replacingOccurrences(of: #""50k_250k""#, with: #""10m_plus""#)
        let buyer = try APIJSON.decoder().decode(BuyerSummary.self, from: Data(json.utf8))
        #expect(buyer.buyerType == .unset && buyer.proofTier == .unknown)
        let card = BuyerCardText(buyer, backgroundChecksOffered: false, locale: Locale(identifier: "en_US"))
        #expect(card.summary.hasPrefix("$50,000–$250,000 · member since 2024"))
        #expect(card.checks.last?.text == "Proof of funds")
    }

    @Test func theBuyerGetsNoCard() async {
        server[path] = Fixture.conversation(messages: [])
        let thread = await thread()
        await thread.load()
        #expect(thread.conversation?.buyer == nil)
        #expect(server.requests(to: "/api/v1/settings").isEmpty)
    }

    @Test func aThreadLoadedBeforeAnAccountChangeIsCleared() async {
        let session = await server.signedIn("u1")
        let thread = MessageThread(session: session, id: "c1")
        server[path] = Fixture.conversation(messages: [Fixture.message("m1", from: "u2")])
        await thread.load()
        #expect(thread.conversation != nil)
        await session.signOut()
        await server.signIn("u3", to: session)
        #expect(thread.conversation == nil && thread.blockedLine == nil)
        guard case .failed(let message) = thread.state else { Issue.record("not failed"); return }
        #expect(message == Conversations.otherAccount)
    }

    @Test func someoneElsesThreadIsntShownToTheNextPerson() async {
        let session = await server.signedIn("u1")
        let thread = MessageThread(session: session, id: "c1")
        server[path] = Fixture.conversation(messages: [Fixture.message("m1", from: "u2")])
        await session.signOut()
        await server.signIn("u3", to: session)
        await thread.load()
        #expect(thread.conversation == nil && server.requests(to: path).isEmpty)
    }
}
