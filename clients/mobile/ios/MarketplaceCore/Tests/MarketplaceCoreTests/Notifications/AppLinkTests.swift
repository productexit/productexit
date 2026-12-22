import Foundation
import Testing
@testable import MarketplaceCore

@Suite struct AppLinkTests {
    private static let listing = "20000102-0000-4000-8000-000000000102"
    private static let product = "30000102-0000-4000-8000-000000000102"

    /// Every link the server puts on a notification (`path:` in `server/internal/service`), and where it opens.
    nonisolated private static let notificationLinks: [(String, AppLink)] = [
        // Offers, bids, NDAs, watching, approval: listingPath.
        ("/listings/\(listing)", .listing(ListingRoute("/listings/\(listing)")!)),
        // A saved search's match, counted as email-alert traffic.
        ("/listings/tallymatch-20000102?src=email", .listing(ListingRoute("/listings/tallymatch-20000102?src=email")!)),
        ("/messages/c1d2e3f4-0000-4000-8000-000000000001", .thread(id: "c1d2e3f4-0000-4000-8000-000000000001")),
        ("/watchlist", .watchlist),
        ("/account/saved-searches", .savedSearches),
        ("/account/invitations", .invitations),
        ("/account/buyer-profile", .buyerProfile),
        // Stages 3 to 5: deal rooms, Studio, plans, billing, team.
        ("/deals/\(listing)", .coming("/deals/\(listing)")),
        ("/studio/offers", .coming("/studio/offers")),
        ("/studio/ndas", .coming("/studio/ndas")),
        ("/studio/messages", .coming("/studio/messages")),
        ("/studio/listings/\(product)", .coming("/studio/listings/\(product)")),
        ("/studio/listings/\(product)?tab=analytics", .coming("/studio/listings/\(product)?tab=analytics")),
        ("/studio/listings/\(product)?tab=data", .coming("/studio/listings/\(product)?tab=data")),
        ("/studio/archive/\(product)", .coming("/studio/archive/\(product)")),
        ("/pricing", .coming("/pricing")),
        ("/account/team", .coming("/account/team")),
        ("/account/billing", .coming("/account/billing")),
        ("/account/referrals", .coming("/account/referrals")),
        ("/account/data", .coming("/account/data")),
        // Notification settings: Studio's Settings on the website, Account in the app.
        ("/studio/settings", .account(.notifications)),
        // A diligence question with no deal and no listing.
        ("/deals", .offers),
    ]

