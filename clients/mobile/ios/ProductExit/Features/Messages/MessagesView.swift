import SwiftUI

struct MessagesView: View {
    var body: some View {
        NavigationStack {
            SignedInContent(title: "Messages", prompt: "Sign in to read and send messages.", systemImage: "bubble.left.and.bubble.right") { _ in
                NotBuiltYet(title: "Messages", message: "Conversations with buyers and sellers will appear here. For now, use the website.")
            }
            .brandHeader()
        }
    }
}
