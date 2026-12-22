import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The one sheet for getting into an account: log in, sign up, or ask for a password reset. The typed email goes along
/// from one to the next, and what was typed for a new account waits while they look at another.
struct AuthSheet: View {
    @Bindable private var prompt: SignInPrompt
    private let session: SessionModel
    @State private var form: SignupForm
    @Environment(\.dismiss) private var dismiss

    init(prompt: SignInPrompt, session: SessionModel) {
        self.prompt = prompt
        self.session = session
        _form = State(initialValue: SignupForm(session: session))
    }

    var body: some View {
        NavigationStack {
            content
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { dismiss() }
                            .disabled(session.isWorking)
                    }
                }
                .navigationDestination(isPresented: $prompt.isResettingPassword) {
                    ForgotPasswordView(client: session.client, email: $form.email)
                }
        }
        .onChange(of: session.isWorking) { if !session.isWorking { prompt.workEnded() } }
        .onChange(of: prompt.timesAsked) { sayReason() }
        .task {
            // While the sheet opens, VoiceOver says its title and drops anything else.
            if prompt.reason != nil, (try? await Task.sleep(for: .seconds(1))) != nil { sayReason() }
        }
        .interactiveDismissDisabled(session.isWorking || form.hasEntries)
    }

    private func sayReason() {
        guard var reason = prompt.reason.map({ AttributedString($0) }) else { return }
        reason.accessibilitySpeechAnnouncementPriority = .high
        AccessibilityNotification.Announcement(reason).post()
    }

    @ViewBuilder
    private var content: some View {
        switch session.phase {
        case .restoring:
            // They tapped before the app knew whether they are signed in. If they are, the sheet closes by itself.
            ProgressView("Loading")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .offline(let message):
            MessageView(title: "Couldn't sign you in", message: message, systemImage: "wifi.slash", retry: session.restore)
        case .signedOut, .mfaRequired, .signedIn:
            switch prompt.form {
            case .login:
                SignInView(
                    model: session, title: "Log in", subtitle: prompt.reason ?? "Buy and sell software businesses.", email: $form.email
                ) {
                    VStack(alignment: .leading, spacing: 4) {
                        LinkButton("Forgot password?") { prompt.isResettingPassword = true }
                        LinkButton("New here? Create an account") { prompt.show(.signup) }
                    }
                    .disabled(session.isWorking)
                }
            case .signup:
                SignUpView(form: form, client: session.client) { prompt.show(.login) }
            }
        }
    }
}

extension View {
    /// Shows the sheet while `prompt` asks for it.
    /// - Parameter isHere: false while another sheet is up, which must then show it itself.
    func signInSheet(_ prompt: SignInPrompt, session: SessionModel, isHere: Bool) -> some View {
        let isPresented = Binding(get: { prompt.isPresented && isHere }, set: { prompt.isPresented = $0 })
        return sheet(isPresented: isPresented, onDismiss: prompt.dismissed) {
            AuthSheet(prompt: prompt, session: session)
                .environment(session)
        }
    }
}
