import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Asks for a reset link. The link opens the website, where the new password is chosen.
struct ForgotPasswordView: View {
    @Binding private var email: String
    private let doneTitle: String
    @State private var form: PasswordResetForm
    @FocusState private var isFocused: Bool
    @Environment(\.dismiss) private var dismiss

    /// - Parameter doneTitle: the button that goes back once the link is sent.
    init(client: APIClient, email: Binding<String>, doneTitle: String = "Back to log in") {
        self.doneTitle = doneTitle
        _email = email
        _form = State(initialValue: PasswordResetForm(client: client))
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                if let address = form.sentTo {
                    PageTitle("Check your email")
                    MessageCard(
                        title: "Open the link we sent",
                        message: "If an account exists for \(address), we've sent a link to reset the password. "
                            + "It expires in an hour. If it isn't there in a few minutes, look in your spam folder.",
                        systemImage: "envelope", actionTitle: doneTitle
                    ) { dismiss() }
                    LinkButton("Use another email") { form.startAgain() }
                } else {
                    PageTitle("Reset your password", subtitle: "Enter your email and we'll send you a link to choose a new password.")
                    fields
                }
            }
            .frame(maxWidth: 480, alignment: .leading)
            .padding(24)
            .frame(maxWidth: .infinity)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Color.peSurface.ignoresSafeArea())
        .font(.peBody)
    }

    private var fields: some View {
        VStack(alignment: .leading, spacing: 16) {
            LabeledField("Email", problem: form.problem) {
                TextField("", text: $email)
                    .focused($isFocused)
                    .textContentType(.username)
                    .keyboardType(.emailAddress)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .submitLabel(.send)
                    .onSubmit(send)
                    .accessibilityLabel(forField: "Email", problem: form.problem)
            }
            if let notice = form.notice { NoticeView(text: notice) }
            SubmitButton(title: "Send reset link", isWorking: form.isWorking, action: send)
        }
    }

    private func send() {
        Task {
            await form.send(to: email)
            if form.problem != nil { isFocused = true }
            if form.sentTo != nil {
                AccessibilityNotification.ScreenChanged().post() // what had the focus has gone
            } else if let problem = form.problem ?? form.notice {
                AccessibilityNotification.Announcement(problem).post()
            }
        }
    }
}

/// "Forgot password?" for someone who is logged in, with their address filled in.
struct ForgotPasswordLink: View {
    let client: APIClient
    @State var email: String
    @State private var isOpen = false

    var body: some View {
        LinkButton("Forgot password?") { isOpen = true }
            .navigationDestination(isPresented: $isOpen) { ForgotPasswordView(client: client, email: $email, doneTitle: "Done") }
    }
}
