import AdminCore
import Foundation
import ProductExitKit
import Testing

struct DisputeTests {
    static func json(funded: Bool = false, dealStatus: String = "disputed", activity: String = "[]", status: String = "open") -> String {
        """
        {"id":"d1","dealId":"x","dealReference":"1001","listingId":"l","listingName":"Shiplog","buyer":{"id":"b","displayName":"Bo"},
         "seller":{"id":"s","displayName":"Sam"},"amountCents":500000,"currency":"USD","dealStatus":"\(dealStatus)","statusBeforeDispute":"inspection",
         "reason":"Code missing","openedByName":"Bo","status":"\(status)","outcome":null,"resolutionNote":"","createdAt":"2026-12-02T10:00:00Z",
         "resolvedAt":null,"escrowStatus":null,"canResolve":true,"funded":\(funded),
         "deal":{"id":"x","status":"\(dealStatus)","currency":"USD","supportDays":30,"escrow":null,"agreements":[{"kind":"ip_assignment","buyerSignedAt":null,"sellerSignedAt":"2026-12-01T10:00:00Z"}],
           "items":[{"id":"i","title":"Domain","sentAt":"2026-12-01T10:00:00Z","confirmedAt":null}],"activity":\(activity)},
         "notes":[{"id":4,"authorName":"Pri","body":"Looking","visibility":"internal","createdAt":"2026-12-02T10:00:00Z"}],
         "buyerCheck":{"id":"b","displayName":"Bo","kycStatus":"verified","backgroundCheckStatus":"none"},
         "sellerCheck":{"id":"s","displayName":"Sam","kycStatus":"unverified","backgroundCheckStatus":"clear"},
         "documents":[{"id":"doc","title":"IP assignment","role":"buyer","status":"ready","signedAt":"2026-12-01T10:00:00Z","filename":"ip.pdf"}]}
        """
    }

    @Test func decodesWithoutEscrow() throws {
        let dispute: DisputeDetail = try decode(Self.json())
        #expect(dispute.deal.escrow == nil)
        #expect(dispute.summary.listingName == "Shiplog")
        #expect(dispute.notes[0].visibility == .internal)
        #expect(dispute.deal.agreements[0].label(supportDays: 30) == "IP assignment")
    }

    @Test func aFundedDealCannotBeCancelled() throws {
        let options = ResolveOptions(try decode(Self.json(funded: true)))
        #expect(options.allowed == [.resume, .referToEscrow])
        #expect(options.initial == .referToEscrow)
        #expect(!options.dealHasEnded)
    }

    @Test func anUnfundedDealHasNothingToRefer() throws {
        let options = ResolveOptions(try decode(Self.json()))
        #expect(options.allowed == [.resume, .cancel])
        #expect(options.initial == .resume)
    }

    @Test(arguments: ["completed", "refunded", "cancelled"]) func anEndedDealOnlyClosesTheDispute(status: String) throws {
        #expect(ResolveOptions(try decode(Self.json(dealStatus: status))).dealHasEnded)
    }

    @Test func overdueAfterTwoDays() throws {
        let dispute: DisputeDetail = try decode(Self.json())
        #expect(dispute.summary.isOverdue(now: dispute.summary.createdAt.addingTimeInterval(48 * 3600)))
        #expect(!dispute.summary.isOverdue(now: dispute.summary.createdAt.addingTimeInterval(47 * 3600)))
        let resolved: DisputeDetail = try decode(Self.json(status: "resolved"))
        #expect(!resolved.summary.isOverdue(now: .distantFuture))
    }

    @Test func requests() async throws {
        let api = FakeAPI()
        let client = api.client
        try await DisputesAPI.addNote(client, id: "d1", body: "Hi", visibility: .parties)
        try await DisputesAPI.resolve(client, id: "d1", outcome: .referToEscrow, note: "Wait")
        _ = try await DisputesAPI.document(client, disputeID: "d1", documentID: "doc", party: "seller")
        #expect(api.sent.map { "\($0.line) \($0.query ?? "")\($0.json)" } == [
            #"POST /admin/disputes/d1/notes {"body":"Hi","visibility":"parties"}"#,
            #"POST /admin/disputes/d1/resolve {"note":"Wait","outcome":"refer_to_escrow"}"#,
            "GET /admin/disputes/d1/documents/doc party=seller",
        ])
    }
}

