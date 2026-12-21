import Observation

/// The session as a SwiftUI app sees it. Make one, keep it for the life of the app, and switch on `phase`.
@MainActor
@Observable
public final class SessionModel {
    public enum Phase: Equatable, Sendable {
        /// Looking for a saved sign-in. The app starts here; call `restore()`.
        case restoring
        /// `message` says why, when the person didn't choose to sign out.
        case signedOut(message: String?)
        case mfaRequired
        case signedIn(User)
        /// There is a saved sign-in that couldn't be checked. Offer `restore()` as a retry.
        case offline(message: String)
    }

    public private(set) var phase = Phase.restoring
    /// What went wrong with the last sign-in attempt.
    public private(set) var errorMessage: String?
    /// A sign-in or signup is in progress.
    public var isWorking: Bool { isSigningIn || leaving != nil }

    public let client: APIClient
    public let session: AuthSession

    public var user: User? {
        if case .signedIn(let user) = phase { user } else { nil }
    }

    @ObservationIgnored private let rejection: @MainActor (User) -> String?
    @ObservationIgnored private var challenge: MFAChallenge?
    /// Counts what the person asked for, so an answer to an older request can't overwrite a newer one.
    @ObservationIgnored private var attempt = 0
    @ObservationIgnored private var isRestoring = false
    @ObservationIgnored private var isSigningOut = false
    @ObservationIgnored private var seenVersion = 0
    @ObservationIgnored private var beforeLeaving: (@MainActor (User) async -> Void)?
    private var isSigningIn = false
    /// The sign-out running now: another one joins it.
    private var leaving: Task<Void, Never>?

    /// - Parameter rejecting: returns a message to refuse an account this app isn't for, or nil to accept it.
    ///   It runs at every sign-in, restore and refresh, before `phase` becomes `.signedIn`.
    public init(session: AuthSession, client: APIClient, rejecting: @escaping @MainActor (User) -> String? = { _ in nil }) {
        self.session = session
        self.client = client
        rejection = rejecting
        Task { [weak self] in
            for await snapshot in await session.snapshots() {
                guard let self else { return }
                self.apply(snapshot)
            }
        }
    }

    /// The whole stack: Keychain storage, networking, session and client.
    /// - Parameter keychainService: the app's bundle identifier.
    public convenience init(
        configuration: APIConfiguration, keychainService: String,
        rejecting: @escaping @MainActor (User) -> String? = { _ in nil }
    ) {
        let transport = URLSessionTransport()
        let session = AuthSession(
            configuration: configuration,
            store: KeychainRefreshTokenStore(service: keychainService, account: configuration.origin),
            transport: transport
        )
        self.init(
            session: session,
            client: APIClient(configuration: configuration, session: session, transport: transport),
            rejecting: rejecting
        )
    }

    // MARK: Actions

    /// Call at launch, and to retry when offline. Does nothing otherwise.
    public func restore() async {
        guard !isRestoring else { return }
        switch phase {
        case .restoring, .offline: break
        case .signedOut, .mfaRequired, .signedIn: return
        }
        isRestoring = true
        defer { isRestoring = false }
        let mine = begin()
        phase = .restoring
        let result = await session.restore()
        apply(await session.snapshot)
        guard mine == attempt, phase == .restoring else { return }
        switch result {
        case .signedIn:
            // Already applied, unless it has ended since.
            phase = .signedOut(message: nil)
        case .signedOut(let message): phase = .signedOut(message: message)
        case .offline(let error): phase = .offline(message: error.message)
        }
    }

    public func signIn(email: String, password: String, turnstileToken: String? = nil) async {
        await attemptSignIn { session in
            let result = try await session.signIn(email: email, password: password, turnstileToken: turnstileToken)
            if case .mfaRequired(let challenge) = result {
                return challenge
            }
            return nil
        }
    }

    /// Creates an account and signs in to it: `phase` becomes `.signedIn`. Throws what went wrong rather than setting
    /// `errorMessage`, so a form can act on it.
    ///
    /// Throws `CancellationError`, and sends nothing, while another sign-in or signup is in progress.
    ///
    /// **The account may exist all the same** after `.network`, `.decoding`, `.storage`, a `status` of 500 or more, or a
    /// `.sessionChanged` because they signed out meanwhile. Trying again then says the email is taken (409 `CONFLICT`),
    /// and logging in works.
    public func signUp(_ signup: Signup) async throws {
        guard user == nil else { throw APIError.sessionChanged }
        guard !isWorking else { throw CancellationError() }
        isSigningIn = true
        defer { isSigningIn = false }
        errorMessage = nil
        begin()
        _ = try await session.signUp(signup)
        apply(await session.snapshot)
    }

