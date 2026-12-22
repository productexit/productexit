import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let us = Locale(identifier: "en_US")
private let denver = TimeZone(identifier: "America/Denver")!

private func query(_ server: FakeServer, _ path: String, _ index: Int) -> [String: String] {
    let url = server.requests(to: path)[index].url!
    let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
    return Dictionary(items.map { ($0.name, $0.value ?? "") }) { $1 }
}

/// A seller's share link, and an email's campaign tag, as links carry them.
@MainActor
@Suite struct ListingLinkTests {
    @Test func aShareLinkKeepsItsTokenAndTag() throws {
        let route = try #require(ListingRoute("/listings/tallymatch-20000102?share=tok-123&src=email"))
        #expect(route.ref == "tallymatch-20000102")
        #expect(route.share == "tok-123")
        #expect(route.src == "email")
        #expect(!route.openedInApp)
        #expect(!route.description.contains("tok-123")) // the token opens a listing before its public date
        #expect(ListingRoute("/listings/tallymatch-20000102?share=\(String(repeating: "a", count: 101))")?.share == nil)
        #expect(ListingRoute(try detail("fixed-buyer").id)?.openedInApp == false)
    }

    /// The token goes with every load, so the page stays open to them; the tag only with the visit that counts.
    @Test func theTokenOnEveryLoadAndTheTagOnTheFirst() async throws {
        let server = FakeServer()
        let path = "/api/v1/listings/tallymatch-20000102"
        server[path] = HTTPResponse(status: 200, body: try fixture("early-pro"))
        let api = ListingDetailAPI(client: server.session().client)
        let route = try #require(ListingRoute("/listings/tallymatch-20000102?share=tok-123&src=email"))
        let page = ListingPageModel(visitKey: route.shortID, visits: ListingVisits()) {
            try await api.load(route: route, currency: nil, counted: $0)
        }
        await page.loadIfNeeded()
        await page.reload()
        #expect(page.listing?.earlyAccessUntil != nil)
        #expect(query(server, path, 0) == ["share": "tok-123", "src": "email"])
        #expect(query(server, path, 1) == ["share": "tok-123", "view": "0"])
    }

    @Test func openedInsideTheAppSaysSo() async throws {
        let server = FakeServer()
        let path = "/api/v1/listings/20000104-0000-4000-8000-000000000104"
        server[path] = HTTPResponse(status: 200, body: try fixture("fixed-buyer"))
        let api = ListingDetailAPI(client: server.session().client)
        let route = ListingRoute(inApp: "20000104-0000-4000-8000-000000000104")
        _ = try await api.load(route: route, currency: nil, counted: true)
        _ = try await api.load(route: route, currency: nil, counted: false)
        #expect(query(server, path, 0) == ["ref": "internal"])
        #expect(query(server, path, 1) == ["view": "0"])
    }

    /// As the website counts a listing once per tab, the app counts it once while it runs.
    @Test func aListingCountsOncePerSession() async throws {
        let server = FakeServer()
        let path = "/api/v1/listings/20000104-0000-4000-8000-000000000104"
        server[path] = HTTPResponse(status: 200, body: try fixture("fixed-buyer"))
        let api = ListingDetailAPI(client: server.session().client)
        let visits = ListingVisits()
        let route = ListingRoute(inApp: "20000104-0000-4000-8000-000000000104")
        for _ in 0..<2 {
            let page = ListingPageModel(visitKey: route.shortID, visits: visits) { try await api.load(route: route, currency: nil, counted: $0) }
            await page.loadIfNeeded()
        }
        #expect(query(server, path, 0)["view"] == nil)
        #expect(query(server, path, 1)["view"] == "0")
    }

    @Test func notFoundDoesNotRepeatItsTitle() {
        #expect(ListingPageModel.missingText("Listing not found.") == "It may have been sold or taken down.")
        #expect(ListingPageModel.missingText("This listing was removed.") == "This listing was removed. It may have been sold or taken down.")
    }
}

@Suite struct MRRChartViewsTests {
    private func chart(_ change: (inout [String: Any]) -> Void = { _ in }) throws -> ListingSections.MRRChart? {
        let shown = ListingSections(try detail("fixed-buyer", change), now: captured, locale: us, timeZone: denver)
        return shown.sections.lazy.compactMap { if case .mrr(let c) = $0 { c } else { nil } }.first
    }

