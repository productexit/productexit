import AdminCore
import Foundation
import ProductExitKit
import Testing

struct ChannelReviewTests {
    static func review(status: String = "pending", url: String = "https://www.youtube.com/@trailtalk", others: Int = 0) -> String {
        """
        {"id":"r1","status":"\(status)","monthlyRevenueCents":120000,"periodFrom":"2026-09-01","periodTo":"2026-11-30","submittedAt":"2026-12-02T10:00:00Z",
         "decidedAt":null,"reason":"","files":[{"id":"f1","fileName":"adsense.csv","contentType":"text/csv","sizeBytes":2048}],
         "productId":"p","productName":"Trail Talk","channelUrl":"\(url)","currency":"EUR","sellerId":"s","sellerName":"Sam","sellerEmail":"s@x.test","otherProducts":\(others)}
        """
    }

    @Test func decodes() async throws {
        let api = FakeAPI(always: #"{"reviews":[\#(Self.review())]}"#)
        let review = try #require(try await ChannelReviewsAPI.list(api.client, status: .declined).first)
        #expect(api.sent[0].query == "status=declined")
        #expect(review.claimedRevenue == Money(cents: 120_000, currency: "EUR"))
        #expect(review.period == "Sep 1, 2026 to Nov 30, 2026")
        #expect(review.files.map(\.fileName) == ["adsense.csv"])
        #expect(try decode(Self.review(status: "new_one"), as: ChannelReview.self).status == .unknown)
    }

    /// Only a decline carries a reason.
    @Test func requests() async throws {
        let api = FakeAPI()
        _ = try await ChannelReviewsAPI.file(api.client, reviewID: "r1", fileID: "f1")
        try await ChannelReviewsAPI.approve(api.client, id: "r1")
        try await ChannelReviewsAPI.decline(api.client, id: "r1", reason: "Wrong month")
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            "GET /admin/channel-reviews/r1/files/f1 ", #"POST /admin/channel-reviews/r1/decision {"decision":"approve"}"#,
            #"POST /admin/channel-reviews/r1/decision {"decision":"decline","reason":"Wrong month"}"#,
        ])
    }

    @Test func warnsWhenOthersClaimTheChannel() throws {
        func claims(_ others: Int) throws -> String? { try decode(Self.review(others: others), as: ChannelReview.self).otherClaims }
        #expect(try claims(0) == nil)
        #expect(try claims(1)?.hasPrefix("1 other product claims") == true)
        #expect(try claims(2)?.hasPrefix("2 other products claim") == true)
    }

    @Test func linksOnlyToYouTube() throws {
        func link(_ url: String) throws -> URL? { try decode(Self.review(url: url), as: ChannelReview.self).channelLink }
        for good in ["https://www.youtube.com/@a", "https://youtube.com/channel/UC1"] { #expect(try link(good)?.absoluteString == good) }
        for bad in ["http://youtube.com/@a", "https://notyoutube.com/@a", "https://youtube.com.evil.test/@a", "javascript:alert(1)", ""] { #expect(try link(bad) == nil) }
    }

    @Test func approvalIsNeverCalledVerified() {
        #expect(ChannelReviewStatus.approved.label == "Reviewed by staff")
    }

    /// Somebody else decided it, or the seller withdrew it.
    @MainActor @Test func alreadyDecidedReloads() async {
        let api = FakeAPI { _ in .error(409, "CONFLICT", "This review was already decided.") }
        let runner = ActionRunner()
        var reloads = 0
        let done = await runner.run(reload: { reloads += 1 }) { try await ChannelReviewsAPI.approve(api.client, id: "r1") }
        #expect(!done && reloads == 1)
        #expect(runner.error == "This review was already decided.")
        #expect(api.sent.count == 1)
    }
}
