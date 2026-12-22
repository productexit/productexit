import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/blocks"
private let done = HTTPResponse(status: 204)
private let refusal = "You can't contact this person."

private func people(_ ids: String...) -> HTTPResponse {
    let rows = ids.map { #"{"userId":"\#($0)","displayName":"Sam \#($0)","avatarUrl":"","createdAt":"2026-12-19T11:24:48.938114-07:00"}"# }
    return .json(#"{"blocks":[\#(rows.joined(separator: ","))]}"#)
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct BlocksAPITests {
    private let server = FakeServer()

    @Test func pathsAndMethods() async throws {
        let api = BlocksAPI(client: await server.signedIn().client)
        server[path] = people("b1")
        let person = try #require(try await api.list().first)
        #expect(person.id == "b1" && person.displayName == "Sam b1" && person.avatarUrl.isEmpty)
        #expect(abs(person.createdAt.timeIntervalSince1970 - 1_797_704_688.938) < 0.01)

        server["\(path)/b1"] = done
        try await api.block("b1")
        try await api.unblock("b1")
        let requests = server.requests(to: "\(path)/b1")
        #expect(requests.map(\.httpMethod) == ["PUT", "DELETE"] && requests.allSatisfy { $0.httpBody == nil })
    }

    /// Any screen may meet it. The server's words come through the app's usual error display, and nothing else happens.
    @Test func aBlockedPairsRefusalShowsTheServersMessage() async {
        let session = await server.signedIn()
        let notices = AccountNotices(session: session)
        server["/api/v1/me/conversations"] = .error(403, "USER_BLOCKED", refusal)
        let loader = Loader<[String]> { try await session.client.get("/api/v1/me/conversations") }
        await loader.load()
        #expect(loader.state == .failed(message: refusal))
        await notices.refused("USER_BLOCKED", userID: "u1")
        #expect(notices.current == nil && session.user != nil)
        #expect(server.requests(to: "/api/v1/me/conversations").count == 1)
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct BlockedPeopleTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let blocked: BlockedPeople

    init() async {
        session = await server.signedIn()
        blocked = BlockedPeople(session: session)
        server[path] = people("b1", "b2")
        server["\(path)/b1"] = done
    }

    private var shown: [String]? { blocked.state.value?.map(\.id) }
    private func person(_ index: Int = 0) throws -> BlockedPerson { try #require(blocked.state.value?[index]) }

    @Test func theRowGoesOnlyOnceTheServerAgrees() async throws {
        await blocked.load()
        let first = try person()
        server.hold("\(path)/b1")
        async let answer = blocked.unblock(first)
        await server.waitForRequest(to: "\(path)/b1")
        #expect(shown == ["b1", "b2"] && blocked.working == ["b1"])
        server.release("\(path)/b1")
        #expect(await answer)
        #expect(shown == ["b2"] && blocked.working.isEmpty && blocked.result == "Sam b1 is unblocked." && blocked.notice == nil)
    }

    @Test func aRefusalKeepsTheRowAndSaysWhy() async throws {
        await blocked.load()
        server["\(path)/b1"] = .error(429, "RATE_LIMITED", "Too many requests.")
        #expect(await !blocked.unblock(try person()))
        #expect(shown == ["b1", "b2"] && blocked.notice == "Sam b1 is still blocked. Too many requests." && blocked.result == nil)
        server["\(path)/b1"] = done
        #expect(await blocked.unblock(try person()))
        #expect(shown == ["b2"] && blocked.notice == nil)
    }

    @Test func aLostAnswerDoesNotSayItFailed() async throws {
        await blocked.load()
        server["\(path)/b1"] = .error(502, "BAD_GATEWAY", "Try again.")
        #expect(await !blocked.unblock(try person()))
        #expect(shown == ["b1", "b2"] && blocked.notice == "Sam b1 may still be blocked. Try again.")
    }

    @Test func tappingTwiceSendsOnce() async throws {
        await blocked.load()
        let first = try person()
        server.hold("\(path)/b1")
        async let answer = blocked.unblock(first)
        await server.waitForRequest(to: "\(path)/b1")
        #expect(await !blocked.unblock(first))
        server.release("\(path)/b1")
        #expect(await answer)
        #expect(server.requests(to: "\(path)/b1").count == 1)
    }

    /// A refresh answered before the unblock, arriving after it, must not bring the row back.
    @Test func anOlderListDoesNotBringThemBack() async throws {
        await blocked.load()
        let first = try person()
        server.holdNextReply(to: path)
        let before = server.requests(to: path).count
        async let refresh: Void = blocked.load()
        while server.requests(to: path).count == before { await Task.yield() }
        #expect(await blocked.unblock(first))
        server.releaseReply(to: path)
        await refresh
        #expect(shown == ["b2"])
        server[path] = people("b1", "b2") // blocked again on the website
        await blocked.load()
        #expect(shown == ["b1", "b2"] && blocked.result == nil)
    }

    @Test func aFailedLoadCanBeRetriedAndAFailedRefreshKeepsTheList() async {
        server.failure = URLError(.notConnectedToInternet)
        await blocked.load()
        guard case .failed = blocked.state else { Issue.record("not failed"); return }
        server.failure = nil
        await blocked.load()
        #expect(shown == ["b1", "b2"])
        server.failure = URLError(.notConnectedToInternet)
        await blocked.load()
        #expect(shown == ["b1", "b2"] && blocked.reloadError != nil)
        server.failure = nil
        await blocked.load()
        #expect(blocked.reloadError == nil)
    }

    @Test func nothingIsSentAsSomeoneElse() async throws {
        await blocked.load()
        let first = try person()
        await session.signOut()
        await server.signIn("u2", to: session)
        #expect(await !blocked.unblock(first))
        #expect(server.requests(to: "\(path)/b1").isEmpty)
        server[path] = people("b3")
        await blocked.load()
        #expect(await !blocked.unblock(first)) // not in this person's list
        #expect(server.requests(to: "\(path)/b1").isEmpty && shown == ["b3"])
    }

    private func switchAccount() async {
        await session.signOut()
        await server.signIn("u2", to: session)
    }

    @Test func nobodyElseSeesTheList() async throws {
        await blocked.load()
        server["\(path)/b1"] = .error(429, "RATE_LIMITED", "Too many requests.")
        _ = await blocked.unblock(try person())
        await switchAccount()
        #expect(shown == nil && blocked.notice == nil)
        server[path] = people("b3")
        await blocked.load()
        #expect(shown == ["b3"])
    }

    @Test func aListThatArrivesForSomeoneElseIsDropped() async {
        server.holdNextReply(to: path)
        let load = Task { await blocked.load() }
        await server.waitForRequest(to: path)
        await switchAccount()
        server.releaseReply(to: path)
        await load.value
        #expect(shown == nil && blocked.reloadError == nil)
    }

    @Test func anUnblockThatEndsForSomeoneElseChangesNothingOfTheirs() async throws {
        await blocked.load()
        let first = try person()
        server.holdNextReply(to: "\(path)/b1")
        let unblock = Task { await blocked.unblock(first) }
        await server.waitForRequest(to: "\(path)/b1")
        await switchAccount()
        await blocked.load() // the second person blocked the same two
        server.releaseReply(to: "\(path)/b1")
        #expect(await !unblock.value)
        #expect(shown == ["b1", "b2"] && blocked.result == nil && blocked.working.isEmpty)
    }

    /// The first load is out when a refresh begins, and that one is cancelled.
    @Test func aCancelledLoadLeavesTheOneBeforeItToAnswer() async {
        server.holdNextReply(to: path)
        let first = Task { await blocked.load() }
        await server.waitForRequest(to: path)
        server.failure = URLError(.cancelled)
        await blocked.load()
        server.failure = nil
        #expect(shown == nil)
        server.releaseReply(to: path)
        await first.value
        #expect(shown == ["b1", "b2"])
    }

    @Test func anOlderAnswerNeverReplacesANewerOne() async {
        server.holdNextReply(to: path)
        let older = Task { await blocked.load() }
        await server.waitForRequest(to: path)
        server[path] = people("b2")
        await blocked.load()
        server.releaseReply(to: path)
        await older.value
        #expect(shown == ["b2"])
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct BlockingTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let blocking: Blocking

    init() async {
        session = await server.signedIn()
        blocking = Blocking(session: session, userID: "b1", name: "Sam")
        server["\(path)/b1"] = done
    }

    @Test func blocksThenOffersToUnblock() async {
        #expect(blocking.next == .block)
        #expect(await blocking.submit(blocking.question()))
        #expect(blocking.isBlocked && blocking.next == .unblock && blocking.problem == nil)
        #expect(await blocking.submit(blocking.question()))
        #expect(!blocking.isBlocked)
        #expect(server.requests(to: "\(path)/b1").map(\.httpMethod) == ["PUT", "DELETE"])
    }

    @Test func someoneAlreadyBlockedIsOfferedUnblock() {
        #expect(Blocking(session: session, userID: "b1", name: "Sam", isBlocked: true).next == .unblock)
    }

    /// The screen may learn that they are blocked while the question is open.
    @Test func whatWasAskedIsWhatIsDone() async {
        let question = blocking.question()
        blocking.isBlocked = true
        #expect(await blocking.submit(question))
        #expect(blocking.isBlocked && server.requests(to: "\(path)/b1").map(\.httpMethod) == ["PUT"])
    }

    @Test func aNetworkErrorChangesNothingAndCanBeRetried() async {
        server.failure = URLError(.notConnectedToInternet)
        #expect(await !blocking.submit(blocking.question()))
        #expect(!blocking.isBlocked && !blocking.isWorking)
        #expect(blocking.problem?.title == "Sam isn't blocked" && blocking.problem?.message.contains("connection") == true)
        server.failure = URLError(.timedOut)
        #expect(await !blocking.submit(blocking.question()))
        #expect(blocking.problem?.title == "Sam may not be blocked")
        server.failure = nil
        #expect(await blocking.submit(blocking.question()))
        #expect(blocking.isBlocked && blocking.problem == nil)
    }

    @Test func theServersRefusalShowsAsItIs() async {
        server["\(path)/b1"] = .error(404, "NOT_FOUND", "We couldn't find this person. Their account may have been deleted.")
        #expect(await !blocking.submit(blocking.question()))
        #expect(blocking.problem?.message == "We couldn't find this person. Their account may have been deleted.")
    }

    @Test func anEndedSessionAsksThemToLogIn() async {
        let question = blocking.question()
        server["\(path)/b1"] = .error(401, "UNAUTHORIZED", "Sign in to continue.")
        server["/api/v1/auth/refresh"] = .error(401, "UNAUTHORIZED", "Sign in to continue.")
        #expect(await !blocking.submit(question))
        #expect(!blocking.isBlocked && blocking.problem?.message == "You've been signed out. Log in, then try again.")
        #expect(blocking.problem?.title == "Sam isn't blocked")
    }

    @Test func nothingIsSentAsSomeoneElse() async {
        let question = blocking.question()
        await session.signOut()
        #expect(await !blocking.submit(question))
        await server.signIn("u2", to: session)
        #expect(await !blocking.submit(question))
        #expect(server.requests(to: "\(path)/b1").isEmpty && blocking.problem != nil)
    }

    @Test func blockedByOnePersonIsNotBlockedByTheNext() async {
        blocking.isBlocked = true
        await session.signOut()
        await server.signIn("u2", to: session)
        #expect(!blocking.isBlocked && blocking.next == .block)
        blocking.isBlocked = true // as the server says of them
        #expect(blocking.next == .unblock)
    }

    @Test(arguments: [done, .error(500, "INTERNAL", "Oops")])
    func aBlockThatEndsForSomeoneElseIsNotTheirs(reply: HTTPResponse) async {
        server["\(path)/b1"] = reply
        server.holdNextReply(to: "\(path)/b1")
        let block = Task { await blocking.submit(blocking.question()) }
        await server.waitForRequest(to: "\(path)/b1")
        await session.signOut()
        await server.signIn("u2", to: session)
        server.releaseReply(to: "\(path)/b1")
        #expect(await !block.value)
        #expect(!blocking.isBlocked && blocking.problem == nil)
    }

    @Test func theWordsSayWhatItDoesAndDoesNot() throws {
        let block = BlockChange.block.explanation
        for part in [
            "message", "make or counter an offer", "bid", "sign an NDA", "ask questions", "be invited", "Open and completed deals", "go on",
            "accepted, declined or withdrawn", "Old conversations stay readable", "won't tell them", "doesn't report",
        ] {
            #expect(block.contains(part), "\(part)")
        }
        let website = try String(contentsOf: repository.appending(path: "clients/web/src/features/blocks/block-button.tsx"), encoding: .utf8)
        #expect(website.contains(BlockChange.unblock.explanation) && !BlockChange.unblock.explanation.isEmpty)
        #expect(BlockChange.block.question("Sam") == "Block Sam?" && BlockChange.unblock.verb == "Unblock")
    }
}