    private func withMovement(_ listing: inout [String: Any], months: Int) {
        var history = listing["mrrHistory"] as! [[String: Any]]
        for index in history.indices.suffix(months) {
            history[index]["newMrrCents"] = 20_000
            history[index]["expansionMrrCents"] = 5_000
            history[index]["contractionMrrCents"] = 1_000
            history[index]["churnedMrrCents"] = NSNull()
        }
        listing["mrrHistory"] = history
    }

    /// The website's rules: movement needs two months that have it, profit needs stated costs and some revenue.
    @Test func whichViewsAreOffered() throws {
        #expect(try chart()?.views == [.mrr, .profit])
        #expect(try chart { withMovement(&$0, months: 1) }?.views == [.mrr, .profit])
        #expect(try chart { withMovement(&$0, months: 2) }?.views == [.mrr, .movement, .profit])
        var noCosts = try chart { listing in
            var metrics = listing["metrics"] as! [String: Any]
            metrics["monthlyCostsCents"] = NSNull()
            listing["metrics"] = metrics
        }
        #expect(noCosts?.views == [.mrr])
        noCosts = try chart { listing in
            var history = listing["mrrHistory"] as! [[String: Any]]
            for index in history.indices { history[index]["revenueCents"] = 0 }
            listing["mrrHistory"] = history
        }
        #expect(noCosts?.views == [.mrr])
        #expect(ListingSections.MRRChart.View.allCases.map(\.label) == ["MRR", "MRR movement", "Revenue, costs and profit"])
    }

    @Test func movementGoesUpAndDownWithAWordForEachMonth() throws {
        let movement = try #require(try chart { withMovement(&$0, months: 2) }?.movement)
        #expect(movement.months.count == 2)
        #expect(movement.months[0].spoken == "November 2026: new +$200, expansion +$50, contraction -$10, churned n/a")
        #expect(movement.bars.filter { $0.spokenMonth == "November 2026" }.map(\.cents) == [20_000, 5_000, -1_000])
        #expect(movement.bars.map(\.series).first == "New")
        #expect(movement.summary == "Over 2 months: $400 new, $100 expansion, $20 contraction and $0 churned MRR.")
    }

    @Test func profitIsRevenueLessTheStatedCosts() throws {
        let profit = try #require(try chart()?.profit)
        #expect(profit.months.count == 12)
        #expect(profit.months.last?.spoken == "December 2026: revenue $4,400, costs $96, profit $4,304")
        #expect(profit.bars.filter { $0.spokenMonth == "December 2026" }.map(\.series) == ["Revenue", "Costs", "Profit"])
        #expect(profit.summary == "Revenue went from $3,858.93 in January 2026 to $4,400 in December 2026. Costs are $96 a month, leaving $4,304 profit in December 2026.")
        #expect(profit.note == "Costs are the seller's stated monthly running costs, the same every month.")
    }
}

@Suite struct AuctionEndTests {
    @Test func theEndIsShownBesideTheCountdown() throws {
        // The seller sees it on the price card. A bidder sees it in the bidding panel instead (`Bidding.ends`).
        let seller = try detail("auction-anon") { $0["viewer"] = ["isSeller": true, "watching": false, "productId": "p1"] }
        let page = ListingSections(seller, now: captured, locale: us, timeZone: denver)
        let price = try #require(page.sections.lazy.compactMap { if case .price(let p) = $0 { p } else { nil } }.first)
        #expect(price.ends(now: captured)?.replacing("\u{202F}", with: " ") == "Ends December 23, 2026 at 9:24 AM")
        let bidder = ListingSections(try detail("auction-anon"), now: captured, locale: us, timeZone: denver)
        #expect(bidder.sections.lazy.compactMap { if case .price(let p) = $0 { p } else { nil } }.first?.ends(now: captured) == nil)
        #expect(price.ends(now: captured.addingTimeInterval(3 * 86_400)) == nil)
    }

    /// While the auction runs the page needs a clock, so bidding is gone the moment it ends.
    @Test func thePageKnowsWhenItNeedsAClock() throws {
        let auction = try detail("auction-anon")
        #expect(ListingSections(auction, now: captured).isLive)
        #expect(ListingSections(auction, now: captured.addingTimeInterval(3 * 86_400)).isLive) // until the server closes it
        let closed = try detail("auction-anon") { listing in
            var a = listing["auction"] as! [String: Any]
            a["open"] = false
            listing["auction"] = a
        }
        #expect(!ListingSections(closed, now: captured).isLive)
        #expect(!ListingSections(try detail("auction-anon") { $0["status"] = "under_offer" }, now: captured).isLive)
        #expect(!ListingSections(try detail("fixed-buyer"), now: captured).isLive)
    }
}
