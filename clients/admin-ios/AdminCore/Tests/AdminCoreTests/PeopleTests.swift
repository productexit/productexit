import AdminCore
import Foundation
import ProductExitKit
import Testing

struct PeopleTests {
    @Test func managedSaleRequests() async throws {
        let api = FakeAPI()
        try await ManagedSalesAPI.setStatus(api.client, id: "l", .contacted)
        try await ManagedSalesAPI.setTerms(api.client, listingID: "x", feeBasisPoints: nil, brokerID: nil)
        try await ManagedSalesAPI.setTerms(api.client, listingID: "x", feeBasisPoints: 350, brokerID: "b")
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            #"POST /admin/leads/l/status {"status":"contacted"}"#,
            #"PUT /admin/listings/x/managed-terms {"brokerId":null,"feeBps":null}"#,
            #"PUT /admin/listings/x/managed-terms {"brokerId":"b","feeBps":350}"#,
        ])
    }

    @Test func aLeadWithoutACurrencySaysSo() throws {
        func lead(_ currency: String) throws -> ManagedLead {
            try decode(#"{"id":"1","listingId":"","productName":"","sellerName":"S","sellerEmail":"s@x.test","askingPriceCents":12345600,"currency":"\#(currency)","message":"","status":"new","createdAt":"2026-12-01T10:00:00Z"}"#)
        }
        #expect(try lead("").askingPrice == "123,456 (currency unknown)")
        #expect(try lead("USD").askingPrice == "$123,456")
        #expect(try lead("").name == "Listing")
    }

    @Test func brokerView() async throws {
        let api = FakeAPI(always: """
        {"listingId":"x","listing":{"productName":"App","category":"saas","stage":"mvp","status":"published","askingPriceCents":100,"currency":"USD","sellerName":"Sam","tagline":""},
         "studio":{"name":"App","tagline":"T","stage":"mvp","mrrCents":null,"revenueVerified":false,"listing":null,"offers":[],
           "readiness":[{"key":"a","done":true,"detail":"","optional":false},{"key":"b","done":false,"detail":"","optional":false},{"key":"c","done":true,"detail":"","optional":true}]},
         "inquiries":[{"conversationId":"c","buyerName":"Bo","lastMessageAt":"2026-12-01T10:00:00Z","messages":[{"senderName":"Bo","body":"Hi","createdAt":"2026-12-01T10:00:00Z"}]}]}
        """)
        let view = try await ManagedSalesAPI.brokerView(api.client, listingID: "x")
        #expect(api.sent[0].line == "GET /admin/managed-listings/x")
        #expect(view.readinessText == "1 of 2 required steps done")
    }

    @Test func dueDiligenceRequests() async throws {
        let api = FakeAPI()
        try await DueDiligenceAPI.assign(api.client, id: "r", assigneeID: "u")
        try await DueDiligenceAPI.deliver(api.client, id: "r", report: try ReportFile(name: "r.pdf", data: Data("%PDF-1.7".utf8)))
        #expect(api.sent[0].line == "POST /admin/service-requests/r/assign")
        #expect(api.sent[0].json == #"{"assigneeId":"u"}"#)
        #expect(api.sent[1].line == "POST /service-requests/r/deliverable")
        let body = String(decoding: api.sent[1].body ?? Data(), as: UTF8.self)
        #expect(body.contains("name=\"file\"; filename=\"r.pdf\"\r\nContent-Type: application/pdf"))
    }

    /// By what it is, not what it's called.
    @Test func aReportIsAPDFOrAPicture() throws {
        _ = try ReportFile(name: "a", data: Data([0x89, 0x50, 0x4E, 0x47, 0x0D]))
        _ = try ReportFile(name: "a", data: Data([0xFF, 0xD8, 0xFF, 0xE0]))
        #expect(throws: APIError.self) { try ReportFile(name: "a.pdf", data: Data("MZ".utf8)) }
        #expect(throws: APIError.self) { try ReportFile(name: "a.pdf", data: Data()) }
    }

    @Test func valuationLeads() async throws {
        let api = FakeAPI(always: """
        {"leads":[{"id":"1","email":"a@x.test","inputs":{"mrrCents":150000},"result":{"lowCents":4500000,"highCents":6000000},"consentMarketing":true,
          "createdAt":"2026-12-01T10:00:00Z","convertedUserId":"u"}],"total":51}
        """)
        let page = try await ValuationLeadsAPI.page(api.client, cursor: nil)
        #expect(api.sent[0].query == "limit=50&offset=0")
        #expect(page.next == "50")
        #expect(page.items[0].estimate == "$45,000–$60,000")
        #expect(try await ValuationLeadsAPI.page(api.client, cursor: "50").next == nil)
    }

    @Test func waitlist() async throws {
        let api = FakeAPI(always: #"{"enabled":true,"count":3}"#)
        #expect(try await WaitlistAPI.status(api.client).count == 3)
        try await WaitlistAPI.setEnabled(api.client, false)
        _ = try await WaitlistAPI.csv(api.client)
        #expect(api.sent.map { "\($0.line) \($0.json)" } == ["GET /admin/waitlist ", #"PUT /admin/waitlist {"enabled":false}"#, "GET /admin/waitlist/export.csv "])
    }

    @Test func referralRequests() async throws {
        let api = FakeAPI()
        try await ReferralsAPI.clear(api.client, id: "r")
        try await ReferralsAPI.void(api.client, id: "r")
        try await ReferralsAPI.pay(api.client, rewardID: "w", reference: "PP-1")
        _ = try await ReferralsAPI.taxForm(api.client, referrerID: "u")
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            "POST /admin/referrals/r/clear ", "POST /admin/referrals/r/void ", #"POST /admin/referral-rewards/w/pay {"reference":"PP-1"}"#,
            "GET /admin/referrers/u/tax-form ",
        ])
    }

    @Test func flagsItDoesNotKnowShowAsWritten() throws {
        let referral: FlaggedReferral = try decode("""
        {"id":"1","referrerId":"a","referredUserId":"b","status":"flagged","flags":["same_ip_24h","new_flag"],"createdAt":"2026-12-01T10:00:00Z",
         "referrerName":"A","referredName":"B","referredEmail":"b@x.test"}
        """)
        #expect(referral.reasons == ["Same network as the referrer, within a day", "new_flag"])
    }

    @Test func staffPickerFindsOnlyStaff() async throws {
        @Sendable func users(_ name: String) -> String {
            #"{"users":[{"id":"\#(name)","email":"a@x.test","displayName":"\#(name)","platformRole":"admin","kycStatus":"verified","suspendedAt":null,"suspensionReason":"","createdAt":"2026-12-01T10:00:00Z"}],"total":1}"#
        }
        let api = FakeAPI { .ok(users($0.query!.contains("role=admin") ? "Zed" : "Amy")) }
        #expect(try await StaffUsersAPI.staff(api.client).map(\.displayName) == ["Amy", "Zed"])
        #expect(Set(api.sent.map(\.query)) == ["limit=50&offset=0&role=admin&status=active", "limit=50&offset=0&role=support&status=active"])
    }
}
