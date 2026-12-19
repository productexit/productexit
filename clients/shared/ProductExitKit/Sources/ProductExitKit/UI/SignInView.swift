import SwiftUI

/// Email and password, then the second factor when the account has one. Follows `model.phase`.
public struct SignInView: View {
    private let model: SessionModel
    private let title: String
    private let subtitle: String

    public init(model: SessionModel, title: String, subtitle: String) {
        self.model = model
        self.title = title
        self.subtitle = subtitle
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
                    PasswordForm(model: model)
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
    @State private var email = ""
    @State private var password = ""
    @State private var botCheck = BotCheck()
    @FocusState private var focus: Field?

    private enum Field { case email, password }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            if let notice = botCheck.problem ?? model.notice { NoticeView(text: notice) }
            LabeledField("Email") {
                TextField("", text: $email)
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
            if let problem { AccessibilityNotification.Announcement(problem).post() }
        }
    }

    private func submit() {
        let email = email.trimmingCharacters(in: .whitespaces)
        // Go to what's missing, so the button needs no disabled state to explain.
        if email.isEmpty { focus = .email; return }
        if password.isEmpty { focus = .password; return }
        guard !model.isWorking, botCheck.allowsSubmit() else { return }
        Task {
            await model.signIn(email: email, password: password, turnstileToken: botCheck.token)
            botCheck.reset() // a token works once
        }
    }
}

struct LabeledField<Field: View>: View {
    let label: String
    let field: Field

    init(_ label: String, @ViewBuilder field: () -> Field) {
        self.label = label
        self.field = field()
    }

    var body: some View {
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
                .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peTextMuted) }
        }
    }
}

struct SubmitButton: View {
    let title: String
    let isWorking: Bool
    let action: () -> Void

    var body: some View {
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

struct NoticeView: View {
    let text: String

    var body: some View {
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
