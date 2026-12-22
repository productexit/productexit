import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

@MainActor
@Suite struct OfferFormTests {
    private func form(
        _ server: FakeServer, kind: OfferForm.Kind = .offer, changes: Changes = Changes(),
        _ change: (inout [String: Any]) -> Void = { _ in }
    ) async throws -> OfferForm {
        let session = await server.signedIn()
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: nil); change(&$0) }
        let listing = try await ListingDetailAPI(client: session.client).load(idOrPath: briefwellID, currency: nil, counted: false)
        let api = OffersAPI(client: session.client)
        return OfferForm(
            listing: listing, kind: kind, locale: enUS, send: { try await api.make(listingID: listing.id, $0) },
            recheck: server.recheck(session.client), changed: changes.record
        )
    }

    @Test func buyAtAskingPriceOffersTheAskingAmount() async throws {
        let server = FakeServer()
        server[briefwellOffers] = offerRefJSON("o1", 13_200_000)
        let form = try await form(server, kind: .askingPrice)
        form.amountText = "1" // not shown, and not what is sent
        form.acknowledged = true
        #expect(form.title == "Buy at asking price")
        #expect(form.sendTitle == "Offer $132,000")
        #expect(form.amountCents == 13_200_000)
        #expect(await form.submit())
        let body = try #require(server.bodies(to: briefwellOffers).first)
        #expect(body["amountCents"] as? Int == 13_200_000)
        #expect(body["currency"] as? String == "USD")
    }

    /// The website asks for the box and sends nothing about it: the request carries only documented fields.
    @Test func sendsWhatTheWebsiteSends() async throws {
        let server = FakeServer()
        server[briefwellOffers] = offerRefJSON("o1", 12_000_000)
        let form = try await form(server)
        #expect(form.amountText == "132,000") // starts at the asking price
        form.amountText = "120,000"
        form.message = "  Keen to close this month.  "
        #expect(await form.submit() == false)
        #expect(form.problems == [.acknowledgement: "Tick this to send your offer."])
        #expect(server.requests(to: briefwellOffers).isEmpty)
        form.acknowledged = true
        #expect(await form.submit())
        let body = try #require(server.bodies(to: briefwellOffers).first)
        #expect(Set(body.keys) == ["amountCents", "message", "currency"])
        #expect(body["amountCents"] as? Int == 12_000_000)
        #expect(body["message"] as? String == "Keen to close this month.")
        #expect(form.status == .sent)
    }

    @Test func theAcknowledgementIsTheWebsites() throws {
        let web = try String(contentsOf: repository.appending(path: "clients/web/src/features/legal/acknowledge.tsx"), encoding: .utf8)
        let said = "I understand the figures are provided by the seller and I'll do my own due diligence. I agree to the{' '}"
        #expect(web.contains(said))
        #expect(web.contains(#"name="acknowledged" type="checkbox" required"#))
        #expect(OfferForm.acknowledgement == said.replacing("{' '}", with: " ") + "Terms.")
        // The website's offer request names no acknowledgement either.
        let page = try String(contentsOf: repository.appending(path: "clients/web/src/pages/listing-page.tsx"), encoding: .utf8)
        let mutate = try #require(page.range(of: "makeOffer.mutate(")).upperBound
        let request = page[mutate...].prefix(400)
        #expect(!request.contains("acknowledged"))
    }

    @Test func aShareSaleIsNamedOnlyWhenChosen() async throws {
        let server = FakeServer()
        server[briefwellOffers] = offerRefJSON("o1", 13_200_000)
        let both = try await form(server) { $0["saleTypesAccepted"] = ["asset", "share"] }
        #expect(both.saleTypes == [.asset, .share])
        #expect(both.saleType == .asset)
        both.acknowledged = true
        #expect(await both.submit())
        #expect(server.bodies(to: briefwellOffers)[0]["saleType"] == nil)

        let chosen = try await form(server) { $0["saleTypesAccepted"] = ["asset", "share"] }
        chosen.saleType = .share
        chosen.acknowledged = true
        #expect(await chosen.submit())
        #expect(server.bodies(to: briefwellOffers)[1]["saleType"] as? String == "share")

        let only = try await form(server) { $0["saleTypesAccepted"] = ["share"] }
        #expect(only.saleTypes.isEmpty) // nothing to choose
        only.acknowledged = true
        #expect(await only.submit())
        #expect(server.bodies(to: briefwellOffers)[2]["saleType"] as? String == "share")

        let asset = try await form(server)
        #expect(asset.saleTypes.isEmpty)
    }

    @Test func checksTheFieldsBeforeSending() async throws {
        let server = FakeServer()
        let form = try await form(server)
        form.acknowledged = true
        form.amountText = ""
        #expect(await form.submit() == false)
        #expect(form.problems[.amount] == "Enter an amount in USD.")
        form.amountText = "0.99"
        #expect(await form.submit() == false)
        #expect(form.problems[.amount] == "Offer at least $1.")
        form.amountText = "1,000"
        form.message = String(repeating: "é", count: OfferForm.maxMessage + 1)
        #expect(await form.submit() == false)
        #expect(form.problems == [.message: "Use at most 2,000 characters."])
        #expect(server.requests(to: briefwellOffers).isEmpty)
        form.message = "a"
        #expect(form.problems.isEmpty) // typing clears it
    }

    @Test func aSecondTapWhileSendingSendsNothing() async throws {
        let server = FakeServer()
        server[briefwellOffers] = offerRefJSON("o1", 13_200_000)
        let form = try await form(server)
        form.acknowledged = true
        server.hold(briefwellOffers)
        let first = Task { await form.submit() }
        await server.waitForRequest(to: briefwellOffers)
        #expect(form.status == .sending)
        #expect(await form.submit() == false)
        server.release(briefwellOffers)
        #expect(await first.value)
        #expect(await form.submit()) // already sent: says so, sends nothing
        #expect(server.requests(to: briefwellOffers).count == 1)
    }

    /// A lost answer: the listing is read again, and only an offer that didn't arrive can be sent again.
    @Test func aLostAnswerReadsTheListingAgain() async throws {
        let server = FakeServer()
        let changes = Changes()
        let form = try await form(server, changes: changes)
        form.acknowledged = true
        server.answer("POST \(briefwellOffers)", with: .error(502, "UNKNOWN", "Bad gateway"))

        // It arrived.
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: pendingOffer("o1", 13_200_000, awaiting: "seller")) }
        #expect(await form.submit())
        #expect(form.status == .sent)
        #expect(changes.count == 0) // the check was the page's own re-read
        #expect(server.requests(to: briefwellOffers).count == 1)
    }

    @Test func aLostAnswerForAnOfferThatNeverArrivedCanBeSentAgain() async throws {
        let server = FakeServer()
        let form = try await form(server)
        form.acknowledged = true
        server.answer("POST \(briefwellOffers)", with: .error(500, "INTERNAL", "Something went wrong."))
        #expect(await form.submit() == false)
        #expect(form.status == .editing)
        #expect(form.notice == "Your offer didn't reach the seller. You can send it again.")
        #expect(server.requests(to: briefwellPath).count == 2) // the form's load, then the check
        server.answer("POST \(briefwellOffers)", with: offerRefJSON("o1", 13_200_000))
        #expect(await form.submit())
        #expect(server.requests(to: briefwellOffers).count == 2)
    }

    @Test func whenNobodyCanTellNothingIsSentUntilChecked() async throws {
        let server = FakeServer()
        let form = try await form(server)
        form.acknowledged = true
        server.answer("POST \(briefwellOffers)", with: .error(503, "UNAVAILABLE", "Try again soon."))
        server[briefwellPath] = .error(503, "UNAVAILABLE", "Try again soon.")
        #expect(await form.submit() == false)
        #expect(form.status == .unconfirmed)
        #expect(form.notice == "We couldn't tell whether your offer reached the seller. Check again before sending another.")
        #expect(await form.submit() == false)
        #expect(server.requests(to: briefwellOffers).count == 1)
        #expect(form.hasEntries == false) // nothing typed beyond the start
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: pendingOffer("o1", 13_200_000, awaiting: "seller")) }
        await form.checkAgain()
        #expect(form.status == .sent)
        #expect(server.requests(to: briefwellOffers).count == 1)
    }

    /// An answer that is a plain refusal was never an offer: nothing to check.
    @Test func eachRefusalLandsOnItsField() async throws {
        let cases: [(Int, String, String, OfferField, String)] = [
            (400, "VALIDATION_FAILED", "Offer must be between $1 and $100,000,000.", .amount, "Offer must be between $1 and $100,000,000."),
            (400, "VALIDATION_FAILED", "Message must be at most 2000 characters.", .message, "Message must be at most 2000 characters."),
            (400, "OBJECTIONABLE_CONTENT", "Remove the offensive language and try again.", .message, "Remove the offensive language and try again."),
            (422, "CURRENCY_MISMATCH", "Offers and bids are in the listing's currency, USD.", .amount, "Offers and bids are in the listing's currency, USD."),
            (409, "CONFLICT", "This seller doesn't accept a share sale.", .saleType, "This seller doesn't accept a share sale."),
            (400, "VALIDATION_FAILED", "Choose an asset sale or a share sale.", .saleType, "Choose an asset sale or a share sale."),
            (403, "USER_BLOCKED", "You can't contact this person.", .form, "You can't contact this person."),
            (403, "SANCTIONS_CHECK_FAILED", "We can't take part in this.", .form, "We can't take part in this."),
            (403, "MEMBERSHIP_REQUIRED", "Upgrade to Pro.", .form, "This needs a Pro membership."),
            (403, "EMAIL_NOT_VERIFIED", "Confirm your email address first.", .form, "Confirm your email address first."),
            (409, "CONFLICT", "This listing isn't accepting offers right now.", .form, "This listing isn't accepting offers right now."),
        ]
        for (status, code, message, field, shown) in cases {
            let server = FakeServer()
            let changes = Changes()
            let form = try await form(server, changes: changes)
            form.acknowledged = true
            server.answer("POST \(briefwellOffers)", with: .error(status, code, message))
            #expect(await form.submit() == false)
            #expect(form.problems == [field: shown], "\(code)")
            #expect(form.status == .editing)
            #expect(server.requests(to: briefwellPath).count == 1, "a refusal is never checked as a lost answer")
            // Anything but a field's mistake may mean the listing changed: the page reads it again.
            #expect(changes.count == (code == "VALIDATION_FAILED" ? 0 : 1), "\(code)")
        }
    }

    /// What's missing opens from the form, with the server's words (`RequirementsFailure`).
    @Test func missingRequirementsSayWhatWouldFixThem() async throws {
        let server = FakeServer()
        let form = try await form(server)
        form.acknowledged = true
        server.answer("POST \(briefwellOffers)", with: .json(
            #"{"error":{"code":"BUYER_REQUIREMENTS_NOT_MET","message":"This seller asks buyers to verify their identity and show proof of funds.","missing":["identity","proof_of_funds"]}}"#,
            status: 403
        ))
        #expect(await form.submit() == false)
        #expect(form.requirements?.message == "This seller asks buyers to verify their identity and show proof of funds.")
        #expect(form.requirements?.actions == [.verifyIdentity, .addProofOfFunds])
        #expect(form.problems.isEmpty)
        server.answer("POST \(briefwellOffers)", with: .error(403, "IDENTITY_REQUIRED", "Verify your identity to make an offer of $50,000 or more."))
        #expect(await form.submit() == false)
        #expect(form.requirements?.actions == [.verifyIdentity])
        #expect(form.requirements?.afterwards == "Then try again.")
        server.answer("POST \(briefwellOffers)", with: offerRefJSON("o1", 13_200_000))
        #expect(await form.submit())
        #expect(form.requirements == nil)
    }

    /// Sending is confirmed with the amount in words, like a counter-offer.
    @Test func sendingIsConfirmedWithTheAmountInWords() async throws {
        let server = FakeServer()
        let form = try await form(server)
        form.amountText = "120,000"
        #expect(form.confirmation() == nil) // the box isn't ticked: submit says so
        form.acknowledged = true
        #expect(form.confirmation()?.title == "Send an offer of $120,000?")
        #expect(form.confirmation()?.message
            == "You offer $120,000 (one hundred twenty thousand USD) for Briefwell. The seller can accept, decline or counter it.")
        let asking = try await self.form(server, kind: .askingPrice)
        asking.acknowledged = true
        #expect(asking.confirmation()?.title == "Offer the asking price of $132,000?")
        #expect(asking.confirmation()?.message
            == "You offer the full asking price, $132,000 (one hundred thirty-two thousand USD), for Briefwell. The seller can accept, decline or counter it.")
    }

    /// What was typed, as it will be read: "1,5" is no amount in dollars (never 15, and never one and a half).
    @Test func theAmountIsShownAsItWillBeRead() async throws {
        let form = try await form(FakeServer())
        form.amountText = "1,5"
        #expect(form.amountPreview == nil)
        form.amountText = "1.5"
        #expect(form.amountPreview == "That's $1.50.")
        form.amountText = "1.505"
        #expect(form.amountPreview == nil)
    }

    /// The page's own re-read failed: the page still shows the old listing, which must not count as an answer.
    @Test func aFailedReReadOfThePageIsNeverTakenForAnAnswer() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: nil) }
        let detail = ListingDetailAPI(client: session.client)
        let page = ListingPageModel { try await detail.load(idOrPath: briefwellID, currency: nil, counted: $0) }
        await page.loadIfNeeded()
        let listing = try #require(page.listing)
        let api = OffersAPI(client: session.client)
        let form = OfferForm(
            listing: listing, locale: enUS, send: { try await api.make(listingID: listing.id, $0) },
            recheck: { await page.reloaded().map { OfferStanding($0.viewer) } }, changed: { await page.reload() }
        )
        form.acknowledged = true
        server.answer("POST \(briefwellOffers)", with: .error(502, "UNKNOWN", "Bad gateway"))
        server[briefwellPath] = .error(503, "UNAVAILABLE", "Try again soon.")
        #expect(await form.submit() == false)
        #expect(form.status == .unconfirmed)
        #expect(form.notice == "We couldn't tell whether your offer reached the seller. Check again before sending another.")
        #expect(page.listing == listing) // still on screen, marked stale
        #expect(page.reloadError == "Try again soon.")
        #expect(await page.reloaded() == nil)
    }

    /// Cancelled after it was sent: it may have arrived, so it is checked like a lost answer.
    @Test func aCancelledSendIsChecked() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: pendingOffer("o1", 13_200_000, awaiting: "seller")) }
        let listing = try await ListingDetailAPI(client: session.client).load(idOrPath: briefwellID, currency: nil, counted: false)
        let form = OfferForm(
            listing: listing, locale: enUS, send: { _ in throw CancellationError() },
            recheck: server.recheck(session.client), changed: {}
        )
        form.acknowledged = true
        #expect(await form.submit())
        #expect(form.status == .sent)
    }

    @Test func theFirstWrongFieldIsTheFirstOnTheForm() async throws {
        let form = try await form(FakeServer())
        form.amountText = ""
        form.message = String(repeating: "a", count: 2001)
        #expect(await form.submit() == false)
        #expect(form.firstProblem == .amount)
        form.amountText = "1"
        #expect(await form.submit() == false)
        #expect(form.firstProblem == .message)
    }

    /// Every ending comes back as a note for the page behind the sheet, which a reload may have closed.
    @Test func everyEndingHandsBackANote() async throws {
        let server = FakeServer()
        let sent = try await form(server)
        sent.acknowledged = true
        server[briefwellOffers] = offerRefJSON("o1", 13_200_000)
        #expect(sent.note == nil)
        #expect(await sent.submit())
        #expect(sent.note == OfferFormNote(text: "Your offer is with the seller.", isProblem: false))

        let refused = try await form(server)
        refused.acknowledged = true
        server.answer("POST \(briefwellOffers)", with: .error(409, "CONFLICT", "This listing isn't accepting offers right now."))
        #expect(await refused.submit() == false)
        #expect(refused.note == OfferFormNote(text: "This listing isn't accepting offers right now.", isProblem: true))

        let lost = try await form(server)
        lost.acknowledged = true
        server.answer("POST \(briefwellOffers)", with: .error(500, "INTERNAL", "Something went wrong."))
        #expect(await lost.submit() == false)
        #expect(lost.note == OfferFormNote(text: "Your offer didn't reach the seller. You can send it again.", isProblem: true))

        let unsure = try await form(server)
        unsure.acknowledged = true
        server[briefwellPath] = .error(503, "UNAVAILABLE", "Try again soon.")
        #expect(await unsure.submit() == false)
        #expect(unsure.note == OfferFormNote(
            text: "We couldn't tell whether your offer reached the seller. Check again before sending another.", isProblem: true
        ))

        let field = try await form(FakeServer())
        field.amountText = ""
        #expect(await field.submit() == false)
        #expect(field.note == nil, "a field's own mistake stays on the field")
    }

    /// A refusal shown on a field still reloads the page, which may close the sheet: its words come back as the note too.
    @Test func aFieldRefusalThatReloadsIsAlsoTheNote() async throws {
        let cases: [(Int, String, String, OfferField)] = [
            (422, "CURRENCY_MISMATCH", "Offers and bids are in the listing's currency, USD.", .amount),
            (400, "OBJECTIONABLE_CONTENT", "Remove the offensive language and try again.", .message),
            (409, "CONFLICT", "This seller doesn't accept a share sale.", .saleType),
        ]
        for (status, code, message, field) in cases {
            let server = FakeServer()
            let changes = Changes()
            let form = try await self.form(server, changes: changes)
            form.acknowledged = true
            server.answer("POST \(briefwellOffers)", with: .error(status, code, message))
            #expect(await form.submit() == false)
            #expect(form.problems[field] == message, "\(code)")
            #expect(form.note == OfferFormNote(text: message, isProblem: true), "\(code)")
            #expect(changes.count == 1, "\(code)")
        }
    }

    @Test func closingAsksOnlyWhenSomethingWasTyped() async throws {
        let server = FakeServer()
        let form = try await form(server)
        #expect(!form.hasEntries)
        form.amountText = "130,000"
        #expect(form.hasEntries)
        form.amountText = "132,000"
        form.message = "Hello"
        #expect(form.hasEntries)
        let price = try await self.form(server, kind: .askingPrice)
        #expect(!price.hasEntries)
    }
}

