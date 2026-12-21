import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Signing up for the weekly digest. Nothing is sent until the emailed link is opened. Works signed out.
struct NewsletterView: View {
    private let client: APIClient
    @State private var newsletter: Newsletter
    @State private var email = ""
    @State private var isPrivacyOpen = false
    @AccessibilityFocusState private var isSentFocused: Bool

    init(client: APIClient) {
        self.client = client
        _newsletter = State(initialValue: Newsletter(client: client))
    }

    var body: some View {
        FormScreen {
            PageTitle(
                "The weekly digest",
                subtitle: "Every Monday: the best new software businesses for sale, what recently sold and at what multiple, and one guide."
            )
            if newsletter.subscribedEmail != nil {
                SuccessLabel(Newsletter.sentMessage).accessibilityFocused($isSentFocused)
            } else {
                LabeledField("Email address", problem: newsletter.problem) {
                    TextField("", text: $email)
                        .textContentType(.emailAddress)
                        .keyboardType(.emailAddress)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .submitLabel(.send)
                        .onSubmit(subscribe)
                        .onChange(of: email) { newsletter.edited() }
                        .accessibilityLabel(forField: "Email address", problem: newsletter.problem)
                }
                BotCheckView(check: newsletter.botCheck, client: client, action: .newsletter)
                if let notice = newsletter.notice ?? newsletter.botCheck.problem { NoticeView(text: notice) }
                SubmitButton(title: "Subscribe", isWorking: newsletter.isSending, action: subscribe)
                VStack(alignment: .leading, spacing: 0) {
                    Text("Unsubscribe from any email in one click.").font(.peSmall).foregroundStyle(Color.peTextSecondary)
                    LinkButton("Read the Privacy Policy") { isPrivacyOpen = true }
                }
            }
        }
        .navigationTitle("Weekly digest")
        .asksBeforeLeaving(newsletter.subscribedEmail == nil && !email.isEmpty)
        .navigationDestination(isPresented: $isPrivacyOpen) { LegalDocumentView(client: client, kind: .privacy) }
        .task { await newsletter.load() }
    }

    private func subscribe() {
        Task {
            if await newsletter.subscribe(email: email) {
                isSentFocused = true // the form has gone
            } else {
                announce(newsletter.announcement)
            }
        }
    }
}
