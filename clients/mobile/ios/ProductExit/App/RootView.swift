import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The tabs, and the one sign-in sheet they share. Also where the app hears of links and of coming to the foreground.
/// Signing in is never required to open the app.
struct RootView: View {
    private enum AppTab: Hashable { case browse, watchlist, messages, studio, account }

    private let session: SessionModel
    private let notices: AccountNotices
    private let noticesWindow: AccountNoticesWindow
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.apiBaseURL) private var baseURL
    @State private var tab = AppTab.browse
    @State private var signIn: SignInPrompt

    init(session: SessionModel, notices: AccountNotices, noticesWindow: AccountNoticesWindow) {
        self.session = session
        self.notices = notices
        self.noticesWindow = noticesWindow
        _signIn = State(initialValue: SignInPrompt(session: session))
    }

    var body: some View {
        VStack(spacing: 0) {
            if notices.confirmation.isNeeded {
                VerifyBanner(confirmation: notices.confirmation, email: session.user?.email ?? "")
            }
            tabs
        }
        .environment(signIn)
        .sheet(isPresented: $signIn.isPresented, onDismiss: signIn.dismissed) {
            AuthSheet(prompt: signIn, session: session)
                .environment(session)
        }
        .stepUpPrompt(client: session.client)
        .onChange(of: session.user?.id) { signIn.sessionChanged() }
        .onChange(of: session.phase, initial: true) { Task { await notices.sessionChanged() } }
        .onChange(of: notices.current, initial: true) { noticesWindow.update() }
        .onChange(of: scenePhase) {
            guard scenePhase == .active else { return }
            noticesWindow.update()
            Task { await notices.becameActive() }
        }
        .onOpenURL { url in
            guard let host = baseURL.host(), let link = DeepLink(url, host: host) else { return }
            Task { await notices.open(link, signingInWith: signIn) }
        }
    }

    private var tabs: some View {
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
    }
}
