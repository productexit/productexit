import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

/// Briefwell, the fixed-price listing in `fixed-buyer.json`: asking $132,000 in USD.
let briefwellID = "20000104-0000-4000-8000-000000000104"
let briefwellPath = "/api/v1/listings/\(briefwellID)"
let briefwellOffers = "\(briefwellPath)/offers"
let enUS = Locale(identifier: "en_US")
let denverTime = TimeZone(identifier: "America/Denver")!

/// The captured listing as the server would send it, with some fields replaced.
func listingJSON(_ change: (inout [String: Any]) -> Void = { _ in }) throws -> HTTPResponse {
    var root = try #require(try JSONSerialization.jsonObject(with: fixture("fixed-buyer")) as? [String: Any])
    var listing = try #require(root["listing"] as? [String: Any])
    change(&listing)
    root["listing"] = listing
    return HTTPResponse(status: 200, body: try JSONSerialization.data(withJSONObject: root))
}

/// The signed-in buyer's view of the listing, with this offer waiting.
func viewer(pending: [String: Any]?, dealID: String? = nil) -> [String: Any] {
    ["isSeller": false, "watching": false, "productId": NSNull(), "pendingOffer": pending ?? NSNull(), "dealId": dealID ?? NSNull()]
}

/// The API's `OfferRef` as a JSON answer.
func offerRefJSON(_ id: String, _ amountCents: Int64, awaiting: String = "seller") -> HTTPResponse {
    .json(#"{"offer":{"id":"\#(id)","amountCents":\#(amountCents),"createdAt":"2026-12-21T09:00:00-07:00","proposedBy":"buyer","awaiting":"\#(awaiting)","message":"","expiresAt":"2026-12-28T09:00:00-07:00","inspectionDays":null,"supportDays":null,"termsNote":"","round":1}}"#, status: 201)
}

/// Counts what each step of a test asked for.
@MainActor
final class Changes {
    var count = 0
    func record() async { count += 1 }
}

extension FakeServer {
    /// The listing page's own re-read after an action, as the app does it: nil when that read failed.
    @MainActor func recheck(_ client: APIClient) -> OfferRecheck {
        let api = ListingDetailAPI(client: client)
        let page = ListingPageModel { try await api.load(idOrPath: briefwellID, currency: nil, counted: $0) }
        return { await page.reloaded().map { OfferStanding($0.viewer) } }
    }
}
