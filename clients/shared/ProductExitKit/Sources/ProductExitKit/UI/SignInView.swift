import SwiftUI

/// Email and password, then the second factor when the account has one. Follows `model.phase`.
public struct SignInView<Footer: View>: View {
    private let model: SessionModel
    private let title: String
    private let subtitle: String
    private let email: Binding<String>?
    private let footer: Footer

    /// - Parameters:
    ///   - email: what they typed, for an app that shares it with another form.
    ///   - footer: under the password form, such as a link to sign up.
    public init(
        model: SessionModel, title: String, subtitle: String, email: Binding<String>, @ViewBuilder footer: () -> Footer
    ) {
        self.model = model
        self.title = title
        self.subtitle = subtitle
        self.email = email
        self.footer = footer()
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                LogoMark()
                    .fill(Color.peInk, style: FillStyle(eoFill: true))
                    .frame(width: 85, height: 44)
                    .padding(.top, 16)
                    .accessibilityHidden(true)
                PageTitle(title, subtitle: subtitle)
                if model.phase == .mfaRequired {
                    VStack(alignment: .leading, spacing: 16) {
                        SecondFactorForm(
                            instruction: "Enter the 6-digit code from your authenticator app.",
                            notice: model.notice, isWorking: model.isWorking, submit: model.submit
                        )
                        LinkButton("Back to log in") { model.cancelMFA() }
                    }
                } else {
                    PasswordForm(model: model, sharedEmail: email)
                    footer
                }
            }
            .frame(maxWidth: 480, alignment: .leading)
            .padding(24)
            .frame(maxWidth: .infinity)
        }
        .background(Color.peSurface.ignoresSafeArea())
        .font(.peBody)
        .tint(.brand)
        #if os(iOS)
        .scrollDismissesKeyboard(.interactively)
        #endif
        .onChange(of: notice) { _, notice in
            if let notice { AccessibilityNotification.Announcement(notice).post() }
        }
    }

    private var notice: String? { model.notice }
}

extension SignInView where Footer == EmptyView {
    public init(model: SessionModel, title: String, subtitle: String) {
        self.model = model
        self.title = title
        self.subtitle = subtitle
        email = nil
        footer = EmptyView()
    }
}

extension SessionModel {
    /// The last error, or else why the person was signed out.
    fileprivate var notice: String? {
        if let errorMessage { return errorMessage }
        if case .signedOut(let message) = phase { return message }
        return nil
    }
}

private struct PasswordForm: View {
    let model: SessionModel
    let sharedEmail: Binding<String>?
    @State private var ownEmail = ""
    @State private var password = ""
    @State private var botCheck = BotCheck()
    /// So that a problem isn't said twice.
    @State private var lastAnnouncement: String?
    @FocusState private var focus: Field?

    private enum Field { case email, password }
    private var email: Binding<String> { sharedEmail ?? $ownEmail }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            if let notice = botCheck.problem ?? model.notice { NoticeView(text: notice) }
            LabeledField("Email") {
                TextField("", text: email)
                    .focused($focus, equals: .email)
                    .textContentType(.username)
                    .autocorrectionDisabled()
                    #if os(iOS)
                    .keyboardType(.emailAddress)
                    .textInputAutocapitalization(.never)
                    #endif
                    .submitLabel(.next)
                    .onSubmit { focus = .password }
                    .accessibilityLabel("Email")
            }
            LabeledField("Password") {
                SecureField("", text: $password)
                    .focused($focus, equals: .password)
                    .textContentType(.password)
                    .submitLabel(.go)
                    .onSubmit(submit)
                    .accessibilityLabel("Password")
            }
            BotCheckView(check: botCheck, client: model.client, action: .login)
            SubmitButton(title: "Log in", isWorking: model.isWorking, action: submit)
        }
        .task { await botCheck.load(from: model.client) }
        .onChange(of: botCheck.problem) { _, problem in
            if let problem, problem != lastAnnouncement { AccessibilityNotification.Announcement(problem).post() }
            lastAnnouncement = nil
        }
    }

    private func submit() {
        let email = email.wrappedValue.trimmingCharacters(in: .whitespaces)
        // Go to what's missing, so the button needs no disabled state to explain.
        if email.isEmpty { focus = .email; return }
        if password.isEmpty { focus = .password; return }
        guard !model.isWorking else { return }
        guard botCheck.allowsSubmit() else {
            // Every time: the same problem again doesn't count as a change.
            lastAnnouncement = botCheck.problem
            if let problem = botCheck.problem { AccessibilityNotification.Announcement(problem).post() }
            return
        }
        Task {
            await model.signIn(email: email, password: password, turnstileToken: botCheck.token)
            botCheck.reset() // a token works once
        }
    }
}

