import AdminCore
import Foundation
import ProductExitKit
import Testing

struct ModerationTests {
    @Test func messageDecisions() async throws {
        let api = FakeAPI()
        for action in [MessageDecision.dismiss, .removeMessage, .suspendSender(reason: "Scam")] {
            try await MessageReportsAPI.resolve(api.client, id: "m1", action)
        }
        #expect(api.sent.allSatisfy { $0.line == "POST /admin/message-reports/m1/resolve" })
        #expect(api.sent.map(\.json) == [
            #"{"action":"dismiss","reason":""}"#, #"{"action":"remove_message","reason":""}"#, #"{"action":"suspend_sender","reason":"Scam"}"#,
        ])
    }

    @Test func reviewDecisions() async throws {
        let api = FakeAPI()
        try await ReviewReportsAPI.dismiss(api.client, id: "r1")
        try await ReviewReportsAPI.hide(api.client, id: "r1", reason: "Abuse")
        try await ReviewReportsAPI.unhide(api.client, id: "r1")
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            "POST /admin/reviews/r1/dismiss-reports ", #"POST /admin/reviews/r1/hide {"reason":"Abuse"}"#, "POST /admin/reviews/r1/unhide ",
        ])
    }

    /// Verifying names a tier and rejecting a reason, never both.
    @Test func proofDecisions() async throws {
        let api = FakeAPI()
        try await ProofsAPI.verify(api.client, id: "p1", tier: .from250kTo1m)
        try await ProofsAPI.reject(api.client, id: "p1", reason: "Blurred")
        _ = try await ProofsAPI.document(api.client, id: "p1")
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            #"POST /admin/proof-of-funds/p1/review {"decision":"verified","tier":"250k_1m"}"#,
            #"POST /admin/proof-of-funds/p1/review {"decision":"rejected","reason":"Blurred"}"#,
            "GET /admin/proof-of-funds/p1/document ",
        ])
    }

    private static func message(_ id: String) -> String {
        """
        {"messageId":"\(id)","conversationId":"c","listingName":"App","body":"Hi","removed":false,"sentAt":"2026-12-01T10:00:00Z",
         "sender":{"id":"u","displayName":"Sam"},"senderSuspended":false,"status":"open",
         "reports":[{"reporterName":"Bo","reason":"spam","details":"","createdAt":"2026-12-01T10:00:00Z"}],
         "context":[{"id":"\(id)","senderName":"Sam","body":"Hi","sentAt":"2026-12-01T10:00:00Z","reported":true}]}
        """
    }

    /// A report has no address of its own, so it is looked for among the open ones and then the closed.
    @Test func findsAReportOnceItIsClosed() async throws {
        let api = FakeAPI { sent in
            .ok(sent.query == "status=open" ? #"{"reports":[\#(Self.message("1"))]}"# : #"{"reports":[\#(Self.message("2"))]}"#)
        }
        #expect(try await MessageReportsAPI.find(api.client, id: "1").id == "1")
        #expect(api.sent.count == 1)
        #expect(try await MessageReportsAPI.find(api.client, id: "2").id == "2")
        let error = await #expect(throws: APIError.self) { try await MessageReportsAPI.find(api.client, id: "3") }
        #expect(error?.status == 404)
    }

    @Test func proofListDecodes() async throws {
        let api = FakeAPI(always: """
        {"proofs":[{"id":"p","userId":"u","displayName":"Bo","email":"b@x.test","method":"document","status":"pending","tier":"","rejectionReason":"",
          "filename":"bank.pdf","hasDocument":true,"createdAt":"2026-12-01T10:00:00Z","reviewedAt":null,"expiresAt":null}]}
        """)
        let proofs = try await ProofsAPI.list(api.client, status: nil)
        #expect(proofs[0].tier == .none)
        #expect(api.sent[0].query == nil)
        #expect(ProofTier.allCases.map(\.label) == ["Under $50k", "$50k–$250k", "$250k–$1m", "$1m+"])
    }
}
