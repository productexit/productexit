import AdminCore
import Foundation
import ProductExitKit
import Testing

struct ListingDetailTests {
    private func detail(_ status: String = "pending_review", canAct: Bool = true, extra: String = "") throws -> StaffListingDetail {
        try decode("""
        {"id":"l1","productId":"p1","name":"App","sellerId":"s1","sellerName":"Ann","status":"\(status)","listingType":"fixed_price",
         "askingPriceCents":100,"currency":"USD","publishedAt":null,"submittedAt":"2026-12-02T10:00:00.123456789Z","createdAt":"2026-12-01T10:00:00Z",
         "offerCount":0,"openFlags":1,"verifications":["domain"],"publicAt":null,"promotion":null,"tagline":"","description":"","category":"saas",
         "websiteUrl":"","saleReason":"","mrrCents":null,"removedAt":null,"removalReason":"","reviewNote":"","sellerCreatedAt":"2026-12-01T10:00:00Z",
         "canAct":\(canAct),"flags":[{"id":"f","listingId":"l1","source":"system","reason":"brand_new_reason","detail":"","status":"open",
         "reporterName":"","createdAt":"2026-12-01T10:00:00Z","resolvedAt":null,"resolutionNote":""}],
         "offers":[],"deals":[],"signatures":[],"history":[{"action":"listing.submitted","actorName":"Ann","data":{"a":1,"b":[null,true]},"createdAt":"2026-12-01T10:00:00Z"}]\(extra)}
        """)
    }

    @Test func decodesWithNothingOptional() throws {
        let listing = try detail()
        #expect(listing.flags[0].reason == .unknown)
        #expect(listing.promotion == nil && listing.mrr == nil)
        #expect(listing.history.count == 1)
    }

    @Test(arguments: [
        ("pending_review", [.approve, .requestChanges, .remove]), ("removed", [.restore]),
        ("draft", [.remove]), ("published", [.remove]), ("under_offer", [.remove]), ("ended", [.remove]),
        ("sold", []), ("withdrawn", []),
    ] as [(String, [ListingAction])]) func actions(status: String, expected: [ListingAction]) throws {
        #expect(try detail(status).availableActions == expected)
        #expect(try detail(status, canAct: false).availableActions.isEmpty)
    }

    /// The server refuses a listing that changed since, and compares to the nanosecond.
    @Test func approveSendsBackTheExactTime() async throws {
        let api = FakeAPI()
        try await ListingActionsAPI.approve(api.client, detail())
        #expect(api.sent[0].line == "POST /admin/listings/l1/approve")
        #expect(api.sent[0].json == #"{"submittedAt":"2026-12-02T10:00:00.123456789Z"}"#)
    }

    @Test func theOtherActions() async throws {
        let api = FakeAPI()
        let client = api.client
        try await ListingActionsAPI.requestChanges(client, id: "l1", note: "Fix it")
        try await ListingActionsAPI.remove(client, id: "l1", RemoveListing(reason: "Scam", notifySeller: true, force: false, platformFault: true))
        try await ListingActionsAPI.restore(client, id: "l1")
        try await ListingActionsAPI.endPromotion(client, id: "l1")
        try await ListingActionsAPI.showToEveryone(client, id: "l1")
        try await ListingActionsAPI.resolveFlag(client, id: "f1", .actioned)
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            #"POST /admin/listings/l1/request-changes {"note":"Fix it"}"#,
            #"POST /admin/listings/l1/remove {"force":false,"notifySeller":true,"platformFault":true,"reason":"Scam"}"#,
            "POST /admin/listings/l1/restore ", "DELETE /admin/listings/l1/promotion ", "POST /admin/listings/l1/show-to-everyone ",
            #"POST /admin/listing-flags/f1/resolve {"note":"","status":"actioned"}"#,
        ])
    }

    /// The server refuses a field its rule doesn't use.
    @Test func aPromotionSendsOnlyWhatItsRuleUses() async throws {
        let api = FakeAPI()
        let day = try #require(Calendar.current.date(from: DateComponents(year: 2026, month: 12, day: 24, hour: 20)))
        for rule in [PromotionRule.days, .date, .untilSold, .untilRemoved] {
            let input = PromotionInput(rule: rule, days: 30, lastDay: day, note: "n", endsEarlyAccess: false)
            try await ListingActionsAPI.setPromotion(api.client, id: "l1", input)
        }
        #expect(api.sent.allSatisfy { $0.line == "PUT /admin/listings/l1/promotion" })
        #expect(api.sent.map(\.json) == [
            #"{"days":30,"endEarlyAccess":false,"endRule":"days","note":"n"}"#,
            #"{"endEarlyAccess":false,"endRule":"date","endsOn":"2026-12-24","note":"n"}"#,
            #"{"endEarlyAccess":false,"endRule":"until_sold","note":"n"}"#,
            #"{"endEarlyAccess":false,"endRule":"until_removed","note":"n"}"#,
        ])
    }

    @Test func aPromotionsLastDayIsTheDayBeforeItEnds() throws {
        let promotion: ListingPromotion = try decode("""
        {"endRule":"date","endsAt":"2026-12-25T00:00:00Z","note":"","createdByName":"A","createdAt":"2026-12-01T10:00:00Z","endedAt":null,"endReason":"","active":true}
        """)
        #expect(promotion.lastDay == "Dec 24, 2026")
        #expect(promotion.until == "until Dec 24, 2026")
        #expect(promotion.endedWhy == "ended by staff")
    }

    @Test func earlyAccessOnlyWhileLiveAndNotYetPublic() throws {
        func listing(_ status: String, _ publicAt: String) throws -> StaffListingDetail {
            try decode(try String(decoding: JSONSerialization.data(withJSONObject: {
                var object = try JSONSerialization.jsonObject(with: Data(json(status).utf8)) as! [String: Any]
                object["publicAt"] = publicAt
                return object
            }()), as: UTF8.self))
        }
        let now = Date(timeIntervalSince1970: 1_796_000_000) // 2026-11-30
        #expect(try listing("published", "2026-12-25T00:00:00Z").isInEarlyAccess(now: now))
        #expect(try !listing("published", "2026-11-01T00:00:00Z").isInEarlyAccess(now: now))
        #expect(try !listing("draft", "2026-12-25T00:00:00Z").isInEarlyAccess(now: now))
    }

    private func json(_ status: String) -> String {
        """
        {"id":"l1","productId":"p1","name":"App","sellerId":"s1","sellerName":"Ann","status":"\(status)","listingType":"fixed_price",
         "askingPriceCents":100,"currency":"USD","publishedAt":null,"submittedAt":null,"createdAt":"2026-12-01T10:00:00Z","offerCount":0,"openFlags":0,
         "verifications":[],"promotion":null,"tagline":"","description":"","category":"saas","websiteUrl":"","saleReason":"","mrrCents":5,"removedAt":null,
         "removalReason":"","reviewNote":"","sellerCreatedAt":"2026-12-01T10:00:00Z","canAct":true,"flags":[],"offers":[],"deals":[],"signatures":[],"history":[]}
        """
    }
}
