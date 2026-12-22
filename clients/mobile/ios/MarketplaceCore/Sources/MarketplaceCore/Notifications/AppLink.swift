import Foundation
import Observation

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
    /// Another page of the account sheet.
    case account(AccountLink)
    case profile(userID: String)
    /// Another public page the app shows itself, such as a guide.
    case page(PublicPage)
    /// The link that confirms an email address. The token is a secret.
    case verifyEmail(token: String)
    /// A page of the website the app doesn't have yet, with its query: `ComingNotice` says where it is.
    case coming(String)

    /// First segments of website pages the app doesn't have yet (stages 3 to 5, and a few the website keeps).
    private static let websitePages: Set<String> = [
        "studio", "deals", "pricing", "account", "billing", "legal", "c", "team", "admin", "github",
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
            case "account", "account/security": self = .account(.home) // password and two-factor are there
            case "profile": self = .account(.profile)
            case "studio/settings": self = .account(.notifications) // the website keeps email settings in Studio
            case "help": self = .account(.help)
            case _ where segments.count == 2 && segments[0] == "legal":
                if let url = URL(string: parts.path), let kind = LegalKind(link: url) {
                    self = .account(.legal(kind))
                } else {
                    self = .coming(withQuery)
                }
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

/// A page of the account sheet that a link can open.
public enum AccountLink: Hashable, Sendable {
    /// The sheet itself.
    case home
    case profile, buyerProfile, notifications, help
    case legal(LegalKind)
}

/// The app's tabs.
public enum AppTab: Hashable, Sendable {
    case browse, saved, inbox, deals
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
        case .buyerProfile, .account, .coming, .verifyEmail: nil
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
        case .account(let page): "AppLink.account(\(page))"
        case .profile(let id): "AppLink.profile(\(id))"
        case .page(let page): "AppLink.page(\(page))"
        case .verifyEmail: "AppLink.verifyEmail"
        case .coming(let path): "AppLink.coming(\(path))"
        }
    }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }
}

/// Which tab is showing, and the one link waiting for a tab to open it. A tab takes its link once
/// (`take(_:)`); a link its tab never takes goes when another tab is chosen, so it can't open later by surprise.
@MainActor
@Observable
public final class AppNavigation {
    public struct Request: Equatable, Sendable {
        public let tab: AppTab
        public let link: AppLink
    }

    public var tab = AppTab.browse {
        didSet { if let request, request.tab != tab { self.request = nil } }
    }
    public private(set) var request: Request?
    /// A page of the website the app doesn't have, for `ComingNotice`.
    public var comingPath: String?
    /// A page of the account sheet to open.
    public var account: AccountLink?

    public init() {}

    /// - Parameter current: the tab it was opened from (`AppLink.tab(openedFrom:)`).
    public func open(_ link: AppLink, from current: AppTab? = nil) {
        if let target = link.tab(openedFrom: current) {
            tab = target
            request = Request(tab: target, link: link)
            return
        }
        switch link {
        case .buyerProfile: account = .buyerProfile
        case .account(let page): account = page
        case .coming(let path): comingPath = path
        default: break // confirming an email address is the caller's
        }
    }

    /// The link waiting for `tab`, once.
    public func take(_ tab: AppTab) -> AppLink? {
        guard let request, request.tab == tab else { return nil }
        self.request = nil
        return request.link
    }
}

/// Website pages where something is bought: the app says only that they aren't here, with no button, link or mention of
/// what they cost (App Store guideline 3.1.1), until a stage brings in-app purchase.
public enum PurchasePages {
    public static let notice = "This isn't available in the app."

    /// `/pricing`, `/account/billing` and starting a listing (where a listing plan is chosen), with anything below them or a query.
    public static func contains(path: String) -> Bool {
        let page = path.prefix { $0 != "?" && $0 != "#" }
        return ["/pricing", "/account/billing", "/studio/listings/new"].contains { page == $0 || page.hasPrefix($0 + "/") }
    }
}
