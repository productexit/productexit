import Observation
import ProductExitKit

/// Whether the app's one sign-in sheet is up, and what to do once the person has signed in.
@MainActor
@Observable
public final class SignInPrompt {
    public enum Form: Sendable { case login, signup }

    public var isPresented = false
    /// The form in the sheet.
    public private(set) var form = Form.login
    /// Asking for a password reset, on top of the login form.
    public var isResettingPassword = false

    /// Why they are asked to log in, when it isn't their own idea.
    public private(set) var reason: String?

    /// Goes up each time a reason is given, even the same one.
    public private(set) var timesAsked = 0

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private var pending: (@MainActor () -> Void)?
    /// A reason that came while a login or signup was on its way.
    @ObservationIgnored private var waitingReason: String?
    /// Who signed in while the sheet was up. Nil when they cancelled it.
    @ObservationIgnored private var signedInID: String?

    public init(session: SessionModel) { self.session = session }

    /// Opens the sheet because they asked to log in or sign up.
    public func present(_ form: Form) {
        pending = nil
        signedInID = nil
        reason = nil
        waitingReason = nil
        isResettingPassword = false
        self.form = form
        isPresented = true
    }

    /// Shows the login form and says why, in place of another form or a password reset that is open. What they typed and
    /// came to do stays. A login or signup on its way is left alone: if it fails, this happens then.
    func ask(because reason: String) {
        if !isPresented { present(.login) }
        guard !session.isWorking else { return waitingReason = reason }
        waitingReason = nil
        isResettingPassword = false
        show(.login)
        self.reason = reason
        timesAsked += 1
    }

    /// They chose the other form.
    public func show(_ other: Form) {
        guard form != other else { return }
        session.clearError()
        form = other
    }

    /// Call when a login or signup ends, however it ends.
    public func workEnded() {
        guard let waitingReason, session.user == nil else { return }
        ask(because: waitingReason)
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
        waitingReason = nil
        let action = pending
        pending = nil
        // Someone else may have signed in while the sheet closed.
        if let signedInID, session.user?.id == signedInID { action?() }
    }
}
