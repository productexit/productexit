import MarketplaceCore
import ProductExitKit
import SwiftUI

/// "Message the seller": a question about one listing. Once it is sent, the sheet shows the conversation it is in.
///
///     .sheet(isPresented: $isAsking) { AskSellerSheet(listingID: listing.id, listingName: listing.name) }
///
/// Open it through `SignInPrompt.require`, so they sign in first; signed out, it asks them to.
struct AskSellerSheet: View {
    let listingID: String
    let listingName: String
    @Environment(SessionModel.self) private var session

    var body: some View {
        NavigationStack {
            SignedInContent(title: "Message the seller", prompt: "Sign in to message the seller.", systemImage: "bubble.left") { _ in
                AskSellerForm(session: session, listingID: listingID, listingName: listingName)
            }
        }
    }
}

private struct AskSellerForm: View {
    let listingName: String
    @State private var composer: Composer
    @State private var sent: SentMessage?
    @State private var isAsking = false
    @Environment(\.dismiss) private var dismiss

    init(session: SessionModel, listingID: String, listingName: String) {
        self.listingName = listingName
        _composer = State(initialValue: Composer(session: session, destination: .listing(listingID)))
    }

    var body: some View {
        Group {
            if let sent {
                SentThread(conversationID: sent.conversationId)
            } else {
                form
            }
        }
        .interactiveDismissDisabled(sent == nil && (composer.hasDraft || composer.isSending))
    }

    private var form: some View {
        FormScreen {
            Text("Your message goes to the seller. You'll be told when they reply, and the conversation is in your Inbox.")
                .foregroundStyle(Color.peTextSecondary)
                .fixedSize(horizontal: false, vertical: true)
            ComposerView(
                composer: composer, label: "Your question", placeholder: "What would you like to know?", submitTitle: "Send message"
            ) {
                Task {
                    if let answer = await composer.send() {
                        announce("Sent. Here is the conversation.")
                        sent = answer
                    } else {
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
    @Environment(SessionModel.self) private var session
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        ThreadView(session: session, id: conversationID) { _ in } close: { dismiss() }
    }
}
