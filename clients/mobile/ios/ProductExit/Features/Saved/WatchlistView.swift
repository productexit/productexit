import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The listings they watch. Sold and withdrawn ones stay, dimmed and labelled.
struct WatchlistView: View {
    @Environment(Watchlist.self) private var watchlist
    @Environment(\.openInBrowse) private var openInBrowse
    @ScaledMetric private var columnWidth = 320.0

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                Text("We tell you when the price drops, an auction is ending, or a listing is under offer or sold.")
                    .font(.peBody)
                    .foregroundStyle(Color.peTextSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                if let error = watchlist.reloadError {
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
        .refreshable { await watchlist.load() }
        .task { await watchlist.loadIfStale() }
    }

    @ViewBuilder
    private var content: some View {
        switch watchlist.state {
        case .loading:
            ProgressView("Loading").frame(maxWidth: .infinity).padding(.top, 40)
        case .failed(let message):
            MessageCard(title: "Couldn't load your watchlist", message: message, systemImage: "exclamationmark.triangle") {
                await watchlist.load()
            }
        case .loaded(let listings) where listings.isEmpty:
            MessageCard(
                title: "You're not watching anything yet",
                message: "Tap the heart on a listing to follow it here. To hear about listings that aren't up yet, save a search in Browse instead.",
                systemImage: "heart", actionTitle: "Browse listings"
            ) { openInBrowse(ListingFilter()) }
        case .loaded(let listings):
            LazyVGrid(columns: [GridItem(.adaptive(minimum: columnWidth), spacing: 16, alignment: .top)], spacing: 16) {
                ForEach(listings) { WatchedCard(watched: $0) }
            }
        }
    }
}

private struct WatchedCard: View {
    let watched: WatchedListing

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                if let label = watched.label { Badge(label, tone: watched.isGone ? .neutral : .ink) }
                Spacer(minLength: 8)
                WatchHeart(listingID: watched.id, name: watched.listing.name)
            }
            NavigationLink(value: ListingRoute(watched.listing)) { ListingCard(listing: watched.listing) }
                .buttonStyle(.card)
                .opacity(watched.isGone ? 0.6 : 1)
                .accessibilityValue(watched.label ?? "")
        }
    }
}

/// The heart: fills the moment it is tapped, and goes back, saying why, if the server refuses. Signed out, they sign
/// in first.
struct WatchHeart: View {
    @Environment(PushRegistration.self) private var push
    let listingID: String
    let name: String
    @Environment(Watchlist.self) private var watchlist
    @Environment(SignInPrompt.self) private var signInPrompt
    /// This heart was tapped, so this one says why it went back: the same listing may have another heart below.
    @State private var isAsking = false
    /// Grows with the text size, so the glyph never outgrows its frame.
    @ScaledMetric(relativeTo: .title2) private var size = 44.0

    var body: some View {
        let isOn = watchlist.isWatched(listingID: listingID)
        Button {
            isAsking = true
            signInPrompt.require {
                Task {
                    await watchlist.toggle(listingID: listingID)
                    if watchlist.isWatched(listingID: listingID) { await push.offerAfterAction() }
                }
            }
        } label: {
            Image(systemName: isOn ? "heart.fill" : "heart")
                .font(.title2)
                .foregroundStyle(isOn ? Color.red : Color.peTextSecondary)
                .frame(width: size, height: size)
                .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(isOn ? "Stop watching \(name)" : "Watch \(name)")
        .accessibilityHint(isOn ? "Removes it from your watchlist" : "Adds it to your watchlist, in Saved")
        .sensoryFeedback(.selection, trigger: isOn)
        .alert(
            watchlist.problems[listingID]?.title ?? "", isPresented: problemShown, presenting: watchlist.problems[listingID]
        ) { _ in
            Button("OK") { isAsking = false; watchlist.clearProblem(listingID: listingID) }
        } message: { problem in
            Text(problem.message)
        }
    }

    private var problemShown: Binding<Bool> {
        Binding(
            get: { isAsking && watchlist.problems[listingID] != nil },
            set: { if !$0 { isAsking = false; watchlist.clearProblem(listingID: listingID) } }
        )
    }
}