    @Test(arguments: notificationLinks)
    func aNotificationOpens(path: String, link: AppLink) { #expect(AppLink(path: path) == link) }

    nonisolated private static let otherLinks: [(String, AppLink)] = [
        ("/me/offers", .offers),
        ("/offers", .offers),
        ("/messages", .inbox),
        ("/u/u2", .profile(userID: "u2")),
        ("/guides/valuing-saas", .page(.guide(slug: "valuing-saas"))),
        ("/sold", .page(.sold)),
        ("/verify-email?token=ab_C-1", .verifyEmail(token: "ab_C-1")),
        // What Account has.
        ("/help", .account(.help)),
        ("/legal/terms", .account(.legal(.terms))),
        ("/legal/acceptable-use", .account(.legal(.acceptableUse))),
        ("/legal/nonsense", .coming("/legal/nonsense")),
        ("/profile", .account(.profile)),
        ("/account", .account(.home)),
        ("/account/security", .account(.home)),
        ("/c/finance", .coming("/c/finance")),
    ]

    @Test(arguments: otherLinks)
    func otherPagesOfTheWebsite(path: String, link: AppLink) { #expect(AppLink(path: path) == link) }

    /// Nothing the app can't make sense of is ever a blank screen: it opens Browse.
    @Test(arguments: [
        "", "/", "/listings", "/listings/not-a-listing", "/no-such-page", "/x", "/messages/a/b", "/verify-email",
        "https://evil.test/listings/\(listing)", "javascript:alert(1)", "listings/\(listing)", "//evil.test/x",
    ])
    func anythingElseOpensHome(path: String) { #expect(AppLink(path: path) == .home) }

    @Test func theTabEachOpensIn() {
        let listing = AppLink(path: "/listings/\(Self.listing)")
        #expect(listing.tab() == .browse && listing.tab(openedFrom: .inbox) == .inbox)
        #expect(AppLink.profile(userID: "u2").tab(openedFrom: .saved) == .saved)
        #expect(AppLink.home.tab(openedFrom: .inbox) == .browse)
        #expect(AppLink.thread(id: "c1").tab(openedFrom: .browse) == .inbox && AppLink.inbox.tab() == .inbox)
        #expect(AppLink.offers.tab() == .deals)
        #expect([AppLink.watchlist, .savedSearches, .invitations].allSatisfy { $0.tab(openedFrom: .inbox) == .saved })
        #expect([AppLink.buyerProfile, .account(.help), .coming("/pricing"), .verifyEmail(token: "t")].allSatisfy { $0.tab() == nil })
    }

    @Test func theTokenIsNeverPrinted() {
        let link = AppLink(path: "/verify-email?token=secret")
        var dumped = ""
        dump(link, to: &dumped)
        #expect(!"\(link) \(String(reflecting: link)) \(dumped)".contains("secret"))
    }
}

@MainActor
@Suite struct AppNavigationTests {
    private let thread = AppLink.thread(id: "c1")

    /// A link switches to its tab and waits there until that tab takes it, once.
    @Test func aTabTakesItsLinkOnce() {
        let navigation = AppNavigation()
        navigation.open(thread)
        #expect(navigation.tab == .inbox && navigation.request?.tab == .inbox)
        #expect(navigation.take(.browse) == nil)
        #expect(navigation.take(.inbox) == thread)
        #expect(navigation.take(.inbox) == nil && navigation.request == nil)
    }

    @Test func oneAtATimeTheNewestWins() {
        let navigation = AppNavigation()
        navigation.open(thread)
        navigation.open(.watchlist)
        #expect(navigation.tab == .saved && navigation.take(.inbox) == nil && navigation.take(.saved) == .watchlist)
    }

    /// A tab that never takes its link (signed out, or not built yet) doesn't keep it: moving to another tab drops it.
    @Test func aLinkLeftBehindIsDropped() {
        let navigation = AppNavigation()
        navigation.open(.offers)
        #expect(navigation.tab == .deals)
        navigation.tab = .browse
        #expect(navigation.request == nil)
        navigation.tab = .deals
        #expect(navigation.take(.deals) == nil)
    }

    @Test func aPageOpensInTheTabItCameFrom() {
        let navigation = AppNavigation()
        navigation.tab = .inbox
        let listing = AppLink(path: "/listings/20000102-0000-4000-8000-000000000102")
        navigation.open(listing, from: .inbox)
        #expect(navigation.tab == .inbox && navigation.take(.inbox) == listing)
        navigation.open(.profile(userID: "u2"))
        #expect(navigation.tab == .browse && navigation.take(.browse) == .profile(userID: "u2"))
    }

    /// What opens over the tabs leaves the tab and the request alone.
    @Test func sheetsDontChangeTheTab() {
        let navigation = AppNavigation()
        navigation.tab = .saved
        navigation.open(.coming("/pricing"))
        navigation.open(.buyerProfile)
        #expect(navigation.comingPath == "/pricing" && navigation.account == .buyerProfile && navigation.tab == .saved)
        navigation.open(.account(.help))
        #expect(navigation.account == .help && navigation.request == nil)
        navigation.open(.verifyEmail(token: "t"))
        #expect(navigation.tab == .saved && navigation.request == nil)
    }
}

@Suite struct PurchasePagesTests {
    @Test func theNoticeNamesNoPriceAndOffersNoLink() {
        for path in ["/pricing", "/pricing?plan=pro", "/account/billing", "/account/billing/return?x=1", "/pricing/", "/studio/listings/new?x=1"] {
            #expect(PurchasePages.contains(path: path), "\(path)")
        }
        for path in ["/account/team", "/account", "/pricingx", "/studio", "/deals/1", "/account/billing-info"] {
            #expect(!PurchasePages.contains(path: path), "\(path)")
        }
        let notice = PurchasePages.notice.lowercased()
        #expect(!notice.contains("price") && !notice.contains("website") && !notice.contains("plan") && !notice.contains("."
            + "com"))
        #expect(notice.filter { $0 == "." }.count == 1)
    }
}
