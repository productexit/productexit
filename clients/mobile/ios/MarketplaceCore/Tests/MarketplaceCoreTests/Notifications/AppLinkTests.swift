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
        ("/help", .coming("/help")),
        ("/legal/terms", .coming("/legal/terms")),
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
        #expect([AppLink.buyerProfile, .coming("/pricing"), .verifyEmail(token: "t")].allSatisfy { $0.tab() == nil })
    }

    @Test func theTokenIsNeverPrinted() {
        let link = AppLink(path: "/verify-email?token=secret")
        var dumped = ""
        dump(link, to: &dumped)
        #expect(!"\(link) \(String(reflecting: link)) \(dumped)".contains("secret"))
    }
}
