import SwiftUI

struct InboxView: View {
    var body: some View {
        NavigationStack {
            NotInTheAppYet(title: "Inbox", message: "Your messages and notifications will be here. Until then, they're on the website.", systemImage: "tray")
                .tabHeader()
        }
    }
}
