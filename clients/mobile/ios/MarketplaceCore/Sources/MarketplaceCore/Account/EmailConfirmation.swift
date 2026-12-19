import Observation
import ProductExitKit

/// Confirming an email address: the link from the email, sending another, and noticing that it was done elsewhere.
@MainActor
@Observable
public final class EmailConfirmation {
    public enum Step: Equatable, Sendable {
        /// For them to open the link.
        case waiting
        case confirming
        /// Which address, when that is known.
        case confirmed(String?)
        /// The link is no good. The text is the server's, as in the next.
        case expired(String)
        /// The link is for another account, and still works there.
        case wrongAccount(String)
        /// The link couldn't be tried. `confirm()` tries again.
        case failed(String)
    }

    public private(set) var isPresented = false
    public private(set) var step = Step.waiting
    /// It opened because the server refused something they tried to do.
    public private(set) var wasRefused = false
    public private(set) var isSending = false
    public private(set) var hasSent = false
    /// Why another email wasn't sent.
    public private(set) var sendProblem: String?

    /// What came of asking for another email, until they ask again.
    public var sendResult: String? { sendProblem ?? (hasSent ? "Sent. Check your inbox." : nil) }

    /// Someone is signed in and their address isn't confirmed.
    public var isNeeded: Bool { session.user?.emailVerified == false }

    private var isConfirmed: Bool { if case .confirmed = step { true } else { false } }

    static let signInReason = "Log in to the account that received the email to confirm its address."

    @ObservationIgnored private let session: SessionModel
    /// From the link. A secret: only ever here, and forgotten once it is used or no good, or they choose to sign out.
    @ObservationIgnored private var token: String?
    /// Who the token was tried as, so that it goes once by itself for each person.
    @ObservationIgnored private var triedAs: String?
    @ObservationIgnored private var isConfirming = false
    /// A link was opened, and they haven't been asked to sign in for it yet.
    @ObservationIgnored private var mustAskToSignIn = false
    @ObservationIgnored private var isSwitchingAccount = false
    @ObservationIgnored private var userID: String?
    @ObservationIgnored private weak var prompt: SignInPrompt?

    init(session: SessionModel) { self.session = session }

    // MARK: The sheet

    /// Opens the sheet because they asked to.
    public func present() {
        noteWhoIsSignedIn()
        guard session.user != nil, !isPresented else { return }
        wasRefused = false
        // A link that couldn't be tried can be tried from here.
        if case .failed = step, token != nil {} else if !isConfirming { step = .waiting }
        isPresented = true
    }

    public func close() {
        isPresented = false
        // The link worked, and the account couldn't be read since: the banner must not stay.
        if isConfirmed, isNeeded { Task { await check() } }
    }

    /// The server refused something because the address isn't confirmed.
    func refused() async {
        guard !isPresented else { return }
        present()
        wasRefused = true
        await check()
    }

    /// Reads the account every few seconds until the address is confirmed, for someone who does that on another device.
    /// After a link has worked too, until the account says so. Run it while the sheet is open.
    public func watch() async { await watch { try await Task.sleep(for: $0) } }

    func watch(sleep: @MainActor (Duration) async throws -> Void) async {
        while !isConfirmed || isNeeded {
            guard (try? await sleep(.seconds(10))) != nil, !Task.isCancelled else { return }
            await check()
        }
    }

    /// Reads the account again.
    func check() async {
        guard let user = await latestUser(), user.emailVerified, isPresented else { return }
        switch step {
        case .waiting, .expired, .confirmed(nil): step = .confirmed(user.email)
        case .confirming, .confirmed, .wrongAccount, .failed: break
        }
    }

    /// The server's answer itself, and not the session's copy: that may be an old one when this fails. Nil then, or when
    /// someone else has signed in.
    private func latestUser() async -> User? {
        guard let id = session.user?.id else { return nil }
        struct Answer: Decodable { let user: User }
        guard let answer: Answer = try? await session.client.get("/api/v1/me"), session.user?.id == id else { return nil }
        if answer.user != session.user { await session.refreshUser() }
        return session.user?.id == id ? answer.user : nil
    }

