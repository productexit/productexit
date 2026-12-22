import MarketplaceCore
import ProductExitKit
import SwiftUI

/// New Terms or a new Privacy Policy to agree to. The only ways out are agreeing and signing out.
struct UpdatedTermsView: View {
    let terms: UpdatedTerms
    let session: SessionModel

    @State private var reading: UpdatedTerms.Document?

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
                    PageTitle(
                        "We've updated our terms",
                        subtitle: "Review and accept the updated documents to keep making offers, bidding and messaging."
                    )
                    if !terms.documents.isEmpty { documents }
                    if let notice = terms.notice { NoticeView(text: notice) }
                    VStack(spacing: 12) {
                        if terms.documents.isEmpty {
                            SubmitButton(title: "Try again", isWorking: terms.isWorking) { act(terms.load) }
                        } else {
                            SubmitButton(title: "I agree", isWorking: terms.isWorking) { act(terms.accept) }
                        }
                        // Never disabled: a slow request must not keep them here.
                        Button("Sign out") { Task { await session.signOut() } }.buttonStyle(.brand(.outline))
                    }
                }
                .frame(maxWidth: 480, alignment: .leading)
                .padding(24)
                .frame(maxWidth: .infinity)
            }
            .background(Color.peSurface.ignoresSafeArea())
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(item: $reading) {
                // The version they are asked to agree to, even if a newer one starts meanwhile.
                LegalDocumentView(client: session.client, kind: $0.kind, version: $0.version)
            }
        }
        .font(.peBody)
        .interactiveDismissDisabled()
    }

    private var documents: some View {
        VStack(spacing: 0) {
            ForEach(terms.documents) { document in
                if document != terms.documents.first { Hairline() }
                Button { reading = document } label: {
                    HStack(spacing: 12) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("\(document.title) (version \(document.version))")
                                .font(.pe(16, .semibold))
                                .foregroundStyle(Color.brand)
                            Text("In force since \(document.effectiveAt.formatted(date: .long, time: .omitted))")
                                .font(.peSmall)
                                .foregroundStyle(Color.peTextSecondary)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        Image(systemName: "chevron.right").foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
                    }
                    .padding(16)
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .accessibilityHint("Opens the document")
            }
        }
        .card(padding: 0)
    }

    private func act(_ action: @escaping () async -> Void) {
        Task {
            await action()
            if let notice = terms.notice { AccessibilityNotification.Announcement(notice).post() }
        }
    }
}
