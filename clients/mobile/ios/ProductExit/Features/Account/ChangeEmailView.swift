import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Gives the account another email address. The server then sends that one a link to confirm it.
struct ChangeEmailView: View {
    private let changed: () -> Void

    @State private var form: EmailChangeForm
    @FocusState private var focus: EmailChangeForm.Field?
    @Environment(\.dismiss) private var dismiss

    /// - Parameter changed: runs as this screen closes, once the address has changed.
    init(session: SessionModel, changed: @escaping () -> Void) {
        self.changed = changed
        _form = State(initialValue: EmailChangeForm(session: session))
    }

    var body: some View {
        FormScreen {
            PageTitle("Change your email", subtitle: "We'll send a link to the new address, and tell the old one.")
            fields
        }
        .asksBeforeLeaving(form.hasEntries)
        .task { await form.load() }
    }

    private var fields: some View {
        VStack(alignment: .leading, spacing: 16) {
            LabeledField("New email", problem: form.problems[.email]) {
                TextField("", text: $form.email)
                    .textContentType(.emailAddress)
                    .keyboardType(.emailAddress)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .submitLabel(.next)
                    .onSubmit { focus = form.needsName ? .firstName : .password }
                    .focused($focus, equals: .email)
                    .accessibilityLabel(forField: "New email", problem: form.problems[.email])
            }
            if form.needsName {
                Text("Your account doesn't have your name yet, and can't be saved without it. Other people will see it in place of your display name.")
                    .font(.peSmall)
                    .foregroundStyle(Color.peTextSecondary)
                name("First name", .firstName, text: $form.firstName, type: .givenName, next: .lastName)
                name("Last name", .lastName, text: $form.lastName, type: .familyName, next: .password)
            }
            LabeledField("Password", problem: form.problems[.password]) {
                SecureField("", text: $form.password)
                    .textContentType(.password)
                    .submitLabel(.go)
                    .onSubmit(submit)
                    .focused($focus, equals: .password)
                    .accessibilityLabel(forField: "Password", problem: form.problems[.password])
            }
            Text("Until you confirm the new address, you can't make offers, bid, message sellers or sign NDAs.")
                .font(.peSmall)
                .foregroundStyle(Color.peTextSecondary)
            if let notice = form.notice { NoticeView(text: notice) }
            SubmitButton(title: "Change email", isWorking: form.isWorking, action: submit)
        }
    }

    private func name(
        _ label: String, _ field: EmailChangeForm.Field, text: Binding<String>, type: UITextContentType, next: EmailChangeForm.Field
    ) -> some View {
        LabeledField(label, problem: form.problems[field]) {
            TextField("", text: text)
                .textContentType(type)
                .textInputAutocapitalization(.words)
                .autocorrectionDisabled()
                .submitLabel(.next)
                .onSubmit { focus = next }
                .focused($focus, equals: field)
                .accessibilityLabel(forField: label, problem: form.problems[field])
        }
    }

    private func submit() {
        Task {
            if await form.submit() {
                dismiss()
                changed()
            } else {
                focus = form.firstProblem
                announce(form.announcement)
            }
        }
    }
}
