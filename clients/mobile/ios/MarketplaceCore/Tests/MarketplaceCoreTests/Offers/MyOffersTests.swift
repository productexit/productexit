import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

// `offers-countered.json` and `offers-accepted.json` are Marcus's `GET /api/v1/me/offers` on a real API with demo data:
// Priya countered his Formwell offer, he countered back, she countered again; then he accepted. He also has an open
// offer on Briefwell. `nda-buyer-countered.json` is Formwell as he saw it after her first counter.

private let now = try! Date("2026-12-21T16:00:00-07:00", strategy: .iso8601)

private func threads(_ name: String) throws -> [OfferThread] {
    try APIJSON.decoder().decode(OfferList.self, from: fixture(name)).offers
}

@MainActor
@Suite struct MyOffersTests {
    @Test func readsTheServersNegotiations() throws {
        let list = try threads("offers-countered")
        let formwell = try #require(list.first)
        #expect(formwell.productName == "Formwell")
        #expect(formwell.status == .pending)
        #expect(formwell.awaiting == .buyer)
        #expect(formwell.history.map(\.amountCents) == [14_000_000, 14_500_000, 14_200_000, 14_300_000])
        #expect(formwell.history.map(\.proposedBy) == [.buyer, .seller, .buyer, .seller])
        let decided = try #require(try threads("offers-accepted").first)
        #expect(decided.status == .accepted)
        #expect(decided.awaiting == .unknown) // "" once decided
        #expect(decided.dealId == "986a1243-a8d0-4854-b0ad-81c0db0d9424")
    }

    @Test func listsNewestFirst() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        var json = try #require(try JSONSerialization.jsonObject(with: fixture("offers-countered")) as? [String: Any])
        json["offers"] = Array(try #require(json["offers"] as? [Any]).reversed())
        server["/api/v1/me/offers"] = HTTPResponse(status: 200, body: try JSONSerialization.data(withJSONObject: json))
        let offers = MyOffers(api: OffersAPI(client: session.client))
        await offers.loadIfNeeded()
        #expect(offers.threads.map(\.productName) == ["Formwell", "Briefwell", "ShipLog", "Mailglide", "Pingboard"])
        #expect(offers.thread(offers.threads[1].threadId)?.productName == "Briefwell")
    }

