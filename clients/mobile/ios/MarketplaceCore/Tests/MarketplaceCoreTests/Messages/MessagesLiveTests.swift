import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

/// `PE_LIVE_API`, or nil when it is unset or empty.
private let liveAPI = ProcessInfo.processInfo.environment["PE_LIVE_API"].flatMap { $0.isEmpty ? nil : $0 }

/// Against a real API with the demo data, started afresh (it sends messages):
/// `PE_LIVE_API=http://localhost:18081 swift test --filter MessagesLiveTests`.
@MainActor
@Suite(.serialized, .enabled(if: liveAPI != nil, "Set PE_LIVE_API to run"), .timeLimit(.minutes(2)))
struct MessagesLiveTests {
    private func signedIn(_ email: String) async throws -> SessionModel {
        let configuration = try APIConfiguration(baseURL: liveAPI ?? "", allowsLocalHTTP: true)
        let transport = URLSessionTransport()
        let auth = AuthSession(configuration: configuration, store: InMemoryRefreshTokenStore(token: nil), transport: transport)
        let session = SessionModel(session: auth, client: APIClient(configuration: configuration, session: auth, transport: transport))
        await session.signIn(email: email, password: "productexit-demo")
        try #require(session.user != nil)
        return session
    }

    @Test func aQuestionWithAFileReachesTheSellerWithTheBuyersCard() async throws {
        let buyer = try await signedIn("marcus@productexit.invalid")
        let listing = "20000002-0000-4000-8000-000000000002" // Formwell, which the demo seed has Priya selling

        let question = Composer(session: buyer, destination: .listing(listing))
        question.body = "Is the **domain** included?\n\n- code\n- customers"
        question.add([ComposerFile(name: "notes.pdf", contentType: "application/pdf", data: Data("%PDF-1.4\n%%EOF\n".utf8))])
        let sent = try #require(await question.send(), "\(question.sendProblem ?? "")")

        let inbox = Conversations(session: buyer)
        await inbox.load()
        let row = try #require(inbox.state.value?.first { $0.id == sent.conversationId })
        #expect(row.role == .buyer && row.listingId == listing && row.preview == "Is the domain included? code customers")

        let thread = MessageThread(session: buyer, id: sent.conversationId)
        await thread.load()
        let conversation = try #require(thread.conversation)
        let message = try #require(conversation.messages.last)
        #expect(thread.isMine(message) && !thread.canLike(message) && conversation.buyer == nil && !conversation.blockedByMe)
        let file = try #require(message.attachments.first)
        #expect(file.filename == "notes.pdf" && file.opening == .preview)
        #expect(try await MessagesAPI(client: buyer.client).attachment(file.id) == Data("%PDF-1.4\n%%EOF\n".utf8))

        thread.composer.body = "And the *mailing list*?"
        #expect(await thread.send())
        #expect(thread.conversation?.messages.count == conversation.messages.count + 1)

        let seller = try await signedIn("priya@productexit.invalid")
        let theirs = Conversations(session: seller)
        await theirs.load()
        #expect(theirs.state.value?.first { $0.id == sent.conversationId }?.role == .seller && theirs.unreadCount >= 1)
        let sellerThread = MessageThread(session: seller, id: sent.conversationId)
        await sellerThread.load()
        #expect(sellerThread.conversation?.summary.role == .seller && sellerThread.conversation?.buyer?.displayName.isEmpty == false)
        await theirs.load()
        #expect(theirs.state.value?.first { $0.id == sent.conversationId }?.unreadCount == 0) // read when shown
        let incoming = try #require(sellerThread.conversation?.messages.first)
        await sellerThread.toggleLike(incoming)
        #expect(sellerThread.notice == nil && sellerThread.conversation?.messages.first?.likedByMe == true)
        let report = sellerThread.reportForm(for: incoming)
        report.reason = .other
        report.details = "Live test"
        #expect(await report.submit())
    }
}
