import MarketplaceCore
import ProductExitKit
import SwiftUI

/// For a tab that needs an account: its content when signed in, and otherwise a way to sign in.
struct SignedInContent<Content: View>: View {
    private let title: String
    private let prompt: String
    private let systemImage: String
    private let content: (User) -> Content

    @Environment(SessionModel.self) private var session
    @Environment(SignInPrompt.self) private var signInPrompt

    /// - Parameter prompt: what signing in gets you, such as "Sign in to see your messages."
    init(title: String, prompt: String, systemImage: String, @ViewBuilder content: @escaping (User) -> Content) {
        self.title = title
        self.prompt = prompt
        self.systemImage = systemImage
        self.content = content
    }

    var body: some View {
        switch session.phase {
        case .signedIn(let user):
            content(user)
                .id(user.id) // a different person gets fresh state
        case .restoring:
            ProgressView("Loading")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .offline(let message):
            MessageView(title: "Couldn't sign you in", message: message, systemImage: "wifi.slash", retry: session.restore)
        case .signedOut(let reason):
            signIn(message: reason ?? prompt)
        case .mfaRequired:
            signIn(message: prompt) // behind the sign-in sheet
        }
    }

    private func signIn(message: String) -> some View {
        TabMessage(title: title) {
            VStack(spacing: 12) {
                MessageCard(title: "Sign in", message: message, systemImage: systemImage, actionTitle: "Log in") {
                    signInPrompt.present(.login)
                }
                LinkButton("New here? Create an account") { signInPrompt.present(.signup) }
            }
        }
    }
}

/// Stands in for a tab nobody has written yet. It works signed out: nobody should sign in for this.
struct NotInTheAppYet: View {
    let title: String
    let message: String
    let systemImage: String

    var body: some View {
        TabMessage(title: title) {
            MessageCard(title: "Not in the app yet", message: message, systemImage: systemImage)
        }
    }
}

/// A tab's heading over a message.
private struct TabMessage<Message: View>: View {
    let title: String
    @ViewBuilder let message: Message

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                PageTitle(title)
                message
            }
            .frame(maxWidth: 560)
            .padding(20)
            .padding(.top, 12)
            .frame(maxWidth: .infinity)
        }
    }
}
