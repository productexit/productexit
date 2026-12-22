import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The tabs, and what they share: the account behind the photo, and the one sign-in sheet. Also where the app hears of links, of push taps
/// and of coming to the foreground. Signing in is never required to open the app.
struct RootView: View {
    private let session: SessionModel
    private let notices: AccountNotices
    private let noticesWindow: AccountNoticesWindow
    private let settings: NotificationSettings
    private let push: PushRegistration
    private let delegate: PushDelegate
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.apiBaseURL) private var baseURL
    @State private var navigator = AppNavigation()
    @State private var counts: UnreadCounts
    @State private var signIn: SignInPrompt
    @State private var isAccountOpen = false
    @State private var watchlist: Watchlist
    @State private var savedSearches: SavedSearches
    /// A saved search to run in Browse.
    @State private var openedSearch: ListingFilter?

    init(
        session: SessionModel, notices: AccountNotices, noticesWindow: AccountNoticesWindow, settings: NotificationSettings,
        push: PushRegistration, delegate: PushDelegate
    ) {
        self.session = session
        self.notices = notices
        self.noticesWindow = noticesWindow
        self.settings = settings
        self.push = push
        self.delegate = delegate
        _signIn = State(initialValue: SignInPrompt(session: session))
        let limits = FreeLimits(client: session.client)
        _watchlist = State(initialValue: Watchlist(session: session, limits: limits))
        _savedSearches = State(initialValue: SavedSearches(session: session, limits: limits))
        _counts = State(initialValue: UnreadCounts(session: session))
    }

    var body: some View {
        hearing
            .onOpenURL { url in
                guard let host = baseURL.host(), let link = DeepLink(url, host: host) else { return }
                open(link.link)
            }
    }

    private var presenting: some View {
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
                .comingNotice(coming, isHere: isAccountOpen)
        }
        .comingNotice(coming, isHere: !isAccountOpen)
        .environment(signIn)
        .environment(settings) // for listings opened from public pages
        .environment(watchlist)
        .environment(savedSearches)
        .environment(\.openInBrowse, OpenInBrowse { filter in
            openedSearch = filter
            navigator.tab = .browse
        })
        .environment(navigator)
        .environment(push)
        .environment(counts)
        .stepUpPrompt(client: session.client)
    }

    /// What the app hears of: the session, push, badges and the foreground.
    private var hearing: some View {
        presenting
            .onChange(of: session.user?.id) {
                signIn.sessionChanged()
                watchlist.personChanged()
                savedSearches.personChanged()
                ProtectedFile.removeAll() // nothing one person opened stays for the next
            }
            .onChange(of: session.user?.id, initial: true) { Task { await settings.sessionChanged() } }
            // The hearts on listing cards fill from the watchlist.
            .task(id: session.user?.id) { await watchlist.loadIfNeeded() }
            .onChange(of: scenePhase) { if scenePhase == .active { Task { await watchlist.refreshHearts() } } }
            .onChange(of: session.phase, initial: true) {
                Task { await notices.sessionChanged() }
                Task {
                    await push.sessionChanged()
                    openTappedPush()
                    await refreshCounts()
                }
            }
            .onChange(of: notices.current, initial: true) { noticesWindow.update() }
            .modifier(Foreground(
                scenePhase: scenePhase, notices: notices, noticesWindow: noticesWindow, settings: settings, push: push, refreshCounts: refreshCounts
            ))
            .onChange(of: push.pendingTap) { openTappedPush() }
            .onChange(of: counts.inbox) { push.showBadge(counts.inbox) }
            .onChange(of: push.isExplaining) {
                guard push.isExplaining else { return }
                Task {
                    try? await Task.sleep(for: .milliseconds(700)) // a sheet the action came from may be closing
                    PushExplanation.present(push)
                }
            }
            .onChange(of: navigator.account) { if navigator.account != nil { isAccountOpen = true } }
            .task {
                delegate.onArrival = { Task { await refreshCounts() } }
                delegate.registration = push
            }
    }

    private var tabs: some View {
        TabView(selection: $navigator.tab) {
            Tab("Browse", systemImage: "magnifyingglass", value: AppTab.browse) {
                BrowseView(client: session.client, settings: settings, opened: $openedSearch)
            }
            Tab("Saved", systemImage: "heart", value: AppTab.saved) { SavedView(client: session.client, settings: settings) }
            Tab("Inbox", systemImage: "tray", value: AppTab.inbox) { InboxView(settings: settings) }
                .badge(counts.inbox)
            Tab("Offers", systemImage: "tag", value: AppTab.deals) { DealsView(client: session.client, settings: settings) }
            Tab("Sell", systemImage: "storefront", value: AppTab.sell) { SellView() }
        }
        .tabViewStyle(.sidebarAdaptable)
    }

    private var coming: Binding<ComingPage?> {
        Binding(get: { navigator.comingPath.map { ComingPage(path: $0) } }, set: { navigator.comingPath = $0?.path })
    }

    /// The counts, and the app icon's badge from them, each time.
    private func refreshCounts() async {
        await counts.load()
        push.showBadge(counts.inbox)
    }

    private func open(_ link: AppLink) {
        if case .verifyEmail(let token) = link {
            Task { await notices.confirmEmail(token: token, signingInWith: signIn) }
            return
        }
        // A tab's page can't show above the account sheet.
        if isAccountOpen, link.tab() != nil { isAccountOpen = false }
        navigator.open(link)
    }

    /// Once the saved sign-in has been checked. A push for another account opens Browse and says nothing.
    private func openTappedPush() {
        guard let opening = push.takeTap() else { return }
        open(opening.link)
        if let id = opening.notificationID {
            let api = ActivityAPI(client: session.client)
            Task {
                try? await api.markRead(ids: [id])
                await refreshCounts()
            }
        }
    }
}

/// Coming back to the foreground, and the badges while the app is there.
private struct Foreground: ViewModifier {
    let scenePhase: ScenePhase
    let notices: AccountNotices
    let noticesWindow: AccountNoticesWindow
    let settings: NotificationSettings
    let push: PushRegistration
    let refreshCounts: @MainActor () async -> Void

    func body(content: Content) -> some View {
        content
            .onChange(of: scenePhase) {
                guard scenePhase == .active else { return }
                noticesWindow.update()
                Task { await notices.becameActive() }
                Task { await settings.load() }
                Task { await push.refreshPermission() }
            }
            .task(id: scenePhase) {
                // The badges: every 30 seconds while the app is in front, and on coming back to it.
                guard scenePhase == .active else { return }
                while !Task.isCancelled {
                    await refreshCounts()
                    try? await Task.sleep(for: .seconds(30))
                }
            }
    }
}

