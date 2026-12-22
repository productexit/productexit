import Foundation
import Synchronization
import Testing
@testable import ProductExitKit

private let login = AuthSession.loginPath, refresh = AuthSession.refreshPath

@Suite(.timeLimit(.minutes(1))) struct APIClientTests {
    @Test func anonymousRequestsWork() async throws {
        let rig = Rig { _ in Reply.ok }
        let ok: OK = try await rig.client.get("/api/v1/listings", query: [
            .init(name: "category", value: "saas"), .init(name: "category", value: "api"), .init(name: "q", value: "a+b & c"),
        ])
        #expect(ok.ok)
        let sent = rig.transport.requests[0]
        #expect(sent.url?.absoluteString == "https://api.test/api/v1/listings?category=saas&category=api&q=a%2Bb%20%26%20c")
        #expect(sent.bearer == nil)
        #expect(!sent.httpShouldHandleCookies)
    }

    @Test func sendsJSONAndTakesNoContent() async throws {
        struct Body: Encodable { let name: String; let at: Date }
        let rig = Rig { _ in Reply.noContent }
        try await rig.client.send(.put, "/api/v1/x", body: Body(name: "n", at: Date(timeIntervalSince1970: 0.5)))
        let sent = rig.transport.requests[0]
        #expect(sent.httpMethod == "PUT")
        #expect(sent.value(forHTTPHeaderField: "Content-Type") == "application/json")
        #expect(sent.json == ["name": "n", "at": "1970-01-01T00:00:00.500Z"])
    }

    @Test func theRefreshTokenGoesOnlyToAuthPaths() async throws {
        let rig = Rig { request in
            switch request.path {
            case login: Reply.session(access: "stale")
            case refresh: Reply.session(access: "fresh", refresh: "refresh-2")
            default: request.bearer == "Bearer fresh" ? Reply.ok : Reply.unauthorized
            }
        }
        try await rig.signIn()
        let _: OK = try await rig.client.get("/api/v1/me")
        await rig.session.signOut().value
        for request in rig.transport.requests where request.cookie != nil {
            #expect(request.path.hasPrefix("/api/v1/auth/"))
            #expect(request.url?.host() == "api.test")
        }
        #expect(rig.transport.requests.filter { $0.cookie != nil }.count == 2)
    }

    @Test(arguments: Array(AuthSession.cookiePaths)) func refusesPathsThatWriteTheCookie(path: String) async {
        let rig = Rig { _ in Reply.session() }
        guard case .invalidRequest = await expectAPIError(nil, { try await rig.client.send(.post, path) }) else { Issue.record("allowed"); return }
        #expect(rig.transport.requests.isEmpty)
    }

    @Test(arguments: ["api/v1/x", "//evil.test/x", "/api/../x", "/a/./b"]) func refusesOddPaths(path: String) async {
        let rig = Rig { _ in Reply.ok }
        guard case .invalidRequest = await expectAPIError(nil, { try await rig.client.send(.get, path) }) else { Issue.record("allowed"); return }
    }

    /// Under /auth, but it needs the session like any other request.
    @Test func confirmingAnEmailRefreshesTheSession() async throws {
        let rig = Rig { request in
            switch request.path {
            case login: Reply.session(access: "stale")
            case refresh: Reply.session(access: "fresh", refresh: "refresh-2")
            default: request.bearer == "Bearer fresh" ? Reply.ok : Reply.unauthorized
            }
        }
        try await rig.signIn()
        try await rig.client.send(.post, "/api/v1/auth/verify-email", body: ["token": "t"])
        #expect(rig.transport.requests(to: "/api/v1/auth/verify-email").count == 2)
    }

    @Test func refusalsAreReportedWithWhoseTheyAre() async throws {
        let rig = Rig { request in
            request.path == login ? Reply.session(user: "alice") : Reply.error(403, "EMAIL_NOT_VERIFIED")
        }
        let seen = Mutex<[String]>([])
        rig.client.onRefusal { code, userID in seen.withLock { $0.append("\(code) \(userID)") } }
        _ = await expectAPIError(.emailNotVerified) { try await rig.client.send(.post, "/x") }
        #expect(seen.withLock { $0 } == []) // nobody is signed in
        try await rig.signIn()
        _ = await expectAPIError(.emailNotVerified) { try await rig.client.send(.post, "/x") }
        #expect(seen.withLock { $0 } == ["EMAIL_NOT_VERIFIED alice"])
        rig.client.onRefusal(nil)
        _ = await expectAPIError(.emailNotVerified) { try await rig.client.send(.post, "/x") }
        #expect(seen.withLock { $0 }.count == 1)
    }

    @Test func retriesOnlyOnce() async throws {
        let rig = Rig { request in
            switch request.path {
            case login, refresh: Reply.session(access: UUID().uuidString)
            default: Reply.unauthorized
            }
        }
        try await rig.signIn()
        _ = await expectAPIError(.unauthorized) { try await rig.client.send(.get, "/api/v1/me") }
        #expect(rig.transport.requests(to: "/api/v1/me").count == 2)
        #expect(rig.transport.requests(to: refresh).count == 1)
        #expect(await rig.session.user != nil)
    }

    @Test func aRefusedRefreshEndsTheSession() async throws {
        let rig = Rig { $0.path == login ? Reply.session() : Reply.unauthorized }
        try await rig.signIn()
        _ = await expectAPIError(.unauthorized) { try await rig.client.send(.get, "/api/v1/me") }
        #expect(await rig.session.user == nil)
        #expect(await rig.session.snapshot.message == "Your session has expired. Please log in again.")
        #expect(rig.store.token == nil)
        #expect(rig.transport.requests(to: "/api/v1/me").count == 1)
    }

    @Test func offlineDuringARefreshKeepsTheSession() async throws {
        let rig = Rig { request in
            switch request.path {
            case login: return Reply.session()
            case refresh: throw URLError(.timedOut)
            default: return Reply.unauthorized
            }
        }
        try await rig.signIn()
        let e = await expectAPIError { try await rig.client.send(.get, "/api/v1/me") }
        #expect(e == .network(URLError(.timedOut)))
        #expect(await rig.session.user != nil)
        #expect(rig.store.token == "refresh-1")
    }

    @Test func noRetryAfterSignOutDuringTheRefresh() async throws {
        let gate = Gate()
        let rig = Rig { request in
            switch request.path {
            case login: return Reply.session()
            case refresh: await gate.wait(); return Reply.session(access: "fresh", refresh: "refresh-2")
            case AuthSession.logoutPath: return Reply.noContent
            default: return Reply.unauthorized
            }
        }
        try await rig.signIn()
        let task = Task { try await rig.client.send(.post, "/api/v1/offers") }
        await eventually("refreshing") { rig.transport.requests(to: refresh).count == 1 }
        let server = await rig.session.signOut()
        await gate.open()
        _ = await expectAPIError(.unauthorized) { try await task.value }
        await server.value
        #expect(rig.transport.requests(to: "/api/v1/offers").count == 1)
        #expect(rig.store.token == nil)
    }

    @Test func noRetryAsAnotherPersonEvenIfTheRefreshAnswersForOne() async throws {
        let rig = Rig { request in
            switch request.path {
            case login: Reply.session(user: "alice", access: "a")
            case refresh: Reply.session(user: "bob", access: "b")
            default: Reply.unauthorized
            }
        }
        try await rig.signIn()
        _ = await expectAPIError(.unauthorized) { try await rig.client.send(.post, "/api/v1/offers") }
        #expect(rig.transport.requests(to: "/api/v1/offers").count == 1)
    }

    @Test func suspensionSignsOut() async throws {
        let rig = Rig { $0.path == login ? Reply.session() : Reply.error(403, "ACCOUNT_SUSPENDED", "Suspended.") }
        try await rig.signIn()
        _ = await expectAPIError(.accountSuspended) { try await rig.client.send(.get, "/api/v1/me") }
        #expect(await rig.session.snapshot.message == "Suspended.")
        #expect(await rig.session.user == nil)
        #expect(rig.store.token == nil)
    }

    @Test func aLateSuspensionOfAnOldTokenIsIgnored() async throws {
        let gate = Gate()
        let logins = Counter()
        let rig = Rig { request in
            if request.path == login { let n = logins.next(); return Reply.session(user: "u\(n)", access: "t\(n)", refresh: "r\(n)") }
            await gate.wait()
            return Reply.error(403, "ACCOUNT_SUSPENDED")
        }
        try await rig.signIn()
        let task = Task { try await rig.client.send(.get, "/api/v1/me") }
        await eventually("sent") { rig.transport.requests(to: "/api/v1/me").count == 1 }
        try await rig.signIn()
        await gate.open()
        _ = await expectAPIError(.accountSuspended) { try await task.value }
        #expect(await rig.session.user?.id == "u2")
        #expect(rig.store.token == "r2")
    }

    @Test(arguments: ["MFA_REQUIRED", "MFA_STEP_UP_REQUIRED", "EMAIL_NOT_VERIFIED", "FORBIDDEN"])
    func other403sKeepTheSession(code: String) async throws {
        let rig = Rig { $0.path == login ? Reply.session() : Reply.error(403, code) }
        try await rig.signIn()
        _ = await expectAPIError(.init(rawValue: code)) { try await rig.client.send(.get, "/api/v1/admin/queues") }
        #expect(await rig.session.user != nil)
    }

    @Test func errorDetails() async {
        let limited = Rig { _ in Reply.error(429, "RATE_LIMITED", "Slow down.", headers: ["retry-after": "42"]) }
        let e = await expectAPIError(.rateLimited) { try await limited.client.send(.get, "/x") }
        #expect(e?.status == 429)
        #expect(e?.retryAfter == 42)
        #expect(e?.message == "Slow down.")

        let missing = Rig { _ in
            HTTPResponse(status: 403, body: Data(#"{"error":{"code":"BUYER_REQUIREMENTS_NOT_MET","message":"m","missing":["identity"]}}"#.utf8))
        }
        #expect(await expectAPIError("BUYER_REQUIREMENTS_NOT_MET") { try await missing.client.send(.get, "/x") }?.missing == ["identity"])

        let html = Rig { _ in HTTPResponse(status: 502, body: Data("<html>".utf8)) }
        let bad = await expectAPIError(.unknown) { try await html.client.send(.get, "/x") }
        #expect(bad?.status == 502)
    }

    @Test func networkDecodingAndCancellationAreDistinct() async {
        let offline = Rig { _ in throw URLError(.notConnectedToInternet) }
        #expect(await expectAPIError { try await offline.client.send(.get, "/x") }?.isNetwork == true)

        let odd = Rig { _ in HTTPResponse(status: 200, body: Data(#"{"ok":"secret"}"#.utf8)) }
        let e = await expectAPIError { _ = try await odd.client.get("/x", as: OK.self) }
        #expect(e == .decoding("OK: unexpected value at ok"))

        let cancelled = Rig { _ in throw URLError(.cancelled) }
        await #expect(throws: CancellationError.self) { try await cancelled.client.send(.get, "/x") }
    }
}
