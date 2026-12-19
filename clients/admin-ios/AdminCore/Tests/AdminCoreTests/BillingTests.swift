import AdminCore
import Foundation
import ProductExitKit
import Testing

struct BillingTests {
    private func product(_ metadata: String, kind: String = "one_time", interval: String = "", currency: String = "usd") throws -> BillingProduct {
        try decode(#"{"key":"k","name":"N","description":"D","kind":"\#(kind)","amountCents":1999,"currency":"\#(currency)","interval":"\#(interval)","active":true,"synced":true,"metadata":\#(metadata)}"#)
    }

    private func saved(_ draft: ProductDraft) async throws -> String {
        let api = FakeAPI()
        try await CatalogAPI.save(api.client, key: "k", draft)
        #expect(api.sent[0].line == "PUT /admin/billing/products/k")
        return api.sent[0].json
    }

    /// The form shows only some of a product's settings. The rest must come back as they were.
    @Test func editingKeepsSettingsTheFormDoesNotShow() async throws {
        var draft = ProductDraft(editing: try product(#"{"subject":"listing","grants":"boost","duration_days":14,"media_budget_cents":20000,"min_reach":5000,"nested":{"a":[1,2.5,null]}}"#))
        #expect(draft.days == "14")
        #expect(draft.amount == "19.99")
        draft.name = "New"
        #expect(try await saved(draft) == #"{"active":true,"amountCents":1999,"currency":"usd","description":"D","interval":"","kind":"one_time","metadata":{"duration_days":14,"grants":"boost","media_budget_cents":20000,"min_reach":5000,"nested":{"a":[1,2.5,null]},"subject":"listing"},"name":"New"}"#)
    }

    @Test func proOnlyForAPersonsSubscription() async throws {
        var draft = ProductDraft(editing: try product(#"{"subject":"user","seats":3}"#, kind: "subscription", interval: "year"))
        #expect(draft.canBePro && !draft.isPro)
        draft.isPro = true
        #expect(try await saved(draft).contains(#""metadata":{"grants":"buyer_pro","seats":3,"subject":"user"}"#))
        draft.subject = .listing
        #expect(try await saved(draft).contains(#""metadata":{"seats":3,"subject":"listing"}"#))
    }

    @Test func turningProOffRemovesOnlyPro() async throws {
        var pro = ProductDraft(editing: try product(#"{"subject":"user","grants":"buyer_pro"}"#, kind: "subscription", interval: "month"))
        #expect(pro.isPro)
        pro.isPro = false
        #expect(try await saved(pro).contains(#""metadata":{"subject":"user"}"#))
        let seat = ProductDraft(editing: try product(#"{"subject":"user","grants":"buyer_pro_seat"}"#, kind: "subscription", interval: "month"))
        #expect(try await saved(seat).contains(#""grants":"buyer_pro_seat""#))
    }

    @Test func blankDaysMeanNoEnd() async throws {
        var draft = ProductDraft(editing: try product(#"{"subject":"user","duration_days":7}"#))
        draft.days = ""
        #expect(try await saved(draft).contains(#""metadata":{"subject":"user"}"#))
    }

    @Test func whatCanBeSaved() throws {
        var draft = ProductDraft()
        #expect(!draft.isValid)
        draft.key = "featured_7d"
        draft.name = "Featured"
        draft.amount = "29"
        #expect(draft.isValid)
        for bad in ["2,5", "", "-1"] { draft.amount = bad; #expect(!draft.isValid) }
        draft.amount = "29"
        draft.days = "1.5"
        #expect(!draft.isValid)
        draft.days = ""
        draft.currency = "us"
        #expect(!draft.isValid)
        draft.currency = "jpy"
        draft.amount = "29.5"
        #expect(!draft.isValid)
    }

    @Test func entitlementRequests() async throws {
        let api = FakeAPI { .ok($0.method == "GET" ? #"{"entitlements":[]}"# : "{}") }
        _ = try await EntitlementsAPI.list(api.client, userID: "u")
        try await EntitlementsAPI.grant(api.client, userID: "u", product: product(#"{"subject":"user"}"#), listingProductID: nil)
        try await EntitlementsAPI.grant(api.client, userID: "u", product: product(#"{"subject":"listing"}"#), listingProductID: "p")
        try await EntitlementsAPI.revoke(api.client, id: "e")
        #expect(api.sent.map { "\($0.line) \($0.query ?? "")\($0.json)" } == [
            "GET /admin/billing/entitlements userId=u",
            #"POST /admin/billing/entitlements {"productKey":"k","subjectType":"user","userId":"u"}"#,
            #"POST /admin/billing/entitlements {"productKey":"k","subjectId":"p","subjectType":"listing","userId":"u"}"#,
            "POST /admin/billing/entitlements/e/revoke ",
        ])
    }

    @Test func entitlementStates() throws {
        func state(starts: String = "2026-01-01T00:00:00Z", revoked: String = "null", active: Bool = false) throws -> Entitlement {
            try decode(#"{"id":"e","userId":"u","productKey":"k","productName":"N","subjectType":"user","subjectId":"u","startsAt":"\#(starts)","endsAt":null,"source":"admin","revokedAt":\#(revoked),"active":\#(active),"graceUntil":null}"#)
        }
        let now = Date(timeIntervalSince1970: 1_790_000_000) // September 2026
        #expect(try state(active: true).state(now: now) == .active)
        #expect(try state(revoked: #""2026-02-01T00:00:00Z""#).state(now: now) == .revoked)
        #expect(try state(starts: "2027-01-01T00:00:00Z").state(now: now) == .scheduled)
        #expect(try state().state(now: now) == .ended)
        #expect(Entitlement.State.scheduled.canRevoke && Entitlement.State.active.canRevoke && !Entitlement.State.ended.canRevoke)
    }

    @Test func reportDecodes() async throws {
        let api = FakeAPI(always: """
        {"products":[{"productKey":"k","productName":"N","currency":"usd","payments":2,"grossCents":59800,"refundedCents":0,"netCents":59800,"last30DaysCents":0,"activeGrants":0}],
         "refundsDue":[{"listingId":"l","listingName":"App","plan":"plus","amountCents":9900,"currency":"usd","paymentIntent":"pi_1","dueSince":"2026-12-01T10:00:00Z"}],"tasks":[],
         "boosts":{"periodDays":30,"byStatus":{"running":2,"cancelled":0},"sold":2,"currency":"usd","grossCents":100,"feeRevenueCents":50,"mediaBudgetCents":50,"mediaSpendCents":10,
           "refundsFlagged":0,"refundFlaggedCents":0,"refundsIssued":0,"refundIssuedCents":0,"clicks":5,"paidViews":4,"costPerClickCents":null,"costPerPaidViewCents":3,"repeatSellers":1,"sellers":2,"againYes":0,"againNo":0}}
        """)
        let report = try await BillingReportAPI.load(api.client, boostDays: 90)
        #expect(api.sent[0].query == "days=90")
        #expect(report.products[0].net == Money(cents: 59800, currency: "USD"))
        #expect(report.boosts.statuses.map(\.0) == [.running])
        #expect(report.boosts.rows.first { $0.0 == "Cost per click" }?.1 == "None yet")
        #expect(report.boosts.rows.first { $0.0 == "Would boost again" }?.1 == "No answers yet")
    }

    @Test func kpis() async throws {
        let api = FakeAPI(always: """
        {"window":"7d","since":"2026-12-01T00:00:00Z","generatedAt":"2026-12-08T00:00:00Z","users":{"signups":1,"total":3,"verified":2},"listingsByStatus":[{"status":"under_offer","count":1}],
         "dealsByStatus":[],"gmv":[{"currency":"USD","count":1,"amountCents":100},{"currency":"EUR","count":1,"amountCents":100}],"escrowSecured":[],"billingRevenue":[],"successFees":[],
         "outbox":{"failed":0,"pending":1,"oldestPendingSeconds":7300},"queues":{"pendingReview":0,"openFlags":0,"openDisputes":0,"openReports":0,"openReviewReports":0}}
        """)
        let kpis = try await KPIsAPI.load(api.client, window: .week)
        #expect(api.sent[0].query == "window=7d")
        #expect(kpis.verifiedShare == "67%")
        #expect(kpis.gmv.map { $0.amount.currency } == ["USD", "EUR"]) // Never added together.
        #expect(kpis.outbox.oldest == "2 h")
    }
}
