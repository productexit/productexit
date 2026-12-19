import MarketplaceCore
import ProductExitKit
import SwiftUI

/// How to confirm the email address, and what came of opening the link.
struct ConfirmEmailView: View {
    let confirmation: EmailConfirmation
    let session: SessionModel

    @State private var isChangingEmail = false

    private var email: String { session.user?.email ?? "" }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 24) { content }
                    .frame(maxWidth: 480, alignment: .leading)
                    .padding(24)
                    .frame(maxWidth: .infinity)
            }
            .background(Color.peSurface.ignoresSafeArea())
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Close", action: confirmation.close) } }
            .navigationDestination(isPresented: $isChangingEmail) {
                ChangeEmailView(confirmation: confirmation, session: session)
            }
        }
        .font(.peBody)
        .task { await confirmation.watch() }
        .onChange(of: confirmation.step) { _, step in
            if step != .waiting { isChangingEmail = false } // or what came of a link would be hidden
            AccessibilityNotification.ScreenChanged().post() // what had the focus has gone
        }
    }

    @ViewBuilder
    private var content: some View {
        switch confirmation.step {
        case .waiting:
            waiting(problem: nil)
        case .expired(let problem):
            waiting(problem: problem)
        case .confirming:
            PageTitle("Confirm your email")
            ProgressView("Confirming \(email)")
        case .confirmed(let address):
            PageTitle("Your email is confirmed", subtitle: address)
            Text(
                confirmation.wasRefused
                    ? "Go back and try again: you can now make offers, bid, message sellers and sign NDAs."
                    : "You can now make offers, bid, message sellers and sign NDAs."
            )
            .foregroundStyle(Color.peTextSecondary)
            Button("Done", action: confirmation.close).buttonStyle(.brand)
        case .wrongAccount(let problem):
            PageTitle("This link is for another account", subtitle: "You're logged in as \(email).")
            NoticeView(text: problem)
            Text("The link hasn't been used, so it will work once you switch.").foregroundStyle(Color.peTextSecondary)
            VStack(spacing: 12) {
                Button("Switch account") { Task { await confirmation.switchAccount() } }.buttonStyle(.brand)
                Button("Stay in this account", action: confirmation.close).buttonStyle(.brand(.outline))
            }
        case .failed(let problem):
            PageTitle("Couldn't confirm your email", subtitle: "The link still works.")
            NoticeView(text: problem)
            Button("Try again") { Task { await confirmation.confirm() } }.buttonStyle(.brand)
        }
    }

    @ViewBuilder
    private func waiting(problem: String?) -> some View {
        PageTitle("Confirm your email", subtitle: "You need this to make offers, bid, message sellers, sign NDAs or list a business.")
        if let problem { NoticeView(text: problem) }
        VStack(alignment: .leading, spacing: 12) {
            Text(problem == nil ? "Open the link we sent to" : "Get a new link, sent to")
                .foregroundStyle(Color.peTextSecondary)
            Text(email).font(.pe(16, .semibold)).foregroundStyle(Color.peInk).textSelection(.enabled)
            Text("You can tap the link on this phone, or open it on any device where you're logged in. It works for 48 hours, and this page notices once you've used it.")
                .foregroundStyle(Color.peTextSecondary)
        }
        .card()
        VStack(alignment: .leading, spacing: 12) {
            Text("No email? Look in your spam folder, or send it again. You can ask once a minute, and five times a day.")
                .font(.peSmall)
                .foregroundStyle(Color.peTextSecondary)
            if let notice = confirmation.sendProblem {
                NoticeView(text: notice)
            } else if let result = confirmation.sendResult {
                Label(result, systemImage: "checkmark.circle.fill").font(.peSmall).foregroundStyle(Color.peSuccess)
            }
            SubmitButton(title: "Send the email again", isWorking: confirmation.isSending) {
                Task {
                    await confirmation.resend()
                    if let result = confirmation.sendResult { AccessibilityNotification.Announcement(result).post() }
                }
            }
        }
        VStack(alignment: .leading, spacing: 4) {
            LinkButton("Wrong address? Change it") { isChangingEmail = true }
            LinkButton("Sign out") { Task { await session.signOut() } }
        }
    }
}

private struct ChangeEmailView: View {
    let confirmation: EmailConfirmation
    let session: SessionModel

    @State private var form: EmailChangeForm
    @FocusState private var focus: EmailChangeForm.Field?
    @Environment(\.dismiss) private var dismiss

    init(confirmation: EmailConfirmation, session: SessionModel) {
        self.confirmation = confirmation
        self.session = session
        _form = State(initialValue: EmailChangeForm(session: session))
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                PageTitle("Change your email", subtitle: "We'll send a link to the new address, and tell the old one.")
                fields
            }
            .frame(maxWidth: 480, alignment: .leading)
            .padding(24)
            .frame(maxWidth: .infinity)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Color.peSurface.ignoresSafeArea())
        .interactiveDismissDisabled(form.isWorking || !form.password.isEmpty)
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
                confirmation.emailSent()
                dismiss()
                if let result = confirmation.sendResult { AccessibilityNotification.Announcement(result).post() }
            } else {
                focus = form.firstProblem
                if let announcement = form.announcement { AccessibilityNotification.Announcement(announcement).post() }
            }
        }
    }
}