    /// The second step, while `phase` is `.mfaRequired`.
    public func submit(_ factor: SecondFactor) async {
        guard phase == .mfaRequired, let challenge else { return }
        await attemptSignIn { session in
            _ = try await session.signIn(challenge, with: factor)
            return nil
        }
    }

    /// Back from the second step to the password.
    public func cancelMFA() {
        guard phase == .mfaRequired else { return }
        begin()
        challenge = nil
        errorMessage = nil
        phase = .signedOut(message: nil)
    }

    /// Forgets what went wrong with the last attempt, such as when they move on to another form.
    public func clearError() { errorMessage = nil }

    /// Changes the password and stays signed in here; the server signs out every other device. Asks for a fresh
    /// two-factor code when the server wants one.
    ///
    /// **`PasswordChangeUnconfirmed` means the password may have changed**: show its `message`. Any other error means it
    /// didn't. Either way the person stays signed in, unless the server has ended the session.
    public func changePassword(current: String, new: String) async throws {
        guard let user else { throw APIError.sessionChanged }
        try await client.changePassword(current: current, new: new, as: user.id)
    }

    /// Reads the person again, such as after they confirm their email or edit their profile. On failure nothing changes.
    public func refreshUser() async {
        struct Answer: Decodable, Sendable { let user: User }
        // Twice at most: a refresh meanwhile may have brought a newer copy than this answer.
        for _ in 0..<2 {
            let before = await session.snapshot
            guard before.user != nil, let answer: Answer = try? await client.get("/api/v1/me") else { return }
            if await session.update(answer.user, since: before.version) { break }
        }
        apply(await session.snapshot)
    }

    public func signOut() async { await signOut(message: nil) }

    /// Work to do before each sign-out, while requests still go as the person leaving, such as removing this phone's
    /// push token. `phase` is already `.signedOut`, and `isWorking` stays true (so nobody can sign in) until it returns:
    /// keep it short. Not run when the server ended the session. One at a time; nil removes it.
    public func beforeSigningOut(_ work: (@MainActor (User) async -> Void)?) { beforeLeaving = work }

    /// Signs out and says why. For an account this app isn't for, prefer `rejecting:` on `init`.
    public func reject(message: String) async { await signOut(message: message) }

    // MARK: Plumbing

    @discardableResult
    private func begin() -> Int {
        attempt += 1
        return attempt
    }

    private func attemptSignIn(_ work: @Sendable (AuthSession) async throws -> MFAChallenge?) async {
        guard !isWorking, user == nil else { return }
        isSigningIn = true
        defer { isSigningIn = false }
        errorMessage = nil
        let mine = begin()
        do {
            let next = try await work(session)
            apply(await session.snapshot)
            if let next, mine == attempt {
                challenge = next
                phase = .mfaRequired
            }
        } catch {
            guard mine == attempt, !(error is CancellationError), error as? APIError != .sessionChanged else { return }
            if (error as? APIError)?.code == .mfaChallengeExpired {
                challenge = nil
                phase = .signedOut(message: nil)
            }
            errorMessage = error.userMessage
        }
    }

    private func signOut(message: String?) async {
        if let running = leaving {
            // Joins the one under way. Its reason, if it has one, is the one shown.
            await running.value
            if let message, user == nil { phase = .signedOut(message: message) }
            return
        }
        begin()
        challenge = nil
        errorMessage = nil
        isSigningOut = true
        phase = .signedOut(message: message)
        let work = beforeLeaving
        // Set before anything waits, so a sign-out that comes meanwhile joins this one.
        let task = Task { @MainActor in
            // The session still has them until it signs out.
            if let work, let person = await session.user { await work(person) }
            await session.signOut()
        }
        leaving = task
        await task.value
        leaving = nil
        isSigningOut = false
        apply(await session.snapshot)
    }

    private func apply(_ snapshot: AuthSession.Snapshot) {
        guard snapshot.version > seenVersion else { return }
        seenVersion = snapshot.version
        guard let user = snapshot.user else {
            switch phase {
            case .signedIn, .restoring, .offline:
                phase = .signedOut(message: snapshot.message)
            case .signedOut:
                if let message = snapshot.message { phase = .signedOut(message: message) }
            case .mfaRequired:
                break
            }
            return
        }
        guard !isSigningOut else { return }
        if let message = rejection(user) {
            // Marked now, so nothing shows this person as signed in while the sign-out starts.
            isSigningOut = true
            phase = .signedOut(message: message)
            Task { await signOut(message: message) }
            return
        }
        challenge = nil
        errorMessage = nil
        if phase != .signedIn(user) { phase = .signedIn(user) }
    }
}
