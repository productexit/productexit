import Observation
import ProductExitKit

/// Whether the app's one sign-in sheet is up, and what to do once the person has signed in.
@MainActor
@Observable
public final class SignInPrompt {
    public enum Start: Sendable { case login, signup }

    public var isPresented = false
    /// The form the sheet opens with. They can switch.
    public private(set) var start = Start.login

    /// Why they are asked to log in, when it isn't their own idea.
    public private(set) var reason: String?

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private var pending: (@MainActor () -> Void)?
    /// Who signed in while the sheet was up. Nil when they cancelled it.
    @ObservationIgnored private var signedInID: String?

    public init(session: SessionModel) { self.session = session }

    /// Opens the sheet because they asked to log in or sign up.
    public func present(_ start: Start) {
        pending = nil
        signedInID = nil
        reason = nil
        self.start = start
        isPresented = true
    }

    /// Opens the login form and says why. If the sheet is already up, what they were doing there stays.
    func ask(because reason: String) {
        if !isPresented { present(.login) }
        self.reason = reason
    }

    /// Runs `action` at once when signed in. Otherwise asks them to sign in first, and runs it after that, or never if
    /// they cancel.
    public func require(_ action: @escaping @MainActor () -> Void) {
        guard session.user == nil else { return action() }
        present(.login)
        pending = action
    }

    /// Call when the person signed in changes: the sheet has done its work.
    public func sessionChanged() {
        // Once they have cancelled, a saved sign-in that turns up while the sheet closes must not bring the action back.
        guard isPresented, let user = session.user else { return }
        signedInID = user.id
        isPresented = false
    }

    /// Call when the sheet has gone. Only then can the action show a screen of its own.
    public func dismissed() {
        session.cancelMFA()
        session.clearError()
        let action = pending
        pending = nil
        // Someone else may have signed in while the sheet closed.
        if let signedInID, session.user?.id == signedInID { action?() }
    }
}