@Suite struct AmountTextTests {
    @Test func readsAmountsWithoutFloatingPoint() {
        let cases: [(String, String, Locale, Int64?)] = [
            ("120,000", "USD", enUS, 12_000_000),
            ("120000", "USD", enUS, 12_000_000),
            (" 120,000.5 ", "USD", enUS, 12_000_050),
            ("0.07", "USD", enUS, 7),
            ("1.005", "USD", enUS, nil), // more cents than the currency has
            ("12a", "USD", enUS, nil),
            ("1.2.3", "USD", enUS, nil),
            ("", "USD", enUS, nil),
            (".5", "USD", enUS, nil),
            ("٣٠٠", "USD", enUS, nil), // only ASCII digits
            ("5,000", "JPY", enUS, 5_000),
            ("5000.5", "JPY", enUS, nil),
            ("1.234", "KWD", enUS, 1_234),
            ("1.234,56", "EUR", Locale(identifier: "de_DE"), 123_456),
            ("1 234,56", "EUR", Locale(identifier: "fr_FR"), 123_456),
            // Past what a Double holds exactly.
            ("90071992547409.93", "USD", enUS, 9_007_199_254_740_993),
            ("92233720368547758.08", "USD", enUS, nil), // too large for Int64
        ]
        for (text, currency, locale, cents) in cases {
            #expect(AmountText.cents(text, currency: currency, locale: locale) == cents, "\(text) \(currency)")
        }
    }

