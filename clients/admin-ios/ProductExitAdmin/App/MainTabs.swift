import AdminCore
import ProductExitKit
import SwiftUI

struct MainTabs: View {
    private let env: AdminEnvironment
    @State private var pins = PinnedSections()
    @State private var changes = ChangeLog()

    init(model: SessionModel, user: User) {
        let pins = PinnedSections()
        _pins = State(initialValue: pins)
        env = AdminEnvironment(model: model, user: user, pins: pins)
    }

    var body: some View {
        TabView {
            Tab("Inbox", systemImage: "tray") { AdminStack(env: env) { HomeView(client: env.client) } }
            Tab("Search", systemImage: "magnifyingglass") { AdminStack(env: env) { ListingsView(env: env) } }
            Tab("Browse", systemImage: "square.grid.2x2") { AdminStack(env: env) { BrowseView(env: env) } }
            Tab("Account", systemImage: "person.crop.circle") { AdminStack(env: env) { AccountView(env: env) } }
        }
        .environment(changes)
        .stepUpPrompt(client: env.client)
    }
}

/// A tab with its own trail of screens.
private struct AdminStack<Root: View>: View {
    let env: AdminEnvironment
    @ViewBuilder let root: Root

    var body: some View {
        NavigationStack { root.adminDestinations(env) }
    }
}
