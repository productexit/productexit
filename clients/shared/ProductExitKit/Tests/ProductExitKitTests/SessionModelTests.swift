import Foundation
import Testing
import Synchronization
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
        model.clearError()
        #expect(model.errorMessage == nil)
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

    /// Such as removing this phone's push token: the request still goes as the person leaving, and nobody can sign in
    /// meanwhile.
    @Test func workBeforeSigningOutRunsAsThePersonLeaving() async {
        let gate = Gate()
        let rig = Rig { request in
            if request.path == "/api/v1/me/push-devices/t" { await gate.wait() }
            return request.path == login ? Reply.session() : Reply.noContent
        }
        let model = model(rig)
        let seen = Mutex<[String]>([])
        model.beforeSigningOut { user in
            seen.withLock { $0.append(user.id) }
            try? await model.client.send(.delete, "/api/v1/me/push-devices/t")
        }
        await model.signIn(email: "a", password: "p")
        let leaving = Task { await model.signOut() }
        await eventually("sent") { rig.transport.requests(to: "/api/v1/me/push-devices/t").count == 1 }
        #expect(model.phase == .signedOut(message: nil) && model.isWorking)
        await model.signIn(email: "a", password: "p")
        #expect(rig.transport.requests(to: login).count == 1)
        await gate.open()
        await leaving.value
        #expect(seen.withLock { $0 } == ["alice"] && !model.isWorking && rig.store.token == nil)
        #expect(rig.transport.requests(to: "/api/v1/me/push-devices/t").first?.value(forHTTPHeaderField: "Authorization") != nil)

        await model.signOut() // signed out already: nobody to run it for
        #expect(seen.withLock { $0 } == ["alice"])
    }

    /// Two sign-outs at once (a tap and a rejection, say): the second joins the first, and signing in works afterwards.
    @Test func overlappingSignOutsLeaveSignInOpen() async {
        let gate = Gate()
        let rig = Rig { request in
            if request.path == "/api/v1/me/push-devices/t" { await gate.wait() }
            return request.path == login ? Reply.session() : Reply.noContent
        }
        let model = model(rig)
        let runs = Mutex(0)
        model.beforeSigningOut { _ in
            runs.withLock { $0 += 1 }
            try? await model.client.send(.delete, "/api/v1/me/push-devices/t")
        }
        await model.signIn(email: "a", password: "p")
        let first = Task { await model.signOut() }
        await eventually("sent") { rig.transport.requests(to: "/api/v1/me/push-devices/t").count == 1 }
        let second = Task { await model.reject(message: "No.") }
        await settle()
        await gate.open()
        await first.value
        await second.value
        #expect(runs.withLock { $0 } == 1 && !model.isWorking)
        #expect(model.phase == .signedOut(message: "No."))
        await model.signIn(email: "a", password: "p")
        #expect(model.user?.id == "alice")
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

    // MARK: Signing up

    private static let form = Signup(
        displayName: "Alice", email: "a@x.test", password: "a long password", acceptedTermsVersion: 1,
        acceptedPrivacyVersion: 1, country: "US", eligibilityAttested: true
    )

    @Test func signingUpSignsIn() async throws {
        let model = model(Rig { _ in Reply.session() })
        await model.restore()
        try await model.signUp(Self.form)
        #expect(model.user?.id == "alice")
        #expect(!model.isWorking)
    }

    @Test func aRefusedSignupIsThrownAndStaysSignedOut() async {
        let model = model(Rig { _ in Reply.error(400, "TERMS_NOT_ACCEPTED", "New terms.") })
        await model.restore()
        _ = await expectAPIError("TERMS_NOT_ACCEPTED") { try await model.signUp(Self.form) }
        #expect(model.phase == .signedOut(message: nil))
        #expect(model.errorMessage == nil) // thrown instead
        #expect(!model.isWorking)
    }

    @Test func aSecondTapSendsNothing() async throws {
        let gate = Gate()
        let rig = Rig { _ in await gate.wait(); return Reply.session() }
        let model = model(rig)
        await model.restore()
        let first = Task { try await model.signUp(Self.form) }
        await eventually("sent") { !rig.transport.requests.isEmpty }
        await #expect(throws: CancellationError.self) { try await model.signUp(Self.form) }
        await gate.open()
        try await first.value
        #expect(rig.transport.requests.count == 1)
    }

    @Test func signOutDuringSignupWins() async {
        let gate = Gate()
        let rig = Rig { request in
            if request.path == AuthSession.signupPath { await gate.wait(); return Reply.session() }
            return Reply.noContent
        }
        let model = model(rig)
        await model.restore()
        let task = Task { try await model.signUp(Self.form) }
        await eventually("sent") { !rig.transport.requests.isEmpty }
        await model.signOut()
        await gate.open()
        await #expect(throws: APIError.sessionChanged) { try await task.value }
        await settle()
        #expect(model.phase == .signedOut(message: nil))
        #expect(rig.store.token == nil)
    }

    // MARK: Changing the password

    private nonisolated static let stepUp = Reply.error(403, "MFA_STEP_UP_REQUIRED", "Confirm it's you.")

    /// Signed in as alice. The password change is refused until `refusals` step-ups have been asked for.
    private func passwordRig(refusals: Int) async -> (Rig, SessionModel) {
        let asked = Counter()
        let rig = Rig { request in
            switch request.path {
            case login: Reply.session(user: request.json["email"]!)
            case refresh: Reply.session()
            case AuthSession.passwordPath: asked.next() <= refusals ? Self.stepUp : Reply.noContent
            default: Reply.noContent
            }
        }
        let model = model(rig)
        await model.signIn(email: "alice", password: "p")
        return (rig, model)
    }

    @Test func aStepUpIsAskedForOnceAndThePasswordSentAgain() async throws {
        let (rig, model) = await passwordRig(refusals: 1)
        let prompts = Counter()
        // Other requests still work while the prompt is open, even one that needs a refresh.
        await model.client.stepUp.setPrompt {
            _ = prompts.next()
            guard let credential = try? await rig.session.credential() else { return false }
            _ = try? await rig.session.credential(replacing: credential)
            return true
        }
        try await model.changePassword(current: "old", new: "new")
        #expect(prompts.next() == 2)
        let sent = rig.transport.requests(to: AuthSession.passwordPath)
        #expect(sent.map(\.json) == Array(repeating: ["currentPassword": "old", "newPassword": "new"], count: 2))
        #expect(sent.allSatisfy { $0.cookie == "bts_refresh=refresh-1" })
        #expect(model.user?.id == "alice")
    }

    @Test func aSecondStepUpRefusalIsThrown() async {
        let (rig, model) = await passwordRig(refusals: .max)
        await model.client.stepUp.setPrompt { true }
        _ = await expectAPIError(.mfaStepUpRequired) { try await model.changePassword(current: "old", new: "new") }
        #expect(rig.transport.requests(to: AuthSession.passwordPath).count == 2)
        #expect(model.user?.id == "alice")
    }

    @Test func aDismissedStepUpThrowsTheRefusal() async {
        let (rig, model) = await passwordRig(refusals: .max)
        await model.client.stepUp.setPrompt { false }
        _ = await expectAPIError(.mfaStepUpRequired) { try await model.changePassword(current: "old", new: "new") }
        #expect(rig.transport.requests(to: AuthSession.passwordPath).count == 1)
    }

    @Test func switchingAccountDuringTheStepUpNeverResends() async {
        let (rig, model) = await passwordRig(refusals: 1)
        await model.client.stepUp.setPrompt {
            await rig.session.signOut()
            try? await rig.signIn("bob")
            return true
        }
        await #expect(throws: APIError.sessionChanged) { try await model.changePassword(current: "old", new: "new") }
        #expect(rig.transport.requests(to: AuthSession.passwordPath).count == 1)
    }

    /// The model's person, not whoever the session has by now.
    @Test func thePasswordIsOnlyChangedForTheRightPerson() async throws {
        let (rig, _) = await passwordRig(refusals: 0)
        await #expect(throws: APIError.sessionChanged) {
            try await rig.client.changePassword(current: "old", new: "new", as: "bob")
        }
        #expect(rig.transport.requests(to: AuthSession.passwordPath).isEmpty)
    }

    @Test func aLostAnswerToAPasswordChangeStaysSignedIn() async {
        let rig = Rig { request in
            if request.path == AuthSession.passwordPath { throw URLError(.timedOut) }
            return Reply.session()
        }
        let model = model(rig)
        await model.signIn(email: "alice", password: "p")
        await #expect(throws: PasswordChangeUnconfirmed(cause: .network(URLError(.timedOut)))) {
            try await model.changePassword(current: "old", new: "new")
        }
        #expect(model.user?.id == "alice")
        #expect(rig.store.token == "refresh-1")
    }

    /// Offline, or a server error, before the password was sent: it can't have changed.
    @Test(arguments: [nil, 503]) func aPasswordThatWasNeverSentIsAPlainError(status: Int?) async {
        let rig = Rig { request in
            if request.path == login { return Reply.session() }
            guard let status else { throw URLError(.notConnectedToInternet) }
            return Reply.error(status)
        }
        let model = model(rig)
        await model.signIn(email: "alice", password: "p")
        let error = await expectAPIError { try await model.changePassword(current: "old", new: "new") }
        #expect(status == nil ? error?.isNetwork == true : error?.status == status)
        #expect(rig.transport.requests(to: AuthSession.passwordPath).isEmpty)
        #expect(model.user?.id == "alice")
    }

    @Test func aLostAnswerAfterTheStepUpIsUnconfirmedToo() async {
        let asked = Counter()
        let rig = Rig { request in
            guard request.path == AuthSession.passwordPath else { return Reply.session() }
            if asked.next() == 1 { return Self.stepUp }
            throw URLError(.timedOut)
        }
        let model = model(rig)
        await model.signIn(email: "alice", password: "p")
        await model.client.stepUp.setPrompt { true }
        await #expect(throws: PasswordChangeUnconfirmed.self) { try await model.changePassword(current: "old", new: "new") }
        #expect(rig.transport.requests(to: AuthSession.passwordPath).count == 2)
    }

    // MARK: Refreshing the user

    private nonisolated static func me(_ name: String, id: String = "alice", role: String = "user") -> HTTPResponse {
        let user = #"{"user":{"id":"\#(id)","email":"e","displayName":"\#(name)","platformRole":"\#(role)"}}"#
        return HTTPResponse(status: 200, body: Data(user.utf8))
    }

    @Test func refreshUserShowsTheChange() async {
        let rig = Rig { $0.path == login ? Reply.session() : Self.me("Alice B") }
        let model = model(rig)
        await model.signIn(email: "a", password: "p")
        await model.refreshUser()
        #expect(model.user?.displayName == "Alice B")
        #expect(await rig.session.user?.displayName == "Alice B")
        #expect(rig.transport.requests.last?.httpMethod == "GET")
        #expect(rig.transport.requests.last?.path == "/api/v1/me")
    }

    @Test func refreshUserThatFailsChangesNothing() async {
        let model = model(Rig { request in
            if request.path == login { return Reply.session() }
            throw URLError(.notConnectedToInternet)
        })
        await model.signIn(email: "a", password: "p")
        await model.refreshUser()
        #expect(model.user?.displayName == "alice")
    }

    @Test func refreshUserSignedOutSendsNothing() async {
        let rig = Rig { _ in Self.me("X") }
        let model = model(rig)
        await model.restore()
        await model.refreshUser()
        #expect(rig.transport.requests.isEmpty)
        #expect(model.user == nil)
    }

    @Test func anAnswerAboutSomeoneElseIsDropped() async {
        let gate = Gate()
        let rig = Rig { request in
            switch request.path {
            case login: return Reply.session(user: request.json["email"]!)
            case "/api/v1/me" where request.bearer == "Bearer access-1":
                await gate.wait()
                return Self.me("Old Alice")
            default: return Reply.noContent
            }
        }
        let model = model(rig)
        await model.signIn(email: "alice", password: "p")
        let late = Task { await model.refreshUser() }
        await eventually("asked") { rig.transport.requests(to: "/api/v1/me").count == 1 }
        await model.signOut()
        await model.signIn(email: "bob", password: "p")
        await gate.open()
        await late.value
        #expect(model.user?.id == "bob")
    }

    /// A refresh brings a newer user than an answer that was already on its way.
    @Test func anAnswerOlderThanARefreshIsAskedForAgain() async throws {
        let gate = Gate(), asked = Counter()
        let rig = Rig { request in
            switch request.path {
            case login: return Reply.session()
            case refresh: return Reply.session(access: "access-2")
            default:
                if asked.next() == 1 { await gate.wait(); return Self.me("Older") }
                return Self.me("Newest")
            }
        }
        let model = model(rig)
        await model.signIn(email: "a", password: "p")
        let stale = try #require(try await rig.session.credential())
        let update = Task { await model.refreshUser() }
        await eventually("asked") { rig.transport.requests(to: "/api/v1/me").count == 1 }
        _ = try await rig.session.credential(replacing: stale)
        await gate.open()
        await update.value
        #expect(model.user?.displayName == "Newest")
    }

    @Test func aDemotionFoundByRefreshUserIsRejected() async {
        let rig = Rig { request in
            switch request.path {
            case login: Reply.session(role: "admin")
            case "/api/v1/me": Self.me("alice")
            default: Reply.noContent
            }
        }
        let model = model(rig) { $0.platformRole.isStaff ? nil : "Staff only." }
        await model.signIn(email: "a", password: "p")
        #expect(model.user != nil)
        await model.refreshUser()
        #expect(model.phase == .signedOut(message: "Staff only."))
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