struct DealActivityTests {
    private func text(_ kind: String, _ data: String = "{}", actor: String = "\"Ann\"", body: String = "", type: String = "event") throws -> String {
        let activity: DealActivity = try decode(#"{"id":"1","type":"\#(type)","kind":"\#(kind)","actorName":\#(actor),"body":"\#(body)","data":\#(data),"createdAt":"2026-12-01T10:00:00Z"}"#)
        return activity.text(currency: "USD", supportDays: 30)
    }

    @Test(arguments: [
        ("deal_opened", #"{"amountCents":250000}"#, "Offer of $2,500 accepted by Ann."),
        ("deal_opened", "{}", "Offer accepted by Ann."),
        ("auction_won", #"{"amountCents":250000}"#, "Auction won by Ann with a bid of $2,500."),
        ("agreement_signed", #"{"agreement":"transition_services"}"#, "Ann signed the Transition services (30 days)."),
        ("agreement_signed", #"{"agreement":"new"}"#, "Ann signed an agreement."),
        ("agreements_complete", "{}", "All agreements are signed by both parties. Escrow funding is next."),
        ("funded", #"{"amountCents":100}"#, "$1 received into escrow."),
        ("item_sent", #"{"title":"Domain"}"#, "Ann sent Domain."),
        ("item_unsent", "{}", "Ann retracted an item."),
        ("item_confirmed", #"{"title":"Domain"}"#, "Domain transfer confirmed by Ann."),
        ("item_unconfirmed", #"{"title":"Domain"}"#, "Ann reopened Domain."),
        ("repo_transfer_verified", #"{"title":"Repo"}"#, "Repo transfer verified through GitHub for Ann."),
        ("inspection_started", #"{"days":14}"#, "Every asset is confirmed. The 14-day inspection window has started."),
        ("inspection_started", "{}", "Every asset is confirmed. The inspection window has started."),
        ("issue_raised", "{}", "Ann raised an issue. The deal is paused until Product Exit support resolves it."),
        ("escrow_started", "{}", "Ann opened the escrow transaction on Escrow.com."),
        ("escrow_cancelled", "{}", "The Escrow.com transaction was cancelled before it was paid."),
        ("escrow_released", #"{"amountCents":100}"#, "Escrow.com released $1 to the seller. The deal is complete."),
        ("escrow_refunded", "{}", "Escrow.com refunded the buyer."),
        ("dispute_resolved", #"{"outcome":"cancel","note":"Agreed"}"#, "Product Exit support cancelled the deal: Agreed."),
        ("dispute_resolved", #"{"outcome":"resume","dealEnded":"completed"}"#, "Product Exit support closed the issue, because the deal had already ended."),
        ("loi_edited", "{}", "Ann updated the letter of intent."),
        ("loi_signed", "{}", "Ann signed the letter of intent."),
        ("loi_executed", "{}", "Both parties signed the letter of intent. Due diligence has started."),
        ("exclusivity_proposed", "{}", "Ann proposed extending exclusivity."),
        ("exclusivity_extended", "{}", "Both parties extended exclusivity."),
        ("exclusivity_reminder", "{}", "Exclusivity is ending. Both parties were reminded."),
        ("proceed_requested", "{}", "The buyer asked to proceed to the purchase agreement."),
        ("proceed_confirmed", "{}", "The seller confirmed. The purchase agreements are ready."),
        ("deal_walked_away", "{}", "Ann ended the deal."),
        ("cancelled_by_staff", #"{"reason":"Scam"}"#, "Product Exit support removed the listing and cancelled the deal: Scam."),
        ("agreements_reissued", "{}", "Some signatures were made before the agreement had any text, so they were removed. Please sign again."),
        ("agreements_updated", "{}", "Product Exit updated the wording of agreements nobody had signed. Read them again before you sign."),
        ("agreement_field_set", #"{"label":"Governing law"}"#, "Ann filled in governing law."),
        ("agreement_field_set", #"{"label":"Governing law","cleared":true}"#, "Ann cleared governing law."),
        ("something_new", "{}", "Something new."),
    ]) func sentences(kind: String, data: String, expected: String) throws {
        #expect(try text(kind, data) == expected)
    }

    @Test func messagesAreTheirOwnWords() throws {
        #expect(try text("message", body: "hello there", type: "message") == "hello there")
        #expect(try text("support", body: "we are looking") == "we are looking")
        #expect(try text("loi_signed", actor: "null") == "Someone signed the letter of intent.")
    }
}
