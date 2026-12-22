import MarketplaceCore
import ProductExitKit
import SwiftUI

struct ChangePasswordView: View {
    private let client: APIClient
    private let email: String
    @State private var form: ChangePasswordForm
    @FocusState private var focus: ChangePasswordForm.Field?

    /// - Parameter email: theirs, for a reset link if they forgot the password.
    init(session: SessionModel, email: String) {
        client = session.client
        self.email = email
        _form = State(initialValue: ChangePasswordForm(session: session))
    }

    var body: some View {
        FormScreen {
            PageTitle("Change your password", subtitle: "You stay logged in here. Every other device is signed out.")
            VStack(alignment: .leading, spacing: 16) {
                field("Current password", .current, text: $form.current, type: .password) { focus = .new }
                VStack(alignment: .leading, spacing: 0) {
                    ForgotPasswordLink(client: client, email: email)
                    Text("Resetting it logs you out here and turns off two-factor.").font(.peSmall).foregroundStyle(Color.peTextSecondary)
                }
                field("New password", .new, text: $form.new, type: .newPassword, hint: "At least 12 characters.") { focus = .repeated }
                field("New password again", .repeated, text: $form.repeated, type: .newPassword, next: submit)
                if let notice = form.notice { NoticeView(text: notice) }
                if form.isSaved { SuccessLabel("Password changed. We've emailed you about it.") }
                SubmitButton(title: "Change password", isWorking: form.isWorking, action: submit)
            }
        }
        .asksBeforeLeaving(form.hasEntries)
    }

    private func field(
        _ label: String, _ field: ChangePasswordForm.Field, text: Binding<String>, type: UITextContentType, hint: String? = nil,
        next: @escaping () -> Void
    ) -> some View {
        LabeledField(label, hint: hint, problem: form.problems[field]) {
            SecureField("", text: text)
                .textContentType(type)
                .submitLabel(field == .repeated ? .go : .next)
                .onSubmit(next)
                .focused($focus, equals: field)
                .accessibilityLabel(forField: label, problem: form.problems[field])
                .accessibilityHint(hint ?? "")
        }
    }

    private func submit() {
        Task {
            if await form.submit() {
                focus = nil
                announce("Password changed.")
            } else {
                focus = form.firstProblem
                announce(form.announcement)
            }
        }
    }
}
