import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

/// A listing as the server sends it, with some fields replaced.
func listing(_ changes: [String: Any] = [:]) throws -> Listing {
    var json: [String: Any] = [
        "id": "6a0f7d0e-0000-4000-8000-000000000001", "path": "/listings/acme-6a0f7d0e", "name": "Acme",
        "logoUrl": "/api/v1/logos/abc?v=20261201", "tagline": "Invoices for dentists", "category": "developer_tools",
        "billingModel": "subscription", "stage": "post_revenue", "techStack": ["Go"], "listingType": "fixed_price",
        "askingPriceCents": 6_400_000, "auction": NSNull(), "currency": "USD", "displayPriceCents": NSNull(),
        "publishedAt": "2026-12-01T10:00:00.123456Z", "ageMonths": 14, "mrrCents": 412_000, "payingCustomers": 1200,
        "traction": [Any](), "revenueVerified": false, "codeScanPassed": false, "domainUnverified": false,
        "ndaRequired": false, "status": "published", "earlyAccess": false, "plan": "basic", "featured": false,
    ]
    json.merge(changes) { $1 }
    return try APIJSON.decoder().decode(Listing.self, from: JSONSerialization.data(withJSONObject: json))
}

func auction(_ changes: [String: Any] = [:]) -> [String: Any] {
    let json: [String: Any] = [
        "startingBidCents": 500_000, "currentBidCents": NSNull(), "bidCount": 0,
        "endsAt": "2026-12-10T12:00:00Z", "reserveMet": false,
    ]
    return ["listingType": "auction", "auction": json.merging(changes) { $1 }]
}

private let us = Locale(identifier: "en_US")
private func shown(_ changes: [String: Any] = [:]) throws -> ListingPresentation {
    ListingPresentation(try listing(changes), locale: us)
}

@Suite struct ListingTests {
    @Test func decodesValuesItDoesNotKnow() throws {
        let odd = try listing(["stage": "building", "category": "space_travel", "listingType": "raffle", "plan": "gold", "extra": 1])
        #expect(odd.stage == .unknown)
        let card = ListingPresentation(odd, locale: us)
        #expect(card.category == "Space travel")
        #expect(card.stage == nil)
        #expect(card.metrics.map(\.label) == ["Age"])
    }

    @Test func decodesAPage() throws {
        let page = try APIJSON.decoder().decode(
            ListingPage.self, from: Data(#"{"listings":[],"total":3,"limit":24,"offset":0}"#.utf8)
        )
        #expect(page.total == 3 && page.listings.isEmpty)
    }

    @Test func fixedPrice() throws {
        #expect(try shown().price == .init(label: "Asking price", amount: "$64,000", approximate: nil))
        #expect(try shown().auctionStatus(now: .now) == nil)
    }

    @Test func approximatePriceOnlyInAnotherCurrency() throws {
        #expect(try shown(["displayPriceCents": 5_900_000, "displayCurrency": "EUR"]).price.approximate == "≈ €59,000")
        #expect(try shown(["displayPriceCents": 6_400_000, "displayCurrency": "USD"]).price.approximate == nil)
    }

    @Test func auctionPrices() throws {
        #expect(try shown(auction()).price == .init(label: "Starting bid", amount: "$5,000", approximate: nil))
        #expect(try shown(auction(["currentBidCents": 750_050])).price.amount == "$7,500.50")
        #expect(try shown(auction(["currentBidCents": 750_050])).price.label == "Current bid")
    }

    @Test(arguments: [
        (-1.0, "Ended", "Ended"),
        (30, "<1m left", "less than a minute left"),
        (5 * 60, "5m left", "5 minutes left"),
        (3600 + 60, "1h 1m left", "1 hour 1 minute left"),
        (2 * 86_400 + 4 * 3600, "2d 4h left", "2 days 4 hours left"),
    ] as [(Double, String, String)])
    func timeLeft(seconds: Double, text: String, spoken: String) throws {
        let card = try shown(auction(["bidCount": 1, "reserveMet": true]))
        let end = try #require(try listing(auction()).auction?.endsAt)
        let now = end.addingTimeInterval(-seconds)
        #expect(card.auctionStatus(now: now) == "1 bid · \(text) · Reserve met")
        #expect(card.auctionStatus(now: now, spoken: true) == "1 bid, \(spoken), Reserve met")
    }

    @Test func revenueMetrics() throws {
        #expect(try shown().metrics == [
            .init(label: "MRR", value: "$4,120"), .init(label: "Customers", value: "1,200"), .init(label: "Age", value: "14 mo"),
        ])
    }

    @Test func tractionBeforeRevenue() throws {
        let signals: [[String: Any]] = [
            ["label": "Users", "value": 5000], ["label": "Users", "value": 1], ["label": "Stars", "value": 12], ["label": "Third", "value": 1],
        ]
        let card = try shown(["stage": "pre_revenue", "mrrCents": NSNull(), "traction": signals, "ageMonths": 0])
        #expect(card.metrics == [
            .init(label: "Users", value: "5,000"), .init(label: "Stars", value: "12"), .init(label: "Age", value: "<1 mo"),
        ])
    }

    @Test func listingBehindAnNDA() throws {
        let hidden = try listing([
            "name": "Confidential listing", "logoUrl": "", "mrrCents": NSNull(), "payingCustomers": NSNull(),
            "techStack": [String](), "ndaRequired": true,
        ])
        let card = ListingPresentation(hidden, locale: us)
        #expect(card.badges == [.nda])
        #expect(card.metrics.first == .init(label: "MRR", value: nil))
        #expect(card.logoURL(base: URL(string: "https://api.test")!) == nil)
    }

    @Test func badges() throws {
        let card = try shown(auction().merging([
            "ndaRequired": true, "earlyAccess": true, "revenueVerified": true, "codeScanPassed": true, "domainUnverified": true,
        ]) { $1 })
        #expect(card.badges == [.auction, .nda, .earlyAccess, .verifiedRevenue, .codeScanned, .unverifiedDomain])
    }

    @Test(arguments: [
        ("/api/v1/logos/abc?v=1", "https://api.test:8443/api/v1/logos/abc?v=1"),
        ("https://cdn.test/a.png", "https://cdn.test/a.png"),
        ("", nil), ("//evil.test/a.png", nil), ("http://cdn.test/a.png", nil), ("file:///etc/passwd", nil),
    ] as [(String, String?)])
    func logo(path: String, expected: String?) throws {
        #expect(try shown(["logoUrl": path]).logoURL(base: URL(string: "https://api.test:8443")!)?.absoluteString == expected)
    }
}
