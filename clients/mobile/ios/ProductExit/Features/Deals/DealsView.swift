import SwiftUI

struct DealsView: View {
    var body: some View {
        NavigationStack {
            NotInTheAppYet(title: "Deals", message: "Your offers and deals will be here. Until then, they're on the website.", systemImage: "signature")
                .tabHeader()
        }
    }
}
