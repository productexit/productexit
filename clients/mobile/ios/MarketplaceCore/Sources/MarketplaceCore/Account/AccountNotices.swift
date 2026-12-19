import Observation
import ProductExitKit

/// What the whole app may have to stop and ask of the person signed in: to agree to updated terms, or to confirm their
/// email. It hears of every refused request, so a screen that makes one needs nothing of its own. The request isn't sent
/// again: they tap again once this is done.
@MainActor
@Observable
public final class AccountNotices {
    public enum Notice: Identifiable, Sendable {
        case updatedTerms, confirmEmail
        public var id: Self { self }
    }

    public let terms: UpdatedTerms
    public let confirmation: EmailConfirmation

    /// What to show now, above everything else.
    public var current: Notice? {
        if terms.isPresented { .updatedTerms } else if confirmation.isPresented { .confirmEmail } else { nil }
    }

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private var userID: String?

    /// Make one, for the life of the app.
    public init(session: SessionModel) {
        self.session = session
        terms = UpdatedTerms(session: session)
        confirmation = EmailConfirmation(session: session)
        session.client.onRefusal { [weak self] code, userID in
            Task { await self?.refused(code, userID: userID) }
        }
    }

    /// They swiped it away. Updated terms stay.
    public func dismiss() {
        if current == .confirmEmail { confirmation.close() }
    }

    /// Call when the app opens a link.
    /// - Parameter prompt: where they can sign in, if the link needs that.
    public func open(_ link: DeepLink, signingInWith prompt: SignInPrompt) async {
        switch link {
        case .verifyEmail(let token): await confirmation.open(token: token, signingInWith: prompt)
        }
    }

    /// Call when the session's phase changes.
    public func sessionChanged() async {
        let now = session.user?.id
        let isSomeoneNew = now != nil && now != userID
        if now != userID { terms.reset() }
        userID = now
        async let checked: Void = isSomeoneNew ? terms.load() : ()
        await confirmation.sessionChanged()
        await checked
    }

    /// Call when the app comes to the foreground: they may have confirmed on another device, or in the browser.
    public func becameActive() async {
        if confirmation.isNeeded || confirmation.isPresented { await confirmation.check() }
    }

    func refused(_ code: APIErrorCode, userID: String) async {
        guard session.user?.id == userID else { return }
        switch code {
        case .emailNotVerified: await confirmation.refused()
        case .termsReacceptanceRequired: await terms.refused()
        default: break
        }
    }
}
