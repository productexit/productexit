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
    @State private var navigator = AppNavigator()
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
                .comingNotice($navigator.coming, isHere: isAccountOpen)
        }
        .comingNotice($navigator.coming, isHere: !isAccountOpen)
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
            .onChange(of: session.phase, initial: true) {
                Task { await notices.sessionChanged() }
                Task {
                    await push.sessionChanged()
                    openTappedPush()
                    await counts.load()
                }
            }
            .onChange(of: notices.current, initial: true) { noticesWindow.update() }
            .modifier(Foreground(
                scenePhase: scenePhase, notices: notices, noticesWindow: noticesWindow, settings: settings, push: push, counts: counts
            ))
            .onChange(of: push.pendingTap) { openTappedPush() }
            .onChange(of: counts.activity) { push.showBadge(counts.activity) }
            .onChange(of: push.isExplaining) {
                guard push.isExplaining else { return }
                Task {
                    try? await Task.sleep(for: .milliseconds(700)) // a sheet the action came from may be closing
                    PushExplanation.present(push)
                }
            }
            .onChange(of: navigator.accountPage) { if navigator.accountPage != nil { isAccountOpen = true } }
            .task {
                delegate.onArrival = { [counts] in Task { await counts.load() } }
                delegate.registration = push
            }
    }

    private var tabs: some View {
        TabView(selection: $navigator.tab) {
            Tab("Browse", systemImage: "magnifyingglass", value: AppNavigator.Tab.browse) {
                BrowseView(client: session.client, settings: settings, opened: $openedSearch)
            }
            Tab("Saved", systemImage: "heart", value: AppNavigator.Tab.saved) { SavedView(client: session.client, settings: settings) }
            Tab("Inbox", systemImage: "tray", value: AppNavigator.Tab.inbox) { InboxView(settings: settings) }
                .badge(counts.inbox)
            Tab("Offers", systemImage: "tag", value: AppNavigator.Tab.deals) { DealsView(client: session.client, settings: settings) }
            Tab("Sell", systemImage: "storefront", value: AppNavigator.Tab.sell) { SellView() }
        }
        .tabViewStyle(.sidebarAdaptable)
    }

    private func open(_ link: AppLink) {
        if case .verifyEmail(let token) = link {
            Task { await notices.confirmEmail(token: token, signingInWith: signIn) }
            return
        }
        // A tab's page can't show above the account sheet.
        if isAccountOpen, link != .buyerProfile, !link.isComing { isAccountOpen = false }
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
                await counts.load()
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
    let counts: UnreadCounts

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
                    await counts.load()
                    try? await Task.sleep(for: .seconds(30))
                }
            }
    }
}

/// Which tab is showing, and the page a link asked a tab to open. The tab takes it with `take(_:)`.
@MainActor
@Observable
final class AppNavigator {
    typealias Tab = AppTab

    struct Request: Equatable {
        let tab: Tab
        let link: AppLink
    }

    var tab = Tab.browse
    private(set) var request: Request?
    var coming: ComingPage?
    /// A page of the account sheet to open.
    var accountPage: AccountPage?

    /// - Parameter tab: the tab it was opened from (`AppLink.tab(openedFrom:)`).
    func open(_ link: AppLink, from tab: Tab? = nil) {
        if let target = link.tab(openedFrom: tab) {
            self.tab = target
            request = Request(tab: target, link: link)
            return
        }
        switch link {
        case .buyerProfile: accountPage = .buyerProfile
        case .coming(let path): coming = ComingPage(path: path)
        default: break // confirming an email is RootView's
        }
    }

    /// The link waiting for `tab`, once.
    func take(_ tab: Tab) -> AppLink? {
        guard let request, request.tab == tab else { return nil }
        self.request = nil
        return request.link
    }

}

extension AppLink {
    var isComing: Bool { if case .coming = self { true } else { false } }
}
