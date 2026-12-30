import AdminCore
import ProductExitKit
import SwiftUI

private enum AdminTab { case inbox, search, browse, account }

struct MainTabs: View {
    private let env: AdminEnvironment
    @State private var pins = PinnedSections()
    @State private var changes = ChangeLog()
    @State private var tab = AdminTab.inbox
    @State private var inboxPath: [AdminRoute] = []
    @Environment(PushRegistration.self) private var push

    init(model: SessionModel, user: User) {
        let pins = PinnedSections()
        _pins = State(initialValue: pins)
        env = AdminEnvironment(model: model, user: user, pins: pins)
    }

    var body: some View {
        TabView(selection: $tab) {
            Tab("Inbox", systemImage: "tray", value: AdminTab.inbox) {
                NavigationStack(path: $inboxPath) { InboxView(env: env).adminDestinations(env) }
            }
            Tab("Search", systemImage: "magnifyingglass", value: AdminTab.search) { AdminStack(env: env) { SearchView(env: env) } }
            Tab("Browse", systemImage: "square.grid.2x2", value: AdminTab.browse) { AdminStack(env: env) { BrowseView(env: env) } }
            Tab("Account", systemImage: "person.crop.circle", value: AdminTab.account) { AdminStack(env: env) { AccountView(env: env) } }
        }
        .environment(changes)
        .stepUpPrompt(client: env.client)
        .onChange(of: push.pendingTap, initial: true) { openTappedAlert() }
    }

    /// Opens on top of what the Inbox already shows, so a half-written form there isn't lost.
    private func openTappedAlert() {
        guard let arrival = push.takeArrival() else { return }
        tab = .inbox
        guard let link = arrival.link, let route = AdminRoute(alertLink: link, role: env.role) else { return }
        if inboxPath.last == route { changes.alertTapped() } else { inboxPath.append(route) }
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
