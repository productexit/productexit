import SwiftUI

struct StudioView: View {
    var body: some View {
        NavigationStack {
            SignedInContent(title: "Studio", prompt: "Sign in to manage what you're selling.", systemImage: "storefront") { _ in
                NotBuiltYet(title: "Studio", message: "Your own listings will appear here. For now, use the website.")
            }
            .brandHeader()
        }
    }
}
