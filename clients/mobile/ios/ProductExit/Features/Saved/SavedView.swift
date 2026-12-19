import SwiftUI

struct SavedView: View {
    var body: some View {
        NavigationStack {
            NotInTheAppYet(title: "Saved", message: "Listings you watch, saved searches and invitations will be here. Until then, they're on the website.", systemImage: "heart")
                .tabHeader()
        }
    }
}
