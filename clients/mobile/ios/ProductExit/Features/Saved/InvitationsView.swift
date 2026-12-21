import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Listings sellers have invited them to look at, with a way to say one isn't for them.
struct InvitationsView: View {
    @State private var invitations: Invitations
    /// In Saved, Account is a sheet away; in Account, the buyer profile is one step back.
    private let showsAccountLink: Bool
    @Environment(AppNavigation.self) private var navigator
    @ScaledMetric private var columnWidth = 320.0

    init(session: SessionModel, showsAccountLink: Bool) {
        _invitations = State(initialValue: Invitations(session: session))
        self.showsAccountLink = showsAccountLink
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                Text("Sellers whose listings fit what you buy. Tell us when one isn't for you; sellers see only the totals.")
                    .font(.peBody)
                    .foregroundStyle(Color.peTextSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                if showsAccountLink {
                    LinkButton("Change what you buy or turn invitations off") { navigator.open(.invitationSettings) }
                        .accessibilityHint("Opens your buyer profile, in Account")
                }
                if let error = invitations.reloadError {
                    Label("Couldn't refresh. \(error)", systemImage: "exclamationmark.triangle")
                        .font(.peSmall)
                        .foregroundStyle(Color.peDanger)
                }
                content
            }
            .padding(20)
            .frame(maxWidth: 1100)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await invitations.load() }
        .task { await invitations.loadIfNeeded() }
    }

    @ViewBuilder
    private var content: some View {
        switch invitations.state {
        case .loading:
            ProgressView("Loading").frame(maxWidth: .infinity).padding(.top, 40)
        case .failed(let message):
            MessageCard(title: "Couldn't load your invitations", message: message, systemImage: "exclamationmark.triangle") {
                await invitations.load()
            }
        case .loaded(let list) where list.isEmpty:
            if showsAccountLink {
                MessageCard(
                    title: "No invitations yet",
                    message: "A complete buyer profile, with invitations turned on, helps sellers find you.",
                    systemImage: "envelope.open", actionTitle: "Open your buyer profile"
                ) { navigator.open(.invitationSettings) }
            } else {
                MessageCard(
                    title: "No invitations yet",
                    message: "A complete buyer profile, with invitations turned on, helps sellers find you.",
                    systemImage: "envelope.open"
                )
            }
        case .loaded(let list):
            LazyVGrid(columns: [GridItem(.adaptive(minimum: columnWidth), spacing: 16, alignment: .top)], spacing: 20) {
                ForEach(list) { invitation in
                    InvitationCard(invitation: invitation, invitations: invitations)
                }
            }
        }
    }
}

private struct InvitationCard: View {
    let invitation: Invitation
    let invitations: Invitations
    @AccessibilityFocusState private var resultFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            WatchableListingCard(listing: invitation.listing, value: ListingRoute(invitation.listing))
                .opacity(invitation.isDeclined ? 0.6 : 1)
            if let text = invitation.declinedText {
                Text(text)
                    .font(.peSmall)
                    .foregroundStyle(Color.peTextSecondary)
                    .accessibilityFocused($resultFocused)
            } else if invitations.working.contains(invitation.id) {
                ProgressView().accessibilityLabel("Sending")
            } else {
                Menu {
                    ForEach(DeclineReason.choices, id: \.self) { reason in
                        Button(reason.label) {
                            Task {
                                if await invitations.decline(invitation, reason: reason) {
                                    resultFocused = true // the menu is gone
                                }
                            }
                        }
                    }
                } label: {
                    Label("Not interested…", systemImage: "hand.thumbsdown")
                        .font(.pe(15, .semibold, relativeTo: .subheadline))
                        .frame(minHeight: 44)
                }
                .accessibilityLabel("Not interested in \(invitation.listing.name)")
                .accessibilityHint("Choose why. Sellers see only the totals.")
            }
            if let problem = invitations.problems[invitation.id] { ProblemText(problem) }
        }
    }
}
