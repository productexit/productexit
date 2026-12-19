import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The tabs, and the one sign-in sheet they share. Signing in is never required to open the app.
struct RootView: View {
    private enum AppTab: Hashable { case browse, watchlist, messages, studio, account }

    private let session: SessionModel
    @State private var tab = AppTab.browse
    @State private var signIn: SignInPrompt

    init(session: SessionModel) {
        self.session = session
        _signIn = State(initialValue: SignInPrompt(session: session))
    }

    var body: some View {
        TabView(selection: $tab) {
            Tab("Browse", systemImage: "magnifyingglass", value: AppTab.browse) {
                BrowseView(client: session.client)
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
        .sheet(isPresented: $signIn.isPresented, onDismiss: signIn.dismissed) {
            AuthSheet(start: signIn.start, session: session)
                .environment(session)
        }
        .onChange(of: session.user?.id) { signIn.sessionChanged() }
    }
}
