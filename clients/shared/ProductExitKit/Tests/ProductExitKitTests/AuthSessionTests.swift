import Foundation
import Testing
@testable import ProductExitKit

private let login = AuthSession.loginPath, mfa = AuthSession.mfaPath
private let refresh = AuthSession.refreshPath, logout = AuthSession.logoutPath
private let signup = AuthSession.signupPath, password = AuthSession.passwordPath

@Suite(.timeLimit(.minutes(1))) struct SignInTests {
    @Test func signInSavesTheCookieAndSendsOnlyKnownFields() async throws {
        let rig = Rig { _ in Reply.session() }
        let result = try await rig.session.signIn(email: "a@x.test", password: "pw")
        guard case .signedIn(let user) = result else { Issue.record("not signed in"); return }
        #expect(user.id == "alice")
        #expect(rig.store.token == "refresh-1")
        // The server refuses unknown fields.
        #expect(rig.transport.requests[0].json == ["email": "a@x.test", "password": "pw"])
        #expect(rig.transport.requests[0].cookie == nil)
    }

    @Test func mfaByCodeAndRecoveryCode() async throws {
        let rig = Rig { $0.path == login ? Reply.mfa : Reply.session() }
        guard case .mfaRequired(let challenge) = try await rig.session.signIn(email: "a", password: "p") else { Issue.record("no mfa"); return }
        #expect(await rig.session.user == nil)
        #expect(rig.store.token == nil)
        _ = try await rig.session.signIn(challenge, with: .code(" 123 456 "))
        _ = try await rig.session.signIn(challenge, with: .recoveryCode("abcd-efgh "))
        let sent = rig.transport.requests(to: mfa).map(\.json)
        #expect(sent == [["mfaToken": "challenge", "code": "123456"], ["mfaToken": "challenge", "recoveryCode": "abcd-efgh"]])
        #expect(rig.store.token == "refresh-1")
    }

    @Test func wrongPasswordLeavesNothing() async throws {
        let rig = Rig { _ in Reply.error(401, "UNAUTHORIZED", "Invalid email or password.") }
        let e = await expectAPIError(.unauthorized) { try await rig.signIn() }
        #expect(e?.message == "Invalid email or password.")
        #expect(rig.store.token == nil)
        #expect(rig.transport.requests.count == 1)
    }

    @Test func aTokenThatCantBeSavedIsRevokedNotUsed() async throws {
        let rig = Rig { $0.path == login ? Reply.session() : Reply.noContent }
        rig.store.state.withLock { $0.failSave = true }
        let e = await expectAPIError { try await rig.signIn() }
        #expect(e == .storage("Token store"))
        #expect(await rig.session.user == nil)
        #expect(rig.transport.requests(to: logout).first?.cookie == "bts_refresh=refresh-1")
    }

    @Test func aCancelledCallerStillFinishesSigningIn() async throws {
        let gate = Gate()
        let rig = Rig { _ in await gate.wait(); try Task.checkCancellation(); return Reply.session() }
        let task = Task { try await rig.signIn() }
        await eventually("sent") { !rig.transport.requests.isEmpty }
        task.cancel()
        await gate.open()
        _ = try? await task.value
        #expect(rig.store.token == "refresh-1")
        #expect(await rig.session.user?.id == "alice")
    }
}

