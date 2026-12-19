import Foundation
import Testing
@testable import ProductExitKit

private let login = AuthSession.loginPath, mfa = AuthSession.mfaPath, refresh = AuthSession.refreshPath

@MainActor
@Suite(.timeLimit(.minutes(1))) struct SessionModelTests {
    private func model(_ rig: Rig, rejecting: @escaping @MainActor (User) -> String? = { _ in nil }) -> SessionModel {
        SessionModel(session: rig.session, client: rig.client, rejecting: rejecting)
    }

    @Test func launchSignedOut() async {
        let model = model(Rig { _ in Reply.ok })
        #expect(model.phase == .restoring)
        await model.restore()
        #expect(model.phase == .signedOut(message: nil))
    }

    @Test func launchSignedIn() async {
        let model = model(Rig(token: "old") { _ in Reply.session() })
        await model.restore()
        #expect(model.user?.id == "alice")
    }

    @Test func launchOfflineThenRetry() async {
        let calls = Counter()
        let model = model(Rig(token: "old") { _ in
            if calls.next() <= 2 { throw URLError(.notConnectedToInternet) }
            return Reply.session()
        })
        await model.restore()
        #expect(model.phase == .offline(message: APIError.network(URLError(.unknown)).message))
        await model.restore()
        #expect(model.user?.id == "alice")
    }

    @Test func launchWithADeadSessionSaysWhy() async {
        let model = model(Rig(token: "old") { _ in Reply.unauthorized })
        await model.restore()
        #expect(model.phase == .signedOut(message: "Your session has expired. Please log in again."))
    }

    @Test func twoFactor() async {
        let codes = Counter()
        let model = model(Rig { request in
            if request.path == login { return Reply.mfa }
            return codes.next() == 1 ? Reply.error(400, "MFA_INVALID_CODE", "Nope.") : Reply.session()
        })
        await model.restore()
        await model.signIn(email: "a", password: "p")
        #expect(model.phase == .mfaRequired)
        await model.submit(.code("000000"))
        #expect(model.phase == .mfaRequired)
        #expect(model.errorMessage == "Nope.")
        await model.submit(.code("123456"))
        #expect(model.user?.id == "alice")
        #expect(model.errorMessage == nil)
    }

    @Test func anExpiredChallengeGoesBackToThePassword() async {
        let model = model(Rig { $0.path == login ? Reply.mfa : Reply.error(401, "MFA_CHALLENGE_EXPIRED", "Expired.") })
        await model.restore()
        await model.signIn(email: "a", password: "p")
        await model.submit(.code("1"))
        #expect(model.phase == .signedOut(message: nil))
        #expect(model.errorMessage == "Expired.")
    }

    @Test func cancellingTwoFactor() async {
        let model = model(Rig { _ in Reply.mfa })
        await model.restore()
        await model.signIn(email: "a", password: "p")
        model.cancelMFA()
        #expect(model.phase == .signedOut(message: nil))
    }

    @Test func aWrongPasswordShowsTheServersMessage() async {
        let model = model(Rig { _ in Reply.error(401, "UNAUTHORIZED", "Invalid email or password.") })
        await model.restore()
        await model.signIn(email: "a", password: "p")
        #expect(model.phase == .signedOut(message: nil))
        #expect(model.errorMessage == "Invalid email or password.")
        #expect(!model.isWorking)
    }

    @Test func rejectedUsersNeverAppearSignedIn() async {
        let rig = Rig { $0.path == login ? Reply.session() : Reply.noContent }
        let model = model(rig) { $0.platformRole.isStaff ? nil : "Staff only." }
        await model.restore()
        await model.signIn(email: "a", password: "p")
        #expect(model.phase == .signedOut(message: "Staff only."))
        await eventually("signed out") { await rig.session.user == nil && rig.store.token == nil }
        await settle()
        #expect(model.phase == .signedOut(message: "Staff only."))
        #expect(rig.transport.requests(to: AuthSession.logoutPath).count == 1)
    }

    @Test func rejectionAtRestoreAndAcceptance() async {
        let rejected = model(Rig(token: "t") { _ in Reply.session(role: "user") }) { $0.platformRole.isStaff ? nil : "Staff only." }
        await rejected.restore()
        #expect(rejected.phase == .signedOut(message: "Staff only."))
        let staff = model(Rig(token: "t") { _ in Reply.session(role: "support") }) { $0.platformRole.isStaff ? nil : "Staff only." }
        await staff.restore()
        #expect(staff.user != nil)
    }

    @Test func aDemotionFoundByARefreshIsRejected() async throws {
        let rig = Rig { request in
            switch request.path {
            case login: Reply.session(access: "stale", role: "admin")
            case refresh: Reply.session(access: "fresh", role: "user")
            case AuthSession.logoutPath: Reply.noContent
            default: request.bearer == "Bearer fresh" ? Reply.ok : Reply.unauthorized
            }
        }
        let model = model(rig) { $0.platformRole.isStaff ? nil : "Staff only." }
        await model.signIn(email: "a", password: "p")
        #expect(model.user != nil)
        try? await model.client.send(.get, "/api/v1/admin/queues")
        await eventually("rejected") { model.phase == .signedOut(message: "Staff only.") }
        await eventually("signed out") { rig.store.token == nil }
    }

    @Test func rejectByHand() async {
        let model = model(Rig { $0.path == login ? Reply.session() : Reply.noContent })
        await model.signIn(email: "a", password: "p")
        await model.reject(message: "No.")
        #expect(model.phase == .signedOut(message: "No."))
    }

    @Test func aSessionLostInTheBackgroundReachesTheModel() async {
        let rig = Rig { $0.path == login ? Reply.session() : Reply.error(403, "ACCOUNT_SUSPENDED", "Suspended.") }
        let model = model(rig)
        await model.signIn(email: "a", password: "p")
        try? await model.client.send(.get, "/api/v1/me")
        await eventually("signed out") { model.phase == .signedOut(message: "Suspended.") }
    }

    @Test func signOutDuringSignInWins() async {
        let gate = Gate()
        let rig = Rig { request in
            if request.path == login { await gate.wait(); return Reply.session() }
            return Reply.noContent
        }
        let model = model(rig)
        await model.restore()
        let task = Task { await model.signIn(email: "a", password: "p") }
        await eventually("sent") { rig.transport.requests(to: login).count == 1 }
        await model.signOut()
        await gate.open()
        await task.value
        await settle()
        #expect(model.phase == .signedOut(message: nil))
        #expect(model.errorMessage == nil)
        #expect(rig.store.token == nil)
    }

    @Test func theModelIsNotKeptAliveByItsStream() async {
        weak var gone: SessionModel?
        let rig = Rig { $0.path == login ? Reply.session() : Reply.noContent }
        do {
            let model = model(rig)
            await model.signIn(email: "a", password: "p")
            await settle()
            gone = model
        }
        await settle()
        #expect(gone == nil)
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1))) struct LoaderTests {
    @Test func loadsFailsAndKeepsContentOnAFailedReload() async {
        var answers: [Result<Int, APIError>] = [.failure(.network(URLError(.timedOut))), .success(1), .failure(.sessionChanged), .success(2)]
        let loader = Loader { try answers.removeFirst().get() }
        await loader.load()
        #expect(loader.state == .failed(message: APIError.network(URLError(.timedOut)).message))
        await loader.load()
        #expect(loader.state == .loaded(1))
        await loader.load()
        #expect(loader.state == .loaded(1))
        #expect(loader.reloadError == APIError.sessionChanged.message)
        await loader.load()
        #expect(loader.state == .loaded(2))
        #expect(loader.reloadError == nil)
    }

    @Test func aCancelledCallerStillFinishesLoading() async {
        let loader = Loader<Int> { try await Task.sleep(for: .milliseconds(50)); return 1 }
        let caller = Task { await loader.load() }
        caller.cancel()
        await caller.value
        #expect(loader.state == .loaded(1))
    }

    @Test func theNewestLoadWins() async {
        let gate = Gate()
        let calls = Counter()
        let loader = Loader<Int> {
            let n = calls.next()
            if n == 1 { await gate.wait() }
            return n
        }
        let slow = Task { await loader.load() }
        await eventually("started") { loader.state == .loading }
        await settle()
        await loader.load()
        await gate.open()
        await slow.value
        #expect(loader.state == .loaded(2))
    }

    @Test func cancellationIsNotAnError() async {
        let loader = Loader<Int> { throw CancellationError() }
        await loader.load()
        #expect(loader.state == .loading)
    }
}
