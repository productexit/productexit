import SwiftUI

struct SellView: View {
    var body: some View {
        NavigationStack {
            NotInTheAppYet(title: "Sell", message: "Your own listings will be here. Until then, they're on the website.", systemImage: "storefront")
                .tabHeader()
        }
    }
}
