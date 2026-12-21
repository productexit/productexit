import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The tabs, and what they share: the account behind the photo, and the one sign-in sheet. Also where the app hears of links and of coming to the foreground.
/// Signing in is never required to open the app.
struct RootView: View {
    private enum AppTab: Hashable { case browse, saved, inbox, deals, sell }

    private let session: SessionModel
    private let notices: AccountNotices
    private let noticesWindow: AccountNoticesWindow
    private let settings: NotificationSettings
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.apiBaseURL) private var baseURL
    @State private var tab = AppTab.browse
    @State private var signIn: SignInPrompt
    @State private var isAccountOpen = false
    @State private var watchlist: Watchlist
    @State private var savedSearches: SavedSearches
    /// A saved search to run in Browse.
    @State private var openedSearch: ListingFilter?

    init(session: SessionModel, notices: AccountNotices, noticesWindow: AccountNoticesWindow, settings: NotificationSettings) {
        self.session = session
        self.notices = notices
        self.noticesWindow = noticesWindow
        self.settings = settings
        _signIn = State(initialValue: SignInPrompt(session: session))
        let limits = FreeLimits(client: session.client)
        _watchlist = State(initialValue: Watchlist(session: session, limits: limits))
        _savedSearches = State(initialValue: SavedSearches(session: session, limits: limits))
    }

    var body: some View {
        VStack(spacing: 0) {
            if notices.confirmation.isNeeded {
                VerifyBanner(confirmation: notices.confirmation, email: session.user?.email ?? "")
            }
            tabs
        }
        .environment(\.isAccountOpen, $isAccountOpen)
        .signInSheet(signIn, session: session, isHere: !isAccountOpen)
        .sheet(isPresented: $isAccountOpen) {
            AccountView(notices: notices, settings: settings)
                .signInSheet(signIn, session: session, isHere: true) // a view can't present over its own sheet
        }
        .environment(signIn)
        .environment(settings) // for listings opened from public pages
        .environment(watchlist)
        .environment(savedSearches)
        .environment(\.openInBrowse, OpenInBrowse { filter in
            openedSearch = filter
            tab = .browse
        })
        .stepUpPrompt(client: session.client)
        .onChange(of: session.user?.id) {
            signIn.sessionChanged()
            watchlist.personChanged()
            savedSearches.personChanged()
            ProtectedFile.removeAll() // nothing one person opened stays for the next
        }
        .onChange(of: session.user?.id, initial: true) { Task { await settings.sessionChanged() } }
        .onChange(of: session.phase, initial: true) { Task { await notices.sessionChanged() } }
        .onChange(of: notices.current, initial: true) { noticesWindow.update() }
        .onChange(of: scenePhase) {
            guard scenePhase == .active else { return }
            noticesWindow.update()
            Task { await notices.becameActive() }
            Task { await settings.load() }
        }
        .onOpenURL { url in
            guard let host = baseURL.host(), let link = DeepLink(url, host: host) else { return }
            Task { await notices.open(link, signingInWith: signIn) }
        }
    }

    private var tabs: some View {
        TabView(selection: $tab) {
            Tab("Browse", systemImage: "magnifyingglass", value: AppTab.browse) {
                BrowseView(client: session.client, settings: settings, opened: $openedSearch)
            }
            Tab("Saved", systemImage: "heart", value: AppTab.saved) { SavedView(client: session.client, settings: settings) }
            Tab("Inbox", systemImage: "tray", value: AppTab.inbox) { InboxView(settings: settings) }
            Tab("Offers", systemImage: "tag", value: AppTab.deals) { DealsView(client: session.client, settings: settings) }
            Tab("Sell", systemImage: "storefront", value: AppTab.sell) { SellView() }
        }
        .tabViewStyle(.sidebarAdaptable)
    }
}
