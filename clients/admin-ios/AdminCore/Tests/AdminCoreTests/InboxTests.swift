import AdminCore
import Foundation
import ProductExitKit
import Testing

struct InboxTests {
    private static let queues = #"{"pendingReview":60,"openFlags":1,"openDisputes":1,"openReports":0,"openReviewReports":0,"boostsToReview":0,"boostsNeedRefund":0}"#

    private static func listing(_ id: String, submitted: String) -> String {
        """
        {"id":"\(id)","productId":"p","name":"App \(id)","sellerId":"s","sellerName":"Ann","status":"pending_review","listingType":"auction",
         "askingPriceCents":100,"currency":"USD","publishedAt":null,"submittedAt":"\(submitted)","createdAt":"2026-12-01T10:00:00Z",
         "offerCount":0,"openFlags":1,"verifications":[]}
        """
    }

    private static let dispute = """
        {"id":"d1","dealId":"x","dealReference":"1001","listingId":"l","listingName":"Shiplog","buyer":{"id":"b","displayName":"Bo"},
         "seller":{"id":"s","displayName":"Sam"},"amountCents":500000,"currency":"EUR","dealStatus":"disputed","statusBeforeDispute":null,
         "reason":"Code missing","openedByName":"Bo","status":"open","outcome":null,"resolutionNote":"",
         "createdAt":"2026-12-02T10:00:00Z","resolvedAt":null,"escrowStatus":null}
        """

    private static let empty: [String: String] = [
        "/admin/queues": queues, "/admin/listings": #"{"listings":[],"nextCursor":""}"#, "/admin/disputes": #"{"disputes":[],"nextCursor":""}"#,
        "/admin/message-reports": #"{"reports":[]}"#, "/admin/review-reports": #"{"reviews":[]}"#, "/admin/boosts": #"{"boosts":[]}"#,
        "/admin/service-requests": #"{"items":[]}"#, "/admin/proof-of-funds": #"{"proofs":[]}"#, "/admin/channel-reviews": #"{"reviews":[]}"#, "/admin/referrals": #"{"items":[]}"#,
        "/admin/referral-rewards": #"{"items":[]}"#, "/admin/leads": #"{"items":[]}"#, "/admin/billing/report": #"{"tasks":[]}"#,
    ]

    private func api(_ answers: [String: FakeAPI.Answer] = [:]) -> FakeAPI {
        FakeAPI { sent in answers["\(sent.path)?\(sent.query ?? "")"] ?? answers[sent.path] ?? .ok(Self.empty[sent.path] ?? "?") }
    }