    @Test func emptyAndFailingSayWhatToDo() async {
        let server = FakeServer()
        let session = await server.signedIn()
        server["/api/v1/me/offers"] = .json(#"{"offers":[]}"#)
        let offers = MyOffers(api: OffersAPI(client: session.client))
        await offers.load()
        #expect(offers.state == .loaded([]))
        server["/api/v1/me/offers"] = .error(500, "INTERNAL", "Something went wrong.")
        let failing = MyOffers(api: OffersAPI(client: session.client))
        await failing.load()
        #expect(failing.state == .failed(message: "Something went wrong."))
        await offers.load() // keeps what it showed
        #expect(offers.reloadError == "Something went wrong.")
        #expect(offers.state == .loaded([]))
    }

    /// What a lost answer on the thread's own screen is checked against.
    @Test func standingComesFromTheThread() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        server["/api/v1/me/offers"] = HTTPResponse(status: 200, body: try fixture("offers-countered"))
        let offers = MyOffers(api: OffersAPI(client: session.client))
        let thread = "40000000-0000-4000-8000-000000000002"
        #expect(await offers.standing(of: thread) == OfferStanding(
            pendingOfferID: "9a0bd01b-80e1-4165-8db0-add6c02564a7", awaiting: .buyer, amountCents: 14_300_000, dealID: nil,
            threadStatus: .pending
        ))
        server["/api/v1/me/offers"] = HTTPResponse(status: 200, body: try fixture("offers-accepted"))
        #expect(await offers.standing(of: thread)
            == OfferStanding(pendingOfferID: nil, dealID: "986a1243-a8d0-4854-b0ad-81c0db0d9424", threadStatus: .accepted))
        // Gone from the list: the source has statuses, so a missing one is unknown, never "nothing pending".
        #expect(await offers.standing(of: "gone") == OfferStanding(pendingOfferID: nil, dealID: nil, threadStatus: .unknown))
        server["/api/v1/me/offers"] = .error(503, "UNAVAILABLE", "Try again soon.")
        #expect(await offers.standing(of: thread) == nil) // never taken for an answer
    }

    /// The check after a lost answer is the newest word: a load that started before it can't put the old list back.
    @Test func anOlderLoadNeverOverwritesTheCheck() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        server["/api/v1/me/offers"] = HTTPResponse(status: 200, body: try fixture("offers-countered"))
        let offers = MyOffers(api: OffersAPI(client: session.client))
        server.holdNextReply(to: "/api/v1/me/offers")
        let older = Task { await offers.load() }
        await server.waitForRequest(to: "/api/v1/me/offers")
        server["/api/v1/me/offers"] = HTTPResponse(status: 200, body: try fixture("offers-accepted"))
        let standing = await offers.standing(of: "40000000-0000-4000-8000-000000000002")
        #expect(standing?.threadStatus == .accepted)
        server.releaseReply(to: "/api/v1/me/offers")
        await older.value
        #expect(offers.threads.first?.status == .accepted)
    }

    @Test func aNegotiationInWords() throws {
        let formwell = try #require(try threads("offers-countered").first)
        let summary = OfferThreadSummary(formwell, now: now, locale: enUS, timeZone: denverTime)
        #expect(summary.title == "Formwell")
        #expect(summary.status == "Seller countered: your move · Dec 21")
        #expect(summary.amount == "$143,000")
        #expect(summary.history.map { $0.line.replacing("\u{202F}", with: " ") } == [
            "You offered $140,000 · Dec 19",
            "The seller offered $145,000 · 14-day inspection · 30 days of support · Today, 10:19 am",
            "You offered $142,000 · Today, 10:19 am",
            "The seller offered $143,000 · Today, 10:19 am",
        ])
        #expect(summary.history[1].message == "“Meet in the middle?”")
        #expect(summary.history[1].termsNote == "Includes the domain.")
        #expect(summary.due == "Your answer is due by Dec 24.")
        let shipLog = try #require(try threads("offers-countered").first { $0.productName == "ShipLog" })
        let accepted = OfferThreadSummary(shipLog, now: now, locale: enUS, timeZone: denverTime)
        #expect(accepted.status == "Accepted · Dec 9")
        #expect(accepted.due == nil)
    }

    @Test func statusLabelsAreTheWebsites() {
        #expect(buyerOfferLabel(status: .pending, awaiting: .seller, paused: false) == "With the seller")
        #expect(buyerOfferLabel(status: .pending, awaiting: .buyer, paused: false) == "Seller countered: your move")
        #expect(buyerOfferLabel(status: .pending, awaiting: .buyer, paused: true) == "Paused: the seller is in exclusive talks")
        #expect(buyerOfferLabel(status: .countered, awaiting: .unknown, paused: false) == "Countered")
        #expect(buyerOfferLabel(status: .expired, awaiting: .unknown, paused: false) == "Expired")
    }

    @Test func theListingPageCarriesTheSellersCounter() throws {
        let listing = try APIJSON.decoder().decode(ListingDetailEnvelope.self, from: fixture("nda-buyer-countered")).listing
        let offer = try #require(listing.viewer?.pendingOffer)
        #expect(offer.awaiting == .buyer)
        #expect(OfferStanding(listing.viewer).pendingOfferID == offer.id)
        let counter = CounterSummary(offer, currency: listing.currency, now: now, locale: enUS, timeZone: denverTime)
        #expect(counter.title == "The seller countered with $145,000")
        #expect(counter.terms == "14-day inspection · 30 days of support")
        #expect(counter.message == "“Meet in the middle?”")
        #expect(counter.termsNote == "Includes the domain.")
        #expect(counter.answerBy == "Answer by Dec 26.")
    }
}

/// Line for line the website's `FeeSummary`, from its own tests' inputs.
@Suite struct FeeSummaryTests {
    private func lines(price: Int64? = 1_000_000, fee: Int? = 500, payer: EscrowFeePayer? = nil) -> [String]? {
        FeeSummary(priceCents: price, currency: "USD", feeBps: fee, escrowFeePayer: payer, locale: enUS)?.lines
    }

    @Test func matchesTheWebsite() {
        #expect(lines() == ["Product Exit success fee: 5% of the price ($500.00), paid by the seller."])
        #expect(lines(price: nil) == ["Product Exit success fee: 5% of the price, paid by the seller."])
        #expect(lines(payer: .buyer)?.last == "Escrow.com fee: paid by the buyer.")
        #expect(lines(payer: .seller)?.last == "Escrow.com fee: paid by the seller.")
        #expect(lines(payer: .split)?.last == "Escrow.com fee: split between buyer and seller.")
        #expect(lines(fee: 0) == ["Product Exit success fee: waived."])
        #expect(lines(fee: nil) == nil)
        #expect(lines(fee: nil, payer: .split) == ["Escrow.com fee: split between buyer and seller."])
        #expect(FeeSummary.termsPath == "/legal/fees")
    }