@Suite(.timeLimit(.minutes(1))) struct RestoreTests {
    @Test func noTokenMeansSignedOutWithoutARequest() async {
        let rig = Rig { _ in Reply.ok }
        #expect(await rig.session.restore() == .signedOut(message: nil))
        #expect(rig.transport.requests.isEmpty)
    }

    @Test func restoresAndRotates() async {
        let rig = Rig(token: "old") { _ in Reply.session(refresh: "new") }
        guard case .signedIn = await rig.session.restore() else { Issue.record("not restored"); return }
        #expect(rig.store.token == "new")
        let sent = rig.transport.requests[0]
        #expect(sent.cookie == "bts_refresh=old")
        #expect(sent.url?.absoluteString == "https://api.test/api/v1/auth/refresh")
        #expect(sent.httpMethod == "POST")
        #expect(sent.bearer == nil)
    }

    @Test func offlineKeepsTheTokenAndCanBeRetried() async {
        let calls = Counter()
        let rig = Rig(token: "old") { _ in
            if calls.next() <= 2 { throw URLError(.notConnectedToInternet) }
            return Reply.session(refresh: "new")
        }
        #expect(await rig.session.restore() == .offline(.network(URLError(.notConnectedToInternet))))
        #expect(rig.store.token == "old")
        guard case .signedIn = await rig.session.restore() else { Issue.record("retry failed"); return }
    }

    @Test(arguments: [500, 502, 503, 429, 400, 302]) func otherFailuresNeverSignOut(status: Int) async {
        let rig = Rig(token: "old") { _ in Reply.error(status) }
        guard case .offline(let error) = await rig.session.restore() else { Issue.record("expected offline"); return }
        #expect(error.status == status)
        #expect(rig.store.token == "old")
        #expect(rig.transport.requests.count == (status >= 500 ? 2 : 1))
    }

    @Test(arguments: [401, 403]) func refusalSignsOut(status: Int) async {
        let rig = Rig(token: "old") { _ in Reply.error(status, "X", "Over.") }
        #expect(await rig.session.restore() == .signedOut(message: "Over."))
        #expect(rig.store.token == nil)
        #expect(rig.transport.requests.count == 1)
    }

    @Test func aLockedKeychainIsNotSignedOut() async {
        let rig = Rig(token: "old") { _ in Reply.session() }
        rig.store.state.withLock { $0.failLoad = true }
        #expect(await rig.session.restore() == .offline(.storage("Token store")))
        rig.store.state.withLock { $0.failLoad = false }
        guard case .signedIn = await rig.session.restore() else { Issue.record("retry failed"); return }
    }
}

