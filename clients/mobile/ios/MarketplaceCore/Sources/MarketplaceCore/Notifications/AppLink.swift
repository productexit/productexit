import Foundation

/// Where a path on the website opens in the app. The one map for notification links, push taps, universal links and
/// links on public pages (`PublicLinkTarget` uses it), so they can never disagree.
public enum AppLink: Hashable, Sendable {
    /// Browse. For anything the app can't make sense of, so a link never opens a blank screen.
    case home
    /// A listing's page. One that has gone says so there, with the server's message.
    case listing(ListingRoute)
    /// A conversation in the Inbox.
    case thread(id: String)
    /// The Inbox's messages.
    case inbox
    /// The offers the person made: the Deals tab.
    case offers
    /// The Saved tab's parts.
    case watchlist, savedSearches, invitations
    /// Account > Buyer profile.
    case buyerProfile
    case profile(userID: String)
    /// Another public page the app shows itself, such as a guide.
    case page(PublicPage)
    /// The link that confirms an email address. The token is a secret.
    case verifyEmail(token: String)
    /// A page of the website the app doesn't have yet, with its query: `ComingNotice` says where it is.
    case coming(String)

    /// First segments of website pages the app doesn't have yet (stages 3 to 5, and a few the website keeps).
    private static let websitePages: Set<String> = [
        "studio", "deals", "pricing", "account", "billing", "help", "legal", "c", "profile", "team", "admin", "github",
    ]

    /// - Parameter path: relative to the site, as notifications have them, such as `/listings/<id>?src=email`.
    public init(path: String) {
        guard path.hasPrefix("/"), !path.hasPrefix("//"), let parts = URLComponents(string: path),
              parts.scheme == nil, parts.host == nil
        else {
            self = .home
            return
        }
        let segments = parts.path.split(separator: "/").map(String.init)
        let withQuery = parts.path + (parts.percentEncodedQuery.map { "?\($0)" } ?? "")
        if let url = URL(string: path), let page = PublicPage(link: url, host: "") {
            if case .profile(let userID) = page { self = .profile(userID: userID) } else { self = .page(page) }
            return
        }
        let joined = segments.joined(separator: "/")
        switch (segments.count, segments.first ?? "") {
        case (0, _): self = .home
        case (2, "listings"): self = ListingRoute(withQuery).map(AppLink.listing) ?? .home
        case (1, "messages"): self = .inbox
        case (2, "messages"): self = .thread(id: segments[1])
        default:
            switch joined {
            case "deals", "offers", "me/offers": self = .offers
            case "watchlist": self = .watchlist
            case "account/saved-searches": self = .savedSearches
            case "account/invitations": self = .invitations
            case "account/buyer-profile": self = .buyerProfile
            case "verify-email":
                if let token = parts.queryItems?.first(where: { $0.name == "token" })?.value, !token.isEmpty {
                    self = .verifyEmail(token: token)
                } else {
                    self = .home
                }
            default:
                self = segments.first.map(Self.websitePages.contains) == true ? .coming(withQuery) : .home
            }
        }
    }
}

/// The app's tabs.
public enum AppTab: Hashable, Sendable {
    case browse, saved, inbox, deals, sell
}

extension AppLink {
    /// The tab it opens in, or nil for what opens over the tabs (Account's buyer profile, `ComingNotice`, confirming an
    /// email address).
    /// - Parameter current: the tab it was opened from. A listing, a profile or a public page opens there, so the Back
    ///   button returns to where they were; from outside the app (a push, a link), in Browse.
    public func tab(openedFrom current: AppTab? = nil) -> AppTab? {
        switch self {
        case .home: .browse
        case .listing, .profile, .page: current ?? .browse
        case .thread, .inbox: .inbox
        case .offers: .deals
        case .watchlist, .savedSearches, .invitations: .saved
        case .buyerProfile, .coming, .verifyEmail: nil
        }
    }
}

extension AppLink: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    /// Never the email token.
    public var description: String {
        switch self {
        case .home: "AppLink.home"
        case .listing(let route): "AppLink.listing(\(route))"
        case .thread(let id): "AppLink.thread(\(id))"
        case .inbox: "AppLink.inbox"
        case .offers: "AppLink.offers"
        case .watchlist: "AppLink.watchlist"
        case .savedSearches: "AppLink.savedSearches"
        case .invitations: "AppLink.invitations"
        case .buyerProfile: "AppLink.buyerProfile"
        case .profile(let id): "AppLink.profile(\(id))"
        case .page(let page): "AppLink.page(\(page))"
        case .verifyEmail: "AppLink.verifyEmail"
        case .coming(let path): "AppLink.coming(\(path))"
        }
    }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }
}