    // MARK: Another email

    /// The server allows one a minute and five a day, and says so in `sendProblem`.
    public func resend() async {
        guard !isSending, let id = session.user?.id else { return }
        isSending = true
        defer { isSending = false }
        hasSent = false
        sendProblem = nil
        do {
            try await session.client.send(.post, "/api/v1/me/verify-email/resend")
            guard session.user?.id == id else { return }
            emailSent()
            await check() // it sends nothing when the address is already confirmed
        } catch is CancellationError {
        } catch {
            if session.user?.id == id { sendProblem = error.userMessage }
        }
    }

    /// A new link is on its way, such as to the address they just changed to.
    public func emailSent() {
        hasSent = true
        sendProblem = nil
        if case .expired = step { step = .waiting }
    }

    // MARK: The link

    func open(token: String, signingInWith prompt: SignInPrompt) async {
        noteWhoIsSignedIn()
        self.token = token
        self.prompt = prompt
        triedAs = nil
        mustAskToSignIn = true
        await proceed()
    }

    /// Signs out to use the link as the person it was sent to.
    public func switchAccount() async {
        isSwitchingAccount = true
        await session.signOut()
        noteWhoIsSignedIn()
        prompt?.ask(because: Self.signInReason)
    }

    func sessionChanged() async {
        noteWhoIsSignedIn()
        await proceed()
    }

    /// Tries the link as whoever is signed in.
    public func confirm() async {
        guard !isConfirming, let token, let id = session.user?.id else { return }
        isConfirming = true
        triedAs = id
        step = .confirming
        isPresented = true
        var failure: (any Error)?
        do {
            try await session.client.send(.post, "/api/v1/auth/verify-email", body: ["token": token])
        } catch {
            failure = error
        }
        isConfirming = false
        noteWhoIsSignedIn()

        let isSpent = failure == nil || (failure as? APIError)?.code == "VERIFY_TOKEN_INVALID"
        if isSpent, self.token == token { self.token = nil }
        // Somebody else is signed in, or they opened a newer link: this answer isn't theirs.
        guard session.user?.id == id, self.token == nil || self.token == token else { return await proceed() }

        guard let failure else {
            var user = await latestUser()
            if user == nil, session.user?.id == id { user = await latestUser() } // once more, or the banner would stay
            // Meanwhile somebody else may have signed in, or another link been opened.
            guard session.user?.id == id, step == .confirming, !isConfirming else { return }
            // Any other address isn't the one that was confirmed.
            step = .confirmed(user?.emailVerified == true ? user?.email : nil)
            return
        }
        if isSpent {
            step = .expired(failure.userMessage)
            await check() // a link tapped twice is no good the second time, and the address is confirmed
        } else if (failure as? APIError)?.code == "VERIFY_ACCOUNT_MISMATCH" {
            step = .wrongAccount(failure.userMessage)
        } else {
            step = .failed(failure.userMessage)
        }
    }

    /// Does what the link needs next, once.
    private func proceed() async {
        guard token != nil else { return }
        switch session.phase {
        case .signedIn(let user):
            mustAskToSignIn = false
            if triedAs != user.id { await confirm() }
        case .signedOut, .offline, .mfaRequired:
            guard mustAskToSignIn else { return }
            mustAskToSignIn = false
            prompt?.ask(because: Self.signInReason)
        case .restoring:
            break // the phase will change again
        }
    }

    /// Starts afresh when the person signed in has changed. Safe to call at any time.
    private func noteWhoIsSignedIn() {
        let now = session.user?.id
        guard now != userID else { return }
        // The server gives a message when it ends a session. Without one they chose to.
        let endedByServer = if case .signedOut(_?) = session.phase { true } else { false }
        if userID != nil, !endedByServer, !isSwitchingAccount { token = nil }
        userID = now
        if now != nil { isSwitchingAccount = false }
        triedAs = nil
        isPresented = false
        step = .waiting
        wasRefused = false
        hasSent = false
        sendProblem = nil
    }
}
