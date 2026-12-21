import Foundation
import ProductExitKit
import Synchronization
import Testing
@testable import MarketplaceCore

private let ask = "/api/v1/listings/l1/conversations"

/// The fake server, except that the answer to one path is lost after the server has acted: it times out.
private final class LosingTransport: HTTPTransport {
    let server: FakeServer
    private let losing = Mutex<String?>(nil)

    init(_ server: FakeServer) { self.server = server }

    func lose(_ path: String?) { losing.withLock { $0 = path } }

    func send(_ request: URLRequest) async throws -> HTTPResponse {
        let response = try await server.send(request)
        if losing.withLock({ $0 }) == request.url?.path { throw URLError(.timedOut) }
        return response
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct SellerQuestionTests {
    private let server = FakeServer()
    private let transport: LosingTransport

    init() { transport = LosingTransport(server) }

    private func question() async -> SellerQuestion {
        let configuration = try! APIConfiguration(baseURL: "https://api.test")
        let auth = AuthSession(configuration: configuration, store: InMemoryRefreshTokenStore(token: nil), transport: transport)
        let session = SessionModel(session: auth, client: APIClient(configuration: configuration, session: auth, transport: transport))
        await server.signIn("u1", to: session)
        let question = SellerQuestion(session: session, listingID: "l1")
        question.composer.body = "Is the domain included?"
        question.composer.add([ComposerFile(name: "a.pdf", contentType: "application/pdf", data: Data([1]))])
        return question
    }

    @Test func aSentQuestionOpensItsConversation() async {
        let question = await question()
        server[ask] = Fixture.sent
        #expect(await question.send() == .sent(conversationID: "c1"))
        #expect(!question.composer.hasDraft)
    }

    @Test func anUnconfirmedQuestionShowsTheConversationItMayBeInWithTheDraft() async {
        let question = await question()
        server[ask] = Fixture.sent
        server.hold(ask)
        transport.lose(ask)
        server["/api/v1/me/conversations"] = Fixture.inbox(Fixture.summary("c7"))
        async let outcome = question.send()
        await server.waitForRequest(to: ask)
        server.release(ask) // and its answer times out
        #expect(await outcome == .unconfirmed(conversationID: "c7"))
        #expect(question.composer.body == "Is the domain included?" && question.composer.files.map(\.name) == ["a.pdf"])
        #expect(question.composer.sendProblem == Composer.unconfirmed)

        // The conversation takes the draft, so it can be sent from there if it didn't arrive.
        let thread = MessageThread(session: await server.signedIn(), id: "c7", draft: question.composer)
        #expect(thread.composer.body == "Is the domain included?" && thread.composer.files.map(\.name) == ["a.pdf"])
        #expect(thread.composer.sendProblem == Composer.unconfirmed && thread.composer.destination == .conversation("c7"))
    }

    @Test func withNoConversationToShowItNamesTheInbox() async {
        let question = await question()
        server[ask] = Fixture.sent
        transport.lose(ask)
        server["/api/v1/me/conversations"] = Fixture.inbox(Fixture.summary("c8", role: "seller")) // theirs about their own listing
        #expect(await question.send() == .notSent)
        #expect(question.composer.hasDraft)
        #expect(question.composer.sendProblem == "We couldn't confirm it was sent. Look in your Inbox before you send it again.")
    }

    @Test func aRefusalIsNotChecked() async {
        let question = await question()
        server[ask] = .error(403, "USER_BLOCKED", "You can't message this person.")
        #expect(await question.send() == .notSent)
        #expect(question.composer.sendProblem == "You can't message this person.")
        #expect(server.requests(to: "/api/v1/me/conversations").isEmpty)
    }
}