    @Test func mergesOldestFirst() async throws {
        let reward = #"{"items":[{"id":"r","referrerId":"u","referrerName":"Ray","dealNumber":7,"amountCents":2500,"currency":"USD","status":"approved","availableAt":"2026-12-01T00:00:00Z","paidAt":null,"payoutReference":""}]}"#
        let api = api([
            "/admin/listings?status=pending_review": .ok(#"{"listings":[\#(Self.listing("1", submitted: "2026-12-03T10:00:00Z"))],"nextCursor":""}"#),
            "/admin/listings?flagged=true": .ok(#"{"listings":[\#(Self.listing("1", submitted: "2026-12-03T10:00:00Z"))],"nextCursor":""}"#),
            "/admin/disputes": .ok(#"{"disputes":[\#(Self.dispute)],"nextCursor":""}"#),
            "/admin/referral-rewards": .ok(reward),
        ])
        let inbox = try await InboxAPI.load(api.client, role: .admin)
        // A flagged listing has no date of its own flag, so it goes last.
        #expect(inbox.items.map(\.kind) == [.rewardToPay, .dispute, .listingReview, .flaggedListing])
        #expect(Set(inbox.items.map(\.id)).count == 4)
        #expect(inbox.items[1].route == .dispute("d1"))
        #expect(inbox.items[2].route == .listing("1"))
        #expect(inbox.items[0].route == .waiting(.referrals, id: "r"))
        #expect(inbox.failed.isEmpty)
        #expect(inbox.count(.listingReview) == 60) // The server's count, not the page's.
        #expect(inbox.count(.rewardToPay) == 1)
    }

    @Test func asksForWhatIsOpen() async throws {
        let api = api()
        _ = try await InboxAPI.load(api.client, role: .admin)
        #expect(Set(api.sent.map { "\($0.path)?\($0.query ?? "")" }) == [
            "/admin/queues?", "/admin/listings?status=pending_review", "/admin/listings?flagged=true", "/admin/disputes?status=open",
            "/admin/message-reports?status=open", "/admin/review-reports?status=open", "/admin/boosts?tab=to_review",
            "/admin/boosts?tab=needs_refund", "/admin/service-requests?status=requested", "/admin/proof-of-funds?status=pending",
            "/admin/channel-reviews?status=pending",
            "/admin/referrals?", "/admin/referral-rewards?status=approved", "/admin/leads?status=new", "/admin/billing/report?days=30",
        ])
    }

    @Test func supportAsksForNothingAdminOnly() async throws {
        let api = api()
        _ = try await InboxAPI.load(api.client, role: .support)
        let paths = Set(api.sent.map(\.path))
        #expect(paths == ["/admin/queues", "/admin/listings", "/admin/disputes", "/admin/message-reports", "/admin/review-reports", "/admin/boosts", "/admin/service-requests"])
    }

    @Test func oneFailureLeavesTheRest() async throws {
        let api = api([
            "/admin/disputes": .ok(#"{"disputes":[\#(Self.dispute)],"nextCursor":""}"#),
            "/admin/leads": .error(500, "INTERNAL"),
        ])
        let inbox = try await InboxAPI.load(api.client, role: .admin)
        #expect(inbox.items.map(\.kind) == [.dispute])
        #expect(inbox.failed == [.managedLead])
    }

    @Test func everythingFailingIsAFailure() async {
        let api = FakeAPI { _ in .error(500, "INTERNAL", "Down.") }
        await #expect(throws: APIError.self) { try await InboxAPI.load(api.client, role: .admin) }
    }

    /// Queues answer before two-factor is on; admin routes don't.
    @Test func withoutTwoFactorTheRestStillShows() async throws {
        let api = api([
            "/admin/disputes": .ok(#"{"disputes":[\#(Self.dispute)],"nextCursor":""}"#),
            "/admin/leads": .error(403, "MFA_REQUIRED"), "/admin/referrals": .error(403, "MFA_REQUIRED"),
        ])
        let inbox = try await InboxAPI.load(api.client, role: .admin)
        #expect(inbox.needsTwoFactor)
        #expect(inbox.failed.isEmpty)
        #expect(inbox.items.count == 1)
    }

    @Test func onlyOpenTasksWait() async throws {
        func task(_ id: String, _ status: String) -> String {
            #"{"id":"\#(id)","kind":"boost_refund","boostId":"b1","detail":"Refund $20","listingId":null,"listingName":"","sellerId":"s","sellerName":"Sam","sellerEmail":"s@x.test","status":"\#(status)","note":"","createdAt":"2026-12-01T00:00:00Z","completedAt":null}"#
        }
        let api = api(["/admin/billing/report": .ok(#"{"tasks":[\#(task("1", "open")),\#(task("2", "done"))]}"#)])
        let inbox = try await InboxAPI.load(api.client, role: .admin)
        #expect(inbox.items.map(\.id) == ["staffTask-1"])
        #expect(inbox.items[0].route == .boost("b1"))
        #expect(inbox.items[0].title == "Refund in Stripe")
    }

    @Test func channelReviewsWait() async throws {
        let api = api(["/admin/channel-reviews": .ok(#"{"reviews":[\#(ChannelReviewTests.review())]}"#)])
        let inbox = try await InboxAPI.load(api.client, role: .admin)
        #expect(inbox.items.map(\.route) == [.waiting(.channelReviews, id: "r1")])
        #expect(inbox.items[0].title == "Trail Talk")
        #expect(inbox.count(.channelReview) == 1)
    }

    /// The server opens a staff task for a refund and for a new ad, so the same job would show twice.
    @Test func aBoostWaitsOnce() async throws {
        func task(_ id: String, _ kind: String, _ boost: String) -> String {
            #"{"id":"\#(id)","kind":"\#(kind)","boostId":"\#(boost)","detail":"","listingId":null,"listingName":"","sellerId":"s","sellerName":"Sam","sellerEmail":"s@x.test","status":"open","note":"","createdAt":"2026-12-01T00:00:00Z","completedAt":null}"#
        }
        let boost = #"{"id":"b1","listingId":"l","listingName":"App","sellerName":"Sam","packageName":"P","status":"cancelled","pauseReason":"","priceCents":1,"currency":"usd","sellerApprovedAt":null,"staffApprovedAt":null,"startsAt":null,"endsAt":null,"refundCents":100,"refundIssuedCents":0,"refundFlaggedAt":"2026-12-01T00:00:00Z","createdAt":"2026-12-01T00:00:00Z"}"#
        let api = api([
            "/admin/boosts?tab=needs_refund": .ok(#"{"boosts":[\#(boost)]}"#),
            "/admin/billing/report": .ok(#"{"tasks":[\#(task("1", "boost_refund", "b1")),\#(task("2", "boost_refund", "b2")),\#(task("3", "boost_stop", "b1"))]}"#),
        ])
        let inbox = try await InboxAPI.load(api.client, role: .admin)
        #expect(Set(inbox.items.map(\.id)) == ["boostRefund-b1", "staffTask-2", "staffTask-3"])
        #expect(inbox.count(.staffTask) == 2)
    }
}