@Suite(.timeLimit(.minutes(1))) struct RefreshTests {
    @Test func concurrent401sShareOneRefresh() async throws {
        let rig = Rig { request in
            switch request.path {
            case login: Reply.session(access: "stale")
            case refresh: Reply.session(access: "fresh", refresh: "refresh-2")
            default: request.bearer == "Bearer fresh" ? Reply.ok : Reply.unauthorized
            }
        }
        try await rig.signIn()
        try await withThrowingTaskGroup(of: OK.self) { group in
            for _ in 0..<20 { group.addTask { try await rig.client.get("/api/v1/me") } }
            for try await ok in group { #expect(ok.ok) }
        }
        #expect(rig.transport.requests(to: refresh).count == 1)
        #expect(rig.store.saves == ["refresh-1", "refresh-2"])
    }

    @Test func oneRetryAfterANetworkErrorWithTheSameToken() async {
        let calls = Counter()
        let rig = Rig(token: "old") { _ in
            if calls.next() == 1 { throw URLError(.networkConnectionLost) }
            return Reply.session(refresh: "new")
        }
        guard case .signedIn = await rig.session.restore() else { Issue.record("not restored"); return }
        #expect(rig.transport.requests.map(\.cookie) == ["bts_refresh=old", "bts_refresh=old"])
        #expect(rig.sleeps.all == [.milliseconds(500)])
    }

    @Test func aRetryThatIsRefusedSignsOut() async {
        let calls = Counter()
        let rig = Rig(token: "old") { _ in calls.next() == 1 ? Reply.error(503) : Reply.unauthorized }
        guard case .signedOut = await rig.session.restore() else { Issue.record("not signed out"); return }
        #expect(rig.store.token == nil)
    }

    @Test func theRotatedTokenIsSavedEvenWhenTheBodyCantBeRead() async {
        let rig = Rig(token: "old") { _ in
            HTTPResponse(status: 200, headers: ["Set-Cookie": "bts_refresh=new; Path=/"], body: Data("{}".utf8))
        }
        guard case .offline(.decoding) = await rig.session.restore() else { Issue.record("expected decoding"); return }
        #expect(rig.store.token == "new")
    }

    @Test func theTokenIsSavedBeforeTheSessionIsVisible() async {
        let rig = Rig(token: "old") { _ in Reply.session(refresh: "new") }
        var stream = await rig.session.snapshots().makeAsyncIterator()
        _ = await stream.next()
        async let restored = rig.session.restore()
        #expect(await stream.next()?.user != nil)
        #expect(rig.store.token == "new")
        _ = await restored
    }

    @Test func aFailedSaveIsNotUsedAndNeverReplaysTheOldToken() async {
        let calls = Counter()
        let rig = Rig(token: "old") { _ in Reply.session(refresh: "new-\(calls.next())") }
        rig.store.state.withLock { $0.failSave = true }
        #expect(await rig.session.restore() == .offline(.storage("Token store")))
        #expect(await rig.session.user == nil)
        // Still failing: nothing is sent until the token can be saved.
        _ = await rig.session.restore()
        #expect(rig.transport.requests.count == 1)
        rig.store.state.withLock { $0.failSave = false }
        guard case .signedIn = await rig.session.restore() else { Issue.record("not restored"); return }
        #expect(rig.transport.requests.map(\.cookie) == ["bts_refresh=old", "bts_refresh=new-1"])
        #expect(rig.store.saves == ["new-1", "new-2"])
    }

    @Test func cancellingTheCallerDoesNotAbandonTheRotation() async {
        let gate = Gate()
        let rig = Rig(token: "old") { _ in await gate.wait(); try Task.checkCancellation(); return Reply.session(refresh: "new") }
        let task = Task { await rig.session.restore() }
        await eventually("sent") { !rig.transport.requests.isEmpty }
        task.cancel()
        await gate.open()
        _ = await task.value
        #expect(rig.store.token == "new")
    }

    @Test func cookieWritersRunOneAtATime() async throws {
        let rig = Rig(token: "old") { request in
            try? await Task.sleep(for: .milliseconds(5))
            return request.path == logout ? Reply.noContent : Reply.session()
        }
        await withTaskGroup(of: Void.self) { group in
            for i in 0..<12 {
                group.addTask {
                    switch i % 3 {
                    case 0: _ = await rig.session.restore()
                    case 1: try? await rig.signIn()
                    default: await rig.session.signOut().value
                    }
                }
            }
        }
        #expect(rig.transport.maxCookieOverlap == 1)
    }

    @Test func anExpiredTokenIsRefreshedBeforeUse() async throws {
        let clock = Counter() // each read is 2 minutes later
        let rig = Rig(now: { Date(timeIntervalSince1970: 4_000_000_000 + Double(clock.next()) * 120) }) { request in
            switch request.path {
            case login: Reply.session(access: "stale", expires: "2026-01-01T00:00:00Z")
            case refresh: Reply.session(access: "fresh")
            default: Reply.ok
            }
        }
        try await rig.signIn()
        let _: OK = try await rig.client.get("/api/v1/listings")
        #expect(rig.transport.requests.last?.bearer == "Bearer fresh")
    }

    @Test func aWrongClockDoesNotRefreshOnEveryRequest() async throws {
        let rig = Rig { $0.path == login ? Reply.session(expires: "2020-01-01T00:00:00Z") : Reply.ok }
        try await rig.signIn()
        for _ in 0..<3 { let _: OK = try await rig.client.get("/api/v1/listings") }
        #expect(rig.transport.requests(to: refresh).isEmpty)
    }
}

@Suite(.timeLimit(.minutes(1))) struct SignOutTests {
    @Test func signsOutAtOnceAndTellsTheServer() async throws {
        let gate = Gate()
        let rig = Rig { request in
            if request.path == logout { await gate.wait(); return Reply.noContent }
            return Reply.session()
        }
        try await rig.signIn()
        let server = await rig.session.signOut()
        #expect(await rig.session.user == nil)
        #expect(rig.store.token == nil)
        await gate.open()
        await server.value
        #expect(rig.transport.requests(to: logout).map(\.cookie) == ["bts_refresh=refresh-1"])
    }

    @Test func worksOffline() async throws {
        let rig = Rig { request in
            if request.path == logout { throw URLError(.notConnectedToInternet) }
            return Reply.session()
        }
        try await rig.signIn()
        await rig.session.signOut().value
        #expect(rig.store.token == nil)
        #expect(await rig.session.restore() == .signedOut(message: nil))
    }

    @Test func aFailedDeleteDoesNotBringTheSessionBack() async throws {
        let rig = Rig { _ in Reply.session() }
        try await rig.signIn()
        rig.store.state.withLock { $0.failDelete = true }
        await rig.session.signOut().value
        #expect(await rig.session.restore() == .signedOut(message: nil))
    }

    @Test func beatsARefreshInFlight() async throws {
        let gate = Gate()
        let rig = Rig(token: "old") { request in
            if request.path == logout { return Reply.noContent }
            await gate.wait()
            return Reply.session(refresh: "new")
        }
        async let restored = rig.session.restore()
        await eventually("refresh sent") { rig.transport.requests(to: refresh).count == 1 }
        let server = await rig.session.signOut()
        await settle()
        #expect(rig.transport.requests(to: logout).isEmpty) // waits its turn
        await gate.open()
        await server.value
        #expect(await restored == .signedOut(message: nil))
        #expect(await rig.session.user == nil)
        #expect(rig.store.token == nil)
        #expect(rig.store.saves.isEmpty)
        // Revoking the old token revokes the successor too.
        #expect(rig.transport.requests(to: logout).map(\.cookie) == ["bts_refresh=old"])
    }

    @Test func stopsARefreshFromRetrying() async {
        let gate = Gate()
        let rig = Rig(token: "old") { request in
            if request.path == logout { return Reply.noContent }
            await gate.wait()
            return Reply.error(503)
        }
        async let restored = rig.session.restore()
        await eventually("refresh sent") { rig.transport.requests(to: refresh).count == 1 }
        let server = await rig.session.signOut()
        await gate.open()
        await server.value
        _ = await restored
        #expect(rig.transport.requests(to: refresh).count == 1)
    }

    @Test func beatsASignInInFlight() async {
        let gate = Gate()
        let rig = Rig { request in
            if request.path == logout { return Reply.noContent }
            await gate.wait()
            return Reply.session()
        }
        let task = Task { try await rig.signIn() }
        await eventually("sent") { !rig.transport.requests.isEmpty }
        await rig.session.signOut()
        await gate.open()
        let e = await expectAPIError { try await task.value }
        #expect(e == .sessionChanged)
        #expect(rig.store.token == nil)
        #expect(await rig.session.user == nil)
        // The session the server made is ended.
        #expect(rig.transport.requests(to: logout).map(\.cookie) == ["bts_refresh=refresh-1"])
    }
}

@Suite(.timeLimit(.minutes(1))) struct SignInDuringRefreshTests {
    @Test func signInBeatsARefreshInFlight() async throws {
        let gate = Gate()
        let rig = Rig(token: "old-a") { request in
            if request.path == refresh { await gate.wait(); return Reply.session(user: "alice", access: "a", refresh: "new-a") }
            return Reply.session(user: "bob", access: "b", refresh: "bob-1")
        }
        async let restored = rig.session.restore()
        await eventually("refresh sent") { rig.transport.requests(to: refresh).count == 1 }
        async let signedIn: Void = rig.signIn("bob")
        await settle()
        #expect(rig.transport.requests(to: login).isEmpty) // one at a time
        await gate.open()
        _ = await restored
        try await signedIn
        #expect(await rig.session.user?.id == "bob")
        #expect(rig.store.token == "bob-1")
    }

    @Test func aRefreshQueuedBehindASignInIsDropped() async throws {
        let gate = Gate()
        let logins = Counter()
        let rig = Rig { request in
            switch request.path {
            case login:
                if logins.next() == 1 { return Reply.session(user: "alice", access: "stale") }
                await gate.wait()
                return Reply.session(user: "bob", access: "b", refresh: "bob-1")
            case refresh: return Reply.session(user: "bob", access: "bad", refresh: "bad")
            default: return request.bearer == "Bearer stale" ? Reply.unauthorized : Reply.ok
            }
        }
        try await rig.signIn()
        async let second: Void = rig.signIn("bob")
        await eventually("second sign-in sent") { rig.transport.requests(to: login).count == 2 }
        let alices = Task { try await rig.client.send(.post, "/api/v1/offers") }
        await eventually("alice refused") { rig.transport.requests(to: "/api/v1/offers").count == 1 }
        await settle()
        await gate.open()
        try await second
        // Alice's request is not sent again as Bob.
        _ = await expectAPIError(.unauthorized) { try await alices.value }
        #expect(rig.transport.requests(to: "/api/v1/offers").map(\.bearer) == ["Bearer stale"])
        #expect(rig.transport.requests(to: refresh).isEmpty)
        #expect(rig.store.token == "bob-1")
    }

    @Test func aRefreshAfterASignOutAndSignInDoesNotJoinTheOldOne() async throws {
        let gate = Gate()
        let refreshes = Counter()
        let rig = Rig(token: "old-a") { request in
            switch request.path {
            case refresh:
                if refreshes.next() == 1 { await gate.wait(); return Reply.session(user: "alice", refresh: "new-a") }
                return Reply.session(user: "bob", access: "bob-fresh", refresh: "bob-2")
            case login: return Reply.session(user: "bob", access: "bob-stale", refresh: "bob-1")
            case logout: return Reply.noContent
            default: return request.bearer == "Bearer bob-fresh" ? Reply.ok : Reply.unauthorized
            }
        }
        async let restored = rig.session.restore()
        await eventually("refresh sent") { rig.transport.requests(to: refresh).count == 1 }
        await rig.session.signOut()
        async let signedIn: Void = rig.signIn("bob")
        await gate.open()
        try await signedIn
        _ = await restored
        let ok: OK = try await rig.client.get("/api/v1/me")
        #expect(ok.ok)
        #expect(rig.transport.requests(to: refresh).map(\.cookie) == ["bts_refresh=old-a", "bts_refresh=bob-1"])
        #expect(rig.store.token == "bob-2")
    }
}

@Suite(.timeLimit(.minutes(1))) struct SignUpTests {
    private let form = Signup(
        displayName: "Alice", email: "a@x.test", password: "a long password", acceptedTermsVersion: 2,
        acceptedPrivacyVersion: 3, country: "US", eligibilityAttested: true
    )

    private func keys(_ request: URLRequest) throws -> Set<String> {
        Set(try #require(JSONSerialization.jsonObject(with: request.httpBody ?? Data()) as? [String: Any]).keys)
    }

    @Test func theTokenIsSavedBeforeThePersonIsAnnounced() async throws {
        let rig = Rig { _ in Reply.session() }
        var stream = await rig.session.snapshots().makeAsyncIterator()
        _ = await stream.next()
        async let user = rig.session.signUp(form)
        #expect(await stream.next()?.user?.id == "alice")
        #expect(rig.store.token == "refresh-1")
        #expect(try await user.id == "alice")
        #expect(rig.transport.requests.map(\.path) == [signup])
        #expect(rig.transport.requests[0].cookie == nil)
    }

    @Test func sendsOnlyWhatIsSet() async throws {
        let rig = Rig { _ in Reply.session() }
        _ = try await rig.session.signUp(form)
        let always: Set = ["displayName", "email", "password", "acceptedTermsVersion", "acceptedPrivacyVersion", "country", "eligibilityAttested"]
        #expect(try keys(rig.transport.requests[0]) == always)
        _ = try await rig.session.signUp(Signup(
            displayName: "A", email: "a", password: "p", acceptedTermsVersion: 1, acceptedPrivacyVersion: 1, country: "US",
            eligibilityAttested: true, turnstileToken: "t", referralCode: "ABCD1234"
        ))
        #expect(try keys(rig.transport.requests[1]) == always.union(["turnstileToken", "referralCode"]))
    }

    @Test func aRefusalLeavesNothing() async {
        let rig = Rig { _ in Reply.error(409, "CONFLICT") }
        _ = await expectAPIError(.conflict) { _ = try await rig.session.signUp(form) }
        #expect(await rig.session.user == nil)
        #expect(rig.store.token == nil)
    }

    @Test func aSignOutMeanwhileWins() async {
        let gate = Gate()
        let rig = Rig { request in
            if request.path == logout { return Reply.noContent }
            await gate.wait()
            return Reply.session()
        }
        let task = Task { _ = try await rig.session.signUp(form) }
        await eventually("sent") { !rig.transport.requests.isEmpty }
        await rig.session.signOut()
        await gate.open()
        #expect(await expectAPIError { try await task.value } == .sessionChanged)
        #expect(rig.store.token == nil)
        #expect(rig.transport.requests(to: logout).map(\.cookie) == ["bts_refresh=refresh-1"])
    }

    @Test func thePasswordIsNeverPrinted() {
        var dumped = ""
        dump(form, to: &dumped)
        for text in ["\(form)", String(reflecting: form), dumped] { #expect(!text.contains("a long password")) }
    }
}

@Suite(.timeLimit(.minutes(1))) struct ChangePasswordTests {
    /// Each refresh gives access-N and refresh-N, from 2. `change` answers the password change.
    private func rig(_ change: @escaping @Sendable (URLRequest) async throws -> HTTPResponse = { _ in Reply.noContent }) -> Rig {
        let refreshes = Counter()
        return Rig { request in
            switch request.path {
            case login: return Reply.session(user: request.json["email"]!)
            case refresh:
                let n = refreshes.next() + 1
                return Reply.session(access: "access-\(n)", refresh: "refresh-\(n)")
            case password: return try await change(request)
            case logout: return Reply.noContent
            default: return Reply.ok
            }
        }
    }

    @Test func sendsTheLiveTokenAndKeepsTheSession() async throws {
        let rig = rig()
        try await rig.signIn()
        try await rig.session.changePassword(current: "old", new: "new")
        let sent = rig.transport.requests(to: password)
        #expect(sent.map(\.json) == [["currentPassword": "old", "newPassword": "new"]])
        #expect(sent.map(\.cookie) == ["bts_refresh=refresh-2"])
        #expect(sent.map(\.bearer) == ["Bearer access-2"])
        #expect(sent[0].url?.absoluteString == "https://api.test/api/v1/me/password")
        #expect(sent[0].httpMethod == "POST")
        #expect(await rig.session.user?.id == "alice")
        #expect(rig.store.token == "refresh-2")
    }

    @Test func noOtherPathCarriesTheCookie() async throws {
        let rig = rig()
        try await rig.signIn()
        try await rig.session.changePassword(current: "old", new: "new")
        for path in ["/api/v1/me", "/api/v1/me/password-hint", "/api/v1/me/sessions"] {
            try await rig.client.send(.post, path)
        }
        await rig.session.signOut().value
        let carriers = Set(rig.transport.requests.filter { $0.cookie != nil }.map(\.path))
        #expect(carriers == [refresh, password, logout])
    }

    /// Without the cookie the server would end this session too.
    @Test func theClientRefusesToSendItWithoutTheCookie() async throws {
        let rig = rig()
        try await rig.signIn()
        let error = await expectAPIError { try await rig.client.send(.post, password) }
        guard case .invalidRequest = error else { Issue.record("expected invalidRequest"); return }
        #expect(rig.transport.requests(to: password).isEmpty)
    }

    /// What can go wrong once the request is on its way, without saying whether the password changed.
    enum Unclear: CaseIterable {
        case lost, cancelled, unreadable, serverError, badGateway, redirect

        func answer() throws -> HTTPResponse {
            switch self {
            case .lost: throw URLError(.networkConnectionLost)
            case .cancelled: throw URLError(.cancelled)
            case .unreadable: throw APIError.decoding("?")
            case .serverError: Reply.error(500)
            case .badGateway: HTTPResponse(status: 502)
            case .redirect: HTTPResponse(status: 302)
            }
        }

        func matches(_ cause: APIError) -> Bool {
            switch self {
            case .lost: cause == .network(URLError(.networkConnectionLost))
            case .cancelled: cause == .network(URLError(.cancelled))
            case .unreadable: cause == .decoding("?")
            case .serverError: cause.status == 500
            case .badGateway: cause.status == 502
            case .redirect: cause.status == 302
            }
        }
    }

    @Test(arguments: Unclear.allCases) func anUnclearAnswerSaysSoAndKeepsTheSession(_ unclear: Unclear) async throws {
        let rig = rig { _ in try unclear.answer() }
        try await rig.signIn()
        let error = await #expect(throws: PasswordChangeUnconfirmed.self) {
            try await rig.session.changePassword(current: "old", new: "new")
        }
        #expect(error.map { unclear.matches($0.cause) } == true)
        #expect(error?.userMessage == error?.message)
        #expect(rig.transport.requests(to: password).count == 1) // it may have worked, so never sent again by itself
        #expect(await rig.session.user?.id == "alice")
        #expect(rig.store.token == "refresh-2")
    }

    @Test(arguments: [(400, "VALIDATION_FAILED"), (401, "UNAUTHORIZED"), (403, "MFA_STEP_UP_REQUIRED"), (429, "RATE_LIMITED")])
    func aRefusalIsThrownAndKeepsTheSession(status: Int, code: String) async throws {
        let rig = rig { _ in Reply.error(status, code) }
        try await rig.signIn()
        _ = await expectAPIError(.init(rawValue: code)) { try await rig.session.changePassword(current: "old", new: "new") }
        #expect(rig.transport.requests(to: password).count == 1)
        #expect(await rig.session.user?.id == "alice")
        #expect(rig.store.token == "refresh-2")
    }

    @Test func aSuspendedAccountIsSignedOut() async throws {
        let rig = rig { _ in Reply.error(403, "ACCOUNT_SUSPENDED", "Suspended.") }
        try await rig.signIn()
        _ = await expectAPIError(.accountSuspended) { try await rig.session.changePassword(current: "old", new: "new") }
        #expect(await rig.session.snapshot.message == "Suspended.")
        #expect(rig.store.token == nil)
    }

    /// The server may have rotated the saved token already. Sent as it is, it would keep no session alive.
    @Test func nothingIsSentWhenTheTokenCantBeConfirmed() async throws {
        let rig = Rig { request in
            if request.path == login { return Reply.session() }
            throw URLError(.notConnectedToInternet)
        }
        try await rig.signIn()
        let error = await expectAPIError { try await rig.session.changePassword(current: "old", new: "new") }
        #expect(error?.isNetwork == true)
        #expect(rig.transport.requests(to: password).isEmpty)
        #expect(rig.store.token == "refresh-1")
    }

    @Test func aSessionThatHasEndedSendsNothing() async throws {
        let rig = Rig { $0.path == login ? Reply.session() : Reply.error(401, "UNAUTHORIZED", "Over.") }
        try await rig.signIn()
        #expect(await expectAPIError { try await rig.session.changePassword(current: "old", new: "new") } == .sessionChanged)
        #expect(await rig.session.snapshot.message == "Over.")
        #expect(rig.transport.requests(to: password).isEmpty)
    }

    @Test func nobodySignedInSendsNothing() async {
        let rig = rig()
        #expect(await expectAPIError { try await rig.session.changePassword(current: "old", new: "new") } == .sessionChanged)
        #expect(rig.transport.requests.isEmpty)
    }

    @Test func aRefreshWaitsForIt() async throws {
        let gate = Gate()
        let rig = rig { _ in await gate.wait(); return Reply.noContent }
        try await rig.signIn()
        let stale = try #require(try await rig.session.credential())
        async let changed: Void = rig.session.changePassword(current: "old", new: "new")
        await eventually("sent") { rig.transport.requests(to: password).count == 1 }
        let latest = try #require(try await rig.session.credential(replacing: stale))
        async let fresh = rig.session.credential(replacing: latest)
        await settle()
        #expect(rig.transport.requests(to: refresh).count == 1)
        await gate.open()
        try await changed
        #expect(try await fresh?.accessToken == "access-3")
        #expect(rig.transport.maxCookieOverlap == 1)
    }

    @Test func aSignOutMeanwhileWinsAndEndsTheKeptSession() async throws {
        let gate = Gate()
        let rig = rig { _ in await gate.wait(); return Reply.noContent }
        try await rig.signIn()
        async let changed: Void = rig.session.changePassword(current: "old", new: "new")
        await eventually("sent") { rig.transport.requests(to: password).count == 1 }
        let server = await rig.session.signOut()
        await gate.open()
        try await changed // the server did change it
        await server.value
        #expect(await rig.session.user == nil)
        #expect(rig.store.token == nil)
        #expect(rig.transport.requests(to: logout).map(\.cookie) == ["bts_refresh=refresh-2"])
    }

    @Test func isNeverSentAsSomeoneWhoSignedInMeanwhile() async throws {
        let gate = Gate()
        let logins = Counter()
        let rig = Rig { request in
            guard request.path == login else { return Reply.session() }
            if logins.next() == 2 { await gate.wait() }
            return Reply.session(user: request.json["email"]!)
        }
        try await rig.signIn()
        async let bob: Void = rig.signIn("bob")
        await eventually("bob is signing in") { rig.transport.requests(to: login).count == 2 }
        let change = Task { try await rig.session.changePassword(current: "old", new: "new") }
        await settle()
        await gate.open()
        try await bob
        #expect(await expectAPIError { try await change.value } == .sessionChanged)
        #expect(rig.transport.requests(to: password).isEmpty)
    }

    @Test func aCancelledCallerDoesNotAbandonIt() async throws {
        let gate = Gate()
        let rig = rig { _ in await gate.wait(); try Task.checkCancellation(); return Reply.noContent }
        try await rig.signIn()
        let task = Task { try await rig.session.changePassword(current: "old", new: "new") }
        await eventually("sent") { rig.transport.requests(to: password).count == 1 }
        task.cancel()
        await gate.open()
        try await task.value
    }
}
