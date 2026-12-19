import SwiftUI

struct WatchlistView: View {
    var body: some View {
        NavigationStack {
            SignedInContent(title: "Watchlist", prompt: "Sign in to see the listings you're watching.", systemImage: "heart") { _ in
                NotBuiltYet(title: "Watchlist", message: "Listings you watch will appear here. For now, use the website.")
            }
            .brandHeader()
        }
    }
}
