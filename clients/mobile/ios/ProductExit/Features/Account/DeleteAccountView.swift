import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Deletes the account, all of it in the app. When it works, the session ends and the account sheet says until when they
/// can change their mind.
struct DeleteAccountView: View {
    private let client: APIClient
    private let email: String
    @State private var deletion: AccountDeletion
    @FocusState private var focus: AccountDeletion.Field?
    @Environment(\.openURL) private var openURL
    @Environment(\.apiBaseURL) private var site

    /// - Parameter email: theirs, for a reset link if they forgot the password.
    init(session: SessionModel, email: String) {
        client = session.client
        self.email = email
        _deletion = State(initialValue: AccountDeletion(session: session))
    }

    var body: some View {
        FormScreen {
            PageTitle("Delete your account")
            VStack(alignment: .leading, spacing: 12) {
                point("calendar", "We wait 14 days before deleting. Log in during that time and your account stays.")
                point("iphone.slash", "You're signed out on every device now, and we email you the date.")
                point("trash", "After 14 days your details are removed, and that can't be undone.")
                point("archivebox", "Deals, signed agreements and payment records are kept for seven years, as the law requires, with your personal details removed where the law allows.")
            }
            .card()
            if let blockers = deletion.blockers { blocked(blockers) }
            VStack(alignment: .leading, spacing: 16) {
                LabeledField("Password", problem: deletion.problems[.password]) {
                    SecureField("", text: $deletion.password)
                        .textContentType(.password)
                        .submitLabel(.next)
                        .onSubmit { focus = .confirmation }
                        .focused($focus, equals: .password)
                        .accessibilityLabel(forField: "Password", problem: deletion.problems[.password])
                }
                VStack(alignment: .leading, spacing: 0) {
                    ForgotPasswordLink(client: client, email: email)
                    Text("Resetting it logs you out here and turns off two-factor. Log in with the new one, then come back here to delete your account.")
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                }
                LabeledField("Type \(AccountDeletion.confirmationWord) to confirm", problem: deletion.problems[.confirmation]) {
                    TextField("", text: $deletion.confirmation)
                        .textInputAutocapitalization(.characters)
                        .autocorrectionDisabled()
                        .submitLabel(.done)
                        .focused($focus, equals: .confirmation)
                        .accessibilityLabel(
                            forField: "Type \(AccountDeletion.confirmationWord) to confirm", problem: deletion.problems[.confirmation]
                        )
                }
                if let notice = deletion.notice { NoticeView(text: notice) }
                Button(action: submit) {
                    ZStack {
                        Text("Delete my account").opacity(deletion.isWorking ? 0 : 1)
                        if deletion.isWorking { ProgressView() }
                    }
                }
                .buttonStyle(.brand(.danger))
                .accessibilityLabel("Delete my account")
                .accessibilityValue(deletion.isWorking ? "In progress" : "")
            }
        }
        .interactiveDismissDisabled(deletion.isWorking)
    }

    private func point(_ systemImage: String, _ text: String) -> some View {
        Label {
            Text(text).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
        } icon: {
            Image(systemName: systemImage).foregroundStyle(Color.brand)
        }
    }

    /// The server's words, and what to do about them.
    private func blocked(_ blockers: String) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Something to finish first").headingStyle(18).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            Text(blockers).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            Text("Your account hasn't changed. Do this on the website for now, then come back here and delete your account. If you're stuck, email \(Help.supportEmail).")
                .foregroundStyle(Color.peTextSecondary)
                .fixedSize(horizontal: false, vertical: true)
            LinkButton("Open the website") { openURL(site) }
        }
        .card()
    }

    private func submit() {
        Task {
            if await deletion.submit() {
                AccessibilityNotification.ScreenChanged().post() // the account sheet now says what happens next
            } else {
                focus = deletion.firstProblem
                announce(deletion.announcement)
            }
        }
    }
}