    /// `Math.round` of a positive amount, and up to two decimals of the rate.
    @Test func roundsAsTheWebsiteDoes() {
        #expect(lines(price: 1_000, fee: 5) == ["Product Exit success fee: 0.05% of the price ($0.01), paid by the seller."]) // 0.5 up
        #expect(lines(price: 333, fee: 250) == ["Product Exit success fee: 2.5% of the price ($0.08), paid by the seller."]) // 8.325
        #expect(lines(price: 14_300_000, fee: 375)?.first == "Product Exit success fee: 3.75% of the price ($5,362.50), paid by the seller.")
        #expect(lines(price: 1_000, fee: 1) == ["Product Exit success fee: 0.01% of the price ($0.00), paid by the seller."])
    }

    /// The website's words, read from its source, so the two can't drift apart.
    @Test func usesTheWebsitesWords() throws {
        let web = try String(contentsOf: repository.appending(path: "clients/web/src/features/deals/fee-summary.tsx"), encoding: .utf8)
        for text in ["Product Exit success fee: waived.", "Product Exit success fee: {formatBps(feeBps)} of the price",
                     ", paid by the seller.", "Escrow.com fee: {escrowFeePayerText(escrowFeePayer)}.", "'paid by the buyer'",
                     "'paid by the seller'", "'split between buyer and seller'", "Math.round((priceCents * feeBps) / 10_000)",
                     "to=\"/legal/fees\""] {
            #expect(web.contains(text), "\(text)")
        }
    }
}

/// What a counter shows and asks for, from `GET /settings`.
@Suite struct FeeTermsTests {
    private func terms(_ json: String) throws -> FeeTerms { try APIJSON.decoder().decode(FeeTerms.self, from: Data(json.utf8)) }

    /// The seller pays the success fee, at a rate that depends on their listing: the platform's own could be wrong.
    @Test func leavesTheSuccessFeeOut() throws {
        let terms = try terms(#"{"successFeeBps":500,"escrowFeePayer":"buyer","minInspectionDays":3}"#)
        #expect(terms.summary(priceCents: 1_000_000, currency: "USD", locale: enUS)?.lines == ["Escrow.com fee: paid by the buyer."])
    }

    @Test func givesTheShortestInspection() throws {
        let three = try terms(#"{"successFeeBps":500,"escrowFeePayer":"buyer","minInspectionDays":3}"#)
        #expect(three.shortestInspection(assetType: "web_app") == 3)
        #expect(three.shortestInspection(assetType: "social_channel") == 14)
        let older = try terms(#"{"successFeeBps":500,"escrowFeePayer":"buyer"}"#) // a server from before the field
        #expect(older.shortestInspection(assetType: nil) == 7)
        #expect(FeeTerms.shortestInspection(nil, assetType: "social_channel") == 14)
    }
}

/// The website's `FirstOfferNudge`: until their first offer, an unfinished buyer profile is pointed out on the form.
@Suite struct FirstOfferNudgeTests {
    private func profile(completeness: Int, offerCount: Int) throws -> BuyerProfile {
        let json = #"{"saved":true,"buyerType":"individual","companyName":"","about":"","budgetMinCents":null,"budgetMaxCents":null,"currency":"USD","categories":[],"businessModels":[],"minMrrCents":null,"maxMrrCents":null,"acquisitionsCount":null,"linkedinUrl":"","websiteUrl":"","updatedAt":"2026-12-01T10:00:00Z","completeness":\#(completeness),"offerCount":\#(offerCount),"proof":{"status":"none","tier":"","rejectionReason":"","expiresAt":null,"pending":false},"openToInvitations":false}"#
        return try APIJSON.decoder().decode(BuyerProfile.self, from: Data(json.utf8))
    }

    @Test func onlyBeforeTheFirstOfferAndWhileUnfinished() throws {
        #expect(firstOfferNudge(try profile(completeness: 40, offerCount: 0))
            == "Your buyer profile is 40% complete. Finish it so sellers know who you are before your first offer.")
        #expect(firstOfferNudge(try profile(completeness: 40, offerCount: 1)) == nil)
        #expect(firstOfferNudge(try profile(completeness: 100, offerCount: 0)) == nil)
    }

    @Test func theWebsitesWords() throws {
        let web = try String(contentsOf: repository.appending(path: "clients/web/src/features/buyers/requirements.tsx"), encoding: .utf8)
        #expect(web.contains("data.offerCount > 0 || data.completeness >= 100"))
        #expect(web.contains("Your buyer profile is {data.completeness}% complete."))
        #expect(web.contains("so sellers know who you are before your first offer."))
    }
}
