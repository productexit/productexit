import Foundation

/// Who is signed in, and the only code that touches the refresh token.
///
/// How it stays correct across awaits (an actor lets other calls in at each one):
/// - The refresh token goes to `/api/v1/auth/*` and to one other place, `POST /api/v1/me/password`: the server ends
///   every session but the one whose cookie comes with a password change.
/// - Every request that carries or writes the refresh cookie runs inside `gate`, one at a time, in a task of its own.
///   Cancelling the caller (a view going away) can't abandon a rotation half way.
/// - `epoch` counts sign-ins and sign-outs. A refresh remembers the epoch it was asked for in, and after
///   every await does nothing if it has moved on.
/// - The token store is synchronous, so checking the epoch, saving the token and adopting the session
///   happen with no await between them.
public actor AuthSession {
    public enum SignInResult: Sendable, Equatable {
        case signedIn(User)
        case mfaRequired(MFAChallenge)
    }

    public enum RestoreResult: Sendable, Equatable {
        case signedIn(User)
        case signedOut(message: String?)
        /// There is a saved sign-in, but it couldn't be checked. Try again later; nothing was lost.
        case offline(APIError)
    }

    /// Who is signed in at one moment. Versions only go up.
    public struct Snapshot: Sendable, Equatable {
        public let version: Int
        public let user: User?
        /// Why the person was signed out, when the server ended the session.
        public let message: String?
    }

    /// An access token and whose it is.
    struct Credential: Sendable, Equatable {
        let accessToken: String
        let userID: String
    }

    private enum RefreshOutcome: Sendable {
        case refreshed, signedOut
        /// Someone signed in or out meanwhile.
        case superseded
    }

    /// What this process knows of the saved token. Once known, memory wins: a failed Keychain write
    /// must not bring back a token that has been rotated or signed out.
    private enum SavedToken {
        case unread
        case known(String?)
    }

    static let loginPath = "/api/v1/auth/login"
    static let mfaPath = "/api/v1/auth/login/mfa"
    static let refreshPath = "/api/v1/auth/refresh"
    static let logoutPath = "/api/v1/auth/logout"
    static let signupPath = "/api/v1/auth/signup"
    static let passwordPath = "/api/v1/me/password"
    /// Requests that carry or write the refresh token. Only this actor may send them.
    static let cookiePaths: Set<String> = [loginPath, mfaPath, refreshPath, logoutPath, signupPath, passwordPath]

    private let builder: RequestBuilder
    private let transport: any HTTPTransport
    private let store: any RefreshTokenStore
    private let sleep: @Sendable (Duration) async -> Void
    private let now: @Sendable () -> Date
    private let gate = SerialGate()

    private var current: Session?
    private var receivedAt = Date.distantPast
    private var savedToken = SavedToken.unread
    /// The token in `savedToken` still has to reach the store.
    private var needsSave = false

    private var epoch = 0
    private var signOuts = 0
    private var refreshInFlight: (id: UUID, epoch: Int, task: Task<RefreshOutcome, any Error>)?

    private var version = 0
    private var lastMessage: String?
    private var watchers: [UUID: AsyncStream<Snapshot>.Continuation] = [:]

    public init(
        configuration: APIConfiguration, store: any RefreshTokenStore, transport: any HTTPTransport = URLSessionTransport()
    ) {
        self.init(
            configuration: configuration, store: store, transport: transport,
            sleep: { try? await Task.sleep(for: $0) }, now: { Date() }
        )
    }

    init(
        configuration: APIConfiguration, store: any RefreshTokenStore, transport: any HTTPTransport,
        sleep: @escaping @Sendable (Duration) async -> Void, now: @escaping @Sendable () -> Date
    ) {
        builder = RequestBuilder(configuration: configuration)
        self.store = store
        self.transport = transport
        self.sleep = sleep
        self.now = now
    }

    // MARK: State

    public var user: User? { current?.user }

    public var snapshot: Snapshot { Snapshot(version: version, user: current?.user, message: lastMessage) }

    /// The current state, then every change. A slow reader skips to the newest.
    public func snapshots() -> AsyncStream<Snapshot> {
        let (stream, continuation) = AsyncStream.makeStream(of: Snapshot.self, bufferingPolicy: .bufferingNewest(1))
        let id = UUID()
        watchers[id] = continuation
        continuation.onTermination = { [weak self] _ in
            Task { await self?.stopWatching(id) }
        }
        continuation.yield(snapshot)
        return stream
    }

    private func stopWatching(_ id: UUID) { watchers[id] = nil }

    private func announce(message: String? = nil) {
        version += 1
        lastMessage = message
        for watcher in watchers.values { watcher.yield(snapshot) }
    }

    // MARK: Sign in

    /// - Parameter turnstileToken: from the bot check, when the server has one. It works once.
    public func signIn(email: String, password: String, turnstileToken: String? = nil) async throws -> SignInResult {
        struct Body: Encodable {
            let email, password: String
            let turnstileToken: String?
        }
        let body = Body(email: email, password: password, turnstileToken: turnstileToken)
        let request = try builder.request(.post, Self.loginPath, body: body)
        return try await startSession(request)
    }

    public func signIn(_ challenge: MFAChallenge, with factor: SecondFactor) async throws -> User {
        var body = factor.fields
        body["mfaToken"] = challenge.token
        let request = try builder.request(.post, Self.mfaPath, body: body)
        guard case .signedIn(let user) = try await startSession(request) else {
            throw APIError.decoding("Expected a session.")
        }
        return user
    }

    /// Creates an account and signs in to it.
    ///
    /// **The account may exist all the same** after `.network`, `.decoding`, `.storage`, a status of 500 or more, or a
    /// `.sessionChanged` because they signed out meanwhile. Trying again then says the email is taken (409 `CONFLICT`),
    /// and logging in works.
    public func signUp(_ signup: Signup) async throws -> User {
        let request = try builder.request(.post, Self.signupPath, body: signup)
        guard case .signedIn(let user) = try await startSession(request) else {
            throw APIError.decoding("Expected a session.")
        }
        return user
    }

    private func startSession(_ request: URLRequest) async throws -> SignInResult {
        let signOutsAtStart = signOuts
        return try await Task {
            try await gate.run { try await self.startSessionInGate(request, signOutsAtStart: signOutsAtStart) }
        }.value
    }

    private func startSessionInGate(_ request: URLRequest, signOutsAtStart: Int) async throws -> SignInResult {
        struct Challenge: Decodable {
            let mfaRequired: Bool
            let mfaToken: String
            let mfaExpiresAt: Date?
        }
        guard signOuts == signOutsAtStart else { throw APIError.sessionChanged }
        let response = try await transport.answer(request)
        guard response.isSuccess else { throw APIError(response) }

        if let challenge = try? APIClient.decode(Challenge.self, from: response.body), challenge.mfaRequired {
            guard signOuts == signOutsAtStart else { throw APIError.sessionChanged }
            return .mfaRequired(MFAChallenge(token: challenge.mfaToken, expiresAt: challenge.mfaExpiresAt))
        }
        guard let token = RefreshCookie.token(in: response) else {
            throw APIError.decoding("The sign-in had no refresh cookie.")
        }
        guard signOuts == signOutsAtStart else {
            // Signed out while signing in: the sign-out wins, so end the session the server just made.
            await revoke(token)
            throw APIError.sessionChanged
        }
        let session = try APIClient.decode(Session.self, from: response.body)
        do {
            try store.save(token)
        } catch {
            await revoke(token)
            throw Self.storageError(error)
        }
        savedToken = .known(token)
        needsSave = false
        epoch += 1
        adopt(session)
        return .signedIn(session.user)
    }

    // MARK: Restore

    /// Picks up the saved sign-in, if any. Safe to call again after `.offline`.
    public func restore() async -> RestoreResult {
        if let current { return .signedIn(current.user) }
        do {
            guard try token() != nil else { return .signedOut(message: nil) }
            _ = try await refresh()
        } catch let error as APIError {
            // Someone may have signed in, or out, while that was failing.
            if let current { return .signedIn(current.user) }
            if case .known(nil) = savedToken { return .signedOut(message: lastMessage) }
            return .offline(error)
        } catch {
            return .offline(.network(URLError(.unknown)))
        }
        return current.map { .signedIn($0.user) } ?? .signedOut(message: lastMessage)
    }

    // MARK: The signed-in person

    /// Changes the password. This session stays signed in; the server ends all the others.
    ///
    /// One attempt. Every refusal is thrown, `MFA_STEP_UP_REQUIRED` included: `SessionModel.changePassword` asks for
    /// the code and tries again. No failure here signs the person out, unless the server says the session is over.
    ///
    /// **`PasswordChangeUnconfirmed` means it was sent and may have worked**: the answer was lost or wasn't one. The
    /// session is kept. An `APIError` means the password didn't change, `.network` included: that comes from the
    /// refresh before it.
    public func changePassword(current: String, new: String) async throws {
        try await changePassword(current: current, new: new, as: self.current?.user.id)
    }

    /// - Parameter userID: whose password. Nothing is sent when somebody else is signed in.
    func changePassword(current old: String, new: String, as userID: String?) async throws {
        guard let userID, current?.user.id == userID else { throw APIError.sessionChanged }
        let body = ["currentPassword": old, "newPassword": new]
        let startEpoch = epoch
        try await Task {
            try await gate.run { try await self.changePasswordInGate(body, epoch: startEpoch) }
        }.value
    }

    private func changePasswordInGate(_ body: [String: String], epoch startEpoch: Int) async throws {
        // Always refresh first. If an earlier refresh's answer was lost, the saved token has been replaced on the
        // server; sent as it is, it would keep no session, and the next refresh would sign the person out.
        guard try await refreshInGate(epoch: startEpoch) == .refreshed,
              let credential = currentCredential, let token = try token()
        else { throw APIError.sessionChanged }

        let request = try cookieRequest(Self.passwordPath, token: token, body: body).authorized(by: credential)
        let response: HTTPResponse
        do {
            response = try await transport.answer(request)
        } catch {
            // It may have reached the server.
            throw PasswordChangeUnconfirmed(cause: error as? APIError ?? .network(URLError(.cancelled)))
        }
        guard response.isSuccess else {
            let error = APIError(response)
            // Only a 4xx is a refusal. A proxy can answer 502 after the server has acted.
            guard (400..<500).contains(response.status) else { throw PasswordChangeUnconfirmed(cause: error) }
            if error.code == .accountSuspended { accountSuspended(credential, message: error.message) }
            throw error
        }
    }

    /// Takes in a newer copy of the signed-in person.
    /// - Parameter version: the snapshot's when the copy was asked for.
    /// - Returns: false when the session has changed since, so the copy may be out of date or somebody else.
    func update(_ user: User, since version: Int) -> Bool {
        guard let session = current, version == self.version, session.user.id == user.id else { return false }
        if session.user != user {
            current = Session(user: user, accessToken: session.accessToken, accessTokenExpiresAt: session.accessTokenExpiresAt)
            announce()
        }
        return true
    }

    // MARK: Sign out

    /// Signs out on this device at once. The returned task tells the server; there is no need to wait for it.
    @discardableResult
    public func signOut() -> Task<Void, Never> {
        signOuts += 1
        let token = try? self.token()
        endSession(message: nil)
        return Task {
            guard let token else { return }
            // After any refresh already on its way. Revoking a rotated token revokes its successors too.
            await gate.run { await self.revoke(token) }
        }
    }

    /// The server says the account is suspended. Ignored when the session has moved on since.
    func accountSuspended(_ credential: Credential, message: String) {
        guard current?.accessToken == credential.accessToken else { return }
        endSession(message: message)
    }

    private func endSession(message: String?) {
        epoch += 1
        current = nil
        savedToken = .known(nil)
        needsSave = false
        // If this fails the token is still useless: the server revokes it, and memory no longer offers it.
        try? store.delete()
        announce(message: message)
    }

    /// Best effort. Call it inside the gate.
    private func revoke(_ token: String) async {
        guard let request = try? cookieRequest(Self.logoutPath, token: token) else { return }
        _ = try? await transport.answer(request)
    }

    // MARK: Credentials for requests

    /// The access token to send, refreshed first when it has expired. Nil when nobody is signed in.
    ///
    /// Public pages treat an expired token as anonymous rather than answering 401, so waiting for one isn't enough.
    func credential() async throws -> Credential? {
        guard let before = current else { return nil }
        // The second test stops a wrong device clock from refreshing on every request.
        if before.accessTokenExpiresAt <= now(), now().timeIntervalSince(receivedAt) > 60 {
            _ = try? await refresh()
            guard let after = current else { return nil }
            guard after.user.id == before.user.id else { throw APIError.sessionChanged }
        }
        return currentCredential
    }

    /// The token to retry with after the server refused one. Nil when that person is no longer signed in.
    func credential(replacing rejected: Credential) async throws -> Credential? {
        guard let current, current.user.id == rejected.userID else { return nil }
        if current.accessToken == rejected.accessToken {
            _ = try await refresh()
        }
        // Read again: anything may have happened during the refresh.
        guard let fresh = currentCredential, fresh.userID == rejected.userID, fresh != rejected else { return nil }
        return fresh
    }

    private var currentCredential: Credential? {
        current.map { Credential(accessToken: $0.accessToken, userID: $0.user.id) }
    }

    // MARK: Refresh

    /// Callers in the same epoch share one refresh.
    private func refresh() async throws -> RefreshOutcome {
        if let inFlight = refreshInFlight, inFlight.epoch == epoch {
            return try await inFlight.task.value
        }
        let id = UUID()
        let startEpoch = epoch
        let task = Task {
            defer { if refreshInFlight?.id == id { refreshInFlight = nil } }
            return try await gate.run { try await self.refreshInGate(epoch: startEpoch) }
        }
        refreshInFlight = (id, startEpoch, task)
        return try await task.value
    }

    private func refreshInGate(epoch startEpoch: Int) async throws -> RefreshOutcome {
        guard epoch == startEpoch else { return .superseded }
        guard let token = try self.token() else {
            if current != nil { endSession(message: nil) }
            return .signedOut
        }
        if needsSave { try persist(token) }

        var request = try cookieRequest(Self.refreshPath, token: token)
        // Two attempts and the pause have to fit in the server's 30 second grace for a rotated token.
        request.timeoutInterval = 10
        var response = try? await transport.answer(request)
        if response.map({ $0.status >= 500 }) ?? true {
            await sleep(.milliseconds(500))
            guard epoch == startEpoch else { return .superseded }
            do {
                response = try await transport.answer(request)
            } catch is CancellationError {
                throw APIError.network(URLError(.cancelled))
            }
        }
        // A sign-out came first. It revokes this token, and with it the one in this response.
        guard epoch == startEpoch else { return .superseded }
        guard let response else { throw APIError.network(URLError(.unknown)) }

        guard response.isSuccess else {
            let error = APIError(response)
            guard response.status == 401 || response.status == 403 else { throw error }
            endSession(message: error.message)
            return .signedOut
        }
        guard let next = RefreshCookie.token(in: response) else {
            throw APIError.decoding("The refresh had no cookie.")
        }
        // Before anything that can fail: the old token is spent.
        savedToken = .known(next)
        needsSave = true
        try persist(next)
        adopt(try APIClient.decode(Session.self, from: response.body))
        return .refreshed
    }

    private func adopt(_ session: Session) {
        current = session
        receivedAt = now()
        announce()
    }

    // MARK: Refresh token

    private func token() throws -> String? {
        if case .known(let token) = savedToken { return token }
        do {
            let token = try store.load()
            savedToken = .known(token)
            return token
        } catch {
            throw Self.storageError(error)
        }
    }

    private func persist(_ token: String) throws {
        do {
            try store.save(token)
            needsSave = false
        } catch {
            throw Self.storageError(error)
        }
    }

    /// The only place the refresh token is put on a request, and only for refresh, logout and the password change.
    private func cookieRequest(_ path: String, token: String, body: [String: String]? = nil) throws -> URLRequest {
        var request = try builder.request(.post, path, body: body)
        request.setValue("\(RefreshCookie.name)=\(token)", forHTTPHeaderField: "Cookie")
        return request
    }

    private static func storageError(_ error: any Error) -> APIError {
        .storage((error as? KeychainRefreshTokenStore.KeychainError).map { "Keychain status \($0.status)" } ?? "Token store")
    }
}
