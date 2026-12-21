import MarketplaceCore
import ProductExitKit
import SwiftUI

/// "Message the seller": a question about one listing. Once it is sent, the sheet shows the conversation it is in.
///
/// The listing page opens it through `SignInPrompt.require`, so they sign in first; signed out, it asks them to.
struct AskSellerSheet: View {
    let listingID: String
    let listingName: String
    let sellerName: String
    let settings: NotificationSettings
    @Environment(SessionModel.self) private var session

    var body: some View {
        NavigationStack {
            SignedInContent(title: "Message the seller", prompt: "Sign in to message the seller.", systemImage: "bubble.left") { _ in
                AskSellerForm(session: session, listingID: listingID, listingName: listingName, sellerName: sellerName, settings: settings)
            }
        }
    }
}

/// The conversation to show once the question has gone, and whether it may not be in it.
private struct Shown: Equatable {
    let id: String
    let isUnconfirmed: Bool
}

private struct AskSellerForm: View {
    let listingName: String
    let sellerName: String
    let settings: NotificationSettings
    @State private var question: SellerQuestion
    @State private var shown: Shown?
    @State private var isAsking = false
    @Environment(\.dismiss) private var dismiss
    @Environment(PushRegistration.self) private var push

    init(session: SessionModel, listingID: String, listingName: String, sellerName: String, settings: NotificationSettings) {
        self.listingName = listingName
        self.sellerName = sellerName
        self.settings = settings
        _question = State(initialValue: SellerQuestion(session: session, listingID: listingID))
    }

    var body: some View {
        Group {
            if let shown {
                SentThread(conversationID: shown.id, settings: settings, draft: shown.isUnconfirmed ? question.composer : nil)
            } else {
                form
            }
        }
        .interactiveDismissDisabled(shown == nil && (question.composer.hasDraft || question.composer.isSending))
    }

    private var composer: Composer { question.composer }

    private var form: some View {
        FormScreen {
            Text("Your message goes to \(sellerName). You'll be told when they reply, and the conversation is in your Inbox.")
                .foregroundStyle(Color.peTextSecondary)
                .fixedSize(horizontal: false, vertical: true)
            ComposerView(
                composer: composer, label: "Your question", placeholder: "What would you like to know?", submitTitle: "Send message"
            ) {
                Task {
                    switch await question.send() {
                    case .sent(let id):
                        announce("Sent. Here is the conversation.")
                        shown = Shown(id: id, isUnconfirmed: false)
                        await push.offerAfterAction()
                    case .unconfirmed(let id):
                        // It may be there already: they see the conversation, with their message kept under it.
                        announce(Composer.unconfirmed)
                        shown = Shown(id: id, isUnconfirmed: true)
                    case .notSent:
                        announce(composer.sendProblem)
                    }
                }
            }
        }
        .navigationTitle("Ask about \(listingName)")
        .toolbar {
            ToolbarItem(placement: .cancellationAction) {
                Button("Cancel") { if composer.hasDraft { isAsking = true } else { dismiss() } }
                    .confirmationDialog("Discard this message?", isPresented: $isAsking, titleVisibility: .visible) {
                        Button("Discard", role: .destructive) { dismiss() }
                        Button("Keep editing", role: .cancel) {}
                    }
            }
        }
    }
}

/// The conversation the question went into, to carry on in.
private struct SentThread: View {
    let conversationID: String
    let settings: NotificationSettings
    let draft: Composer?
    @Environment(SessionModel.self) private var session
    @Environment(UnreadCounts.self) private var counts
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        ThreadView(session: session, id: conversationID, settings: settings, draft: draft) { _ in
            Task { await counts.load() } // reading it read its notification too
        } close: { dismiss() }
    }
}
