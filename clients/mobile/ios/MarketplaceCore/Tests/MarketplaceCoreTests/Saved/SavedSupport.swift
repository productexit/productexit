import Foundation
import ProductExitKit
@testable import MarketplaceCore

/// A `ListingSummary` as the server sends it.
func summaryJSON(_ id: String, status: String = "published") -> String {
    let card: [String: Any] = [
        "id": id, "path": "/listings/acme-\(id.prefix(8))", "name": "Acme \(id.prefix(4))",
        "logoUrl": "", "tagline": "Invoices for dentists", "category": "developer_tools",
        "billingModel": "subscription", "stage": "post_revenue", "techStack": ["Go"], "listingType": "fixed_price",
        "askingPriceCents": 6_400_000, "auction": NSNull(), "currency": "USD", "displayPriceCents": NSNull(),
        "publishedAt": "2026-12-01T10:00:00.123456Z", "ageMonths": 14, "mrrCents": 412_000, "payingCustomers": 1200,
        "traction": [Any](), "revenueVerified": false, "codeScanPassed": false, "domainUnverified": false,
        "ndaRequired": false, "status": status, "earlyAccess": false, "plan": "basic", "featured": false,
    ]
    return String(decoding: try! JSONSerialization.data(withJSONObject: card), as: UTF8.self)
}

func watchlistReply(_ cards: (id: String, status: String)...) -> HTTPResponse {
    .json(#"{"listings":[\#(cards.map { summaryJSON($0.id, status: $0.status) }.joined(separator: ","))]}"#)
}

let listingA = "aaaaaaaa-0000-4000-8000-000000000001"
let listingB = "bbbbbbbb-0000-4000-8000-000000000002"
let listingC = "cccccccc-0000-4000-8000-000000000003"

func watchPath(_ id: String) -> String { "/api/v1/listings/\(id)/watch" }

let limitsReply = HTTPResponse.json(#"{"turnstileSiteKey":"","freeSavedSearchLimit":3,"freeWatchlistLimit":25}"#)
