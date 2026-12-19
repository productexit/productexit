import ProductExitKit
import SwiftUI

struct MainTabs: View {
    let model: SessionModel
    let user: User

    var body: some View {
        TabView {
            Tab("Home", systemImage: "house") { HomeView(client: model.client) }
            Tab("Users", systemImage: "person.2") { UsersView(client: model.client) }
            Tab("Listings", systemImage: "storefront") { ListingsView(client: model.client) }
            Tab("Disputes", systemImage: "exclamationmark.bubble") { DisputesView() }
            Tab("Account", systemImage: "person.crop.circle") { AccountView(model: model, user: user) }
        }
    }
}
