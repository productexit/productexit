import ProductExitKit
import SwiftUI

/// The tabs, and the one sign-in sheet they share. Signing in is never required to open the app.
struct RootView: View {
    private enum AppTab: Hashable { case browse, watchlist, messages, studio, account }

    let client: APIClient
    @Environment(SessionModel.self) private var session
    @State private var tab = AppTab.browse
    @State private var signIn = SignInPrompt()

    var body: some View {
        TabView(selection: $tab) {
            Tab("Browse", systemImage: "magnifyingglass", value: AppTab.browse) {
                BrowseView(client: client)
            }
            Tab("Watchlist", systemImage: "heart", value: AppTab.watchlist) {
                WatchlistView()
            }
            Tab("Messages", systemImage: "bubble.left.and.bubble.right", value: AppTab.messages) {
                MessagesView()
            }
            Tab("Studio", systemImage: "storefront", value: AppTab.studio) {
                StudioView()
            }
            Tab("Account", systemImage: "person.crop.circle", value: AppTab.account) {
                AccountView()
            }
        }
        .tabViewStyle(.sidebarAdaptable)
        .environment(signIn)
        .sheet(isPresented: $signIn.isPresented, onDismiss: { session.cancelMFA() }) {
            SignInSheet()
                .environment(session)
        }
        .onChange(of: session.user?.id) { _, id in
            if id != nil { signIn.isPresented = false }
        }
    }
}

private struct SignInSheet: View {
    @Environment(SessionModel.self) private var session
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            SignInView(model: session, title: "Log in", subtitle: "Buy and sell software businesses.")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { dismiss() }
                            .disabled(session.isWorking)
                    }
                }
        }
        .interactiveDismissDisabled(session.isWorking)
    }
}