/// A labelled text field. Give the field itself an accessibility label: `accessibilityLabel(forField:problem:)`.
public struct LabeledField<Field: View>: View {
    private let label: String
    private let hint: String?
    private let problem: String?
    private let field: Field

    /// - Parameters:
    ///   - hint: what to know before typing.
    ///   - problem: what is wrong with it, shown in place of the hint.
    public init(_ label: String, hint: String? = nil, problem: String? = nil, @ViewBuilder field: () -> Field) {
        self.label = label
        self.hint = hint
        self.problem = problem
        self.field = field()
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label)
                .font(.pe(14, .medium, relativeTo: .subheadline))
                .foregroundStyle(Color.peTextSecondary)
                .accessibilityHidden(true) // the field carries it
            field
                .textFieldStyle(.plain)
                .padding(.horizontal, 12)
                .padding(.vertical, 10)
                .frame(minHeight: 48)
                .background(Color.peSurface, in: .rect(cornerRadius: 10))
                .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(problem == nil ? Color.peTextMuted : .peDanger) }
            if let problem {
                ProblemText(problem).accessibilityHidden(true) // the field carries it too
            } else if let hint {
                Text(hint).font(.peSmall).foregroundStyle(Color.peTextSecondary).accessibilityHidden(true)
            }
        }
    }
}

extension View {
    /// What VoiceOver says for a field in a form: its label, then what is wrong with it.
    public func accessibilityLabel(forField label: String, problem: String?) -> some View {
        accessibilityLabel(problem.map { "\(label). \($0)" } ?? label)
    }
}

/// What is wrong with the thing above it.
public struct ProblemText: View {
    private let text: String

    public init(_ text: String) { self.text = text }

    public var body: some View {
        Label {
            Text(text).fixedSize(horizontal: false, vertical: true)
        } icon: {
            Image(systemName: "exclamationmark.circle.fill").accessibilityHidden(true)
        }
        .font(.peSmall)
        .foregroundStyle(Color.peDanger)
    }
}

/// A form's main button, with a spinner while it works.
public struct SubmitButton: View {
    private let title: String
    private let isWorking: Bool
    private let action: () -> Void

    public init(title: String, isWorking: Bool, action: @escaping () -> Void) {
        self.title = title
        self.isWorking = isWorking
        self.action = action
    }

    public var body: some View {
        // Not disabled while working, which would drop VoiceOver's focus: the model ignores a second tap.
        Button(action: action) {
            ZStack {
                Text(title).opacity(isWorking ? 0 : 1)
                if isWorking { ProgressView().tint(.white) }
            }
        }
        .buttonStyle(.brand)
        .accessibilityLabel(title)
        .accessibilityValue(isWorking ? "In progress" : "")
    }
}

/// What went wrong with a whole form.
public struct NoticeView: View {
    private let text: String

    public init(text: String) { self.text = text }

    public var body: some View {
        Label {
            Text(text).font(.peSmall).foregroundStyle(Color.peDanger).fixedSize(horizontal: false, vertical: true)
        } icon: {
            Image(systemName: "exclamationmark.circle.fill").foregroundStyle(Color.peDanger).accessibilityHidden(true)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.peDangerTint, in: .rect(cornerRadius: 10))
    }
}