    /// A comma that isn't between groups of three is a decimal comma, which these locales don't have: refuse it
    /// instead of reading "250,50" as 25,050.
    @Test func aCommaDecimalIsNeverReadAsGrouping() {
        for text in ["250,50", "25,0", "1,2345", "1,000,5", ",500", "1,,000", "1 00"] {
            #expect(AmountText.cents(text, currency: "USD", locale: enUS) == nil, "\(text)")
        }
        #expect(AmountText.cents("250,50", currency: "EUR", locale: Locale(identifier: "de_DE")) == 25_050)
        #expect(AmountText.cents("1,00,000", currency: "INR", locale: Locale(identifier: "en_IN")) == 10_000_000)
        #expect(AmountText.cents("1,234,567", currency: "USD", locale: enUS) == 123_456_700)
    }

    @Test func writesAnAmountToEdit() {
        #expect(AmountText.text(13_200_000, currency: "USD", locale: enUS) == "132,000")
        #expect(AmountText.text(12_000_050, currency: "USD", locale: enUS) == "120,000.50")
        #expect(AmountText.text(5_000, currency: "JPY", locale: enUS) == "5,000")
        #expect(AmountText.text(123_456, currency: "EUR", locale: Locale(identifier: "de_DE")) == "1.234,56")
        for cents: Int64 in [7, 100, 12_000_050, 9_007_199_254_740_993] {
            #expect(AmountText.cents(AmountText.text(cents, currency: "USD", locale: enUS), currency: "USD", locale: enUS) == cents)
        }
    }

    @Test func amountsInWords() {
        #expect(amountInWords(12_000_000, currency: "USD", locale: enUS) == "$120,000 (one hundred twenty thousand USD)")
        #expect(amountInWords(12_000_050, currency: "USD", locale: enUS) == "$120,000.50 (one hundred twenty thousand and 50/100 USD)")
        #expect(amountInWords(5_000, currency: "JPY", locale: enUS) == "¥5,000 (five thousand JPY)")
    }
}
