import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let counterID = "9a0bd01b-80e1-4165-8db0-add6c02564a7"
private let accept = "/api/v1/offers/\(counterID)/accept"
private let decline = "/api/v1/offers/\(counterID)/decline"
private let withdraw = "/api/v1/offers/\(counterID)/withdraw"
private let counter = "/api/v1/offers/\(counterID)/counter"

@MainActor
@Suite struct OfferResponseTests {
    private func response(
        _ server: FakeServer, awaiting: OfferSide = .buyer, changes: Changes = Changes()
    ) async -> OfferResponse {
        let session = await server.signedIn()
        server[briefwellPath] = try? listingJSON { $0["viewer"] = viewer(pending: pendingOffer(counterID, 14_300_000, awaiting: "buyer")) }
        return OfferResponse(
            offerID: counterID, amountCents: 14_300_000, currency: "USD", awaiting: awaiting, locale: enUS,
            perform: { [api = OffersAPI(client: session.client)] action in
                switch action {
                case .accept: return try await api.accept(offerID: counterID)
                case .decline: try await api.decline(offerID: counterID)
                case .withdraw: try await api.withdraw(offerID: counterID)
                }
                return nil
            },
            recheck: server.recheck(session.client), changed: changes.record
        )
    }

    /// Only the side the offer awaits can answer it.
    @Test func answersOnlyWhenItIsTheirMove() async {
        let server = FakeServer()
        let theirs = await response(server, awaiting: .buyer)
        #expect(theirs.actions == [.accept, .decline, .withdraw])
        #expect(theirs.canCounter)
        let waiting = await response(server, awaiting: .seller)
        #expect(waiting.actions == [.withdraw])
        #expect(!waiting.canCounter)
        #expect(await waiting.run(.accept) == false)
        #expect(server.requests(to: accept).isEmpty)
        let unsure = await response(server, awaiting: .unknown)
        #expect(unsure.actions == [.withdraw])
    }

    /// The deal room is stage 3: the deal's path opens a notice saying it's on the website.
    @Test func acceptingOpensTheDeal() async throws {
        let server = FakeServer()
        server[accept] = .json(#"{"dealId":"986a1243-a8d0-4854-b0ad-81c0db0d9424"}"#, status: 201)
        let changes = Changes()
        let answer = await response(server, changes: changes)
        #expect(await answer.run(.accept))
        #expect(answer.dealID == "986a1243-a8d0-4854-b0ad-81c0db0d9424")
        #expect(answer.dealPath == "/deals/986a1243-a8d0-4854-b0ad-81c0db0d9424")
        #expect(answer.result == "You accepted $143,000. Your deal room is open.")
        #expect(answer.actions.isEmpty)
        #expect(changes.count == 1)
        // A buyer signs nothing here: an empty object, as the API asks.
        #expect(server.bodies(to: accept).map(\.isEmpty) == [true])
        #expect(String(data: try #require(server.requests(to: accept).first?.httpBody), encoding: .utf8) == "{}")
    }

    @Test func eachIsConfirmedWithTheAmountInWords() async {
        let answer = await response(FakeServer())
        let accept = answer.confirmation(.accept)
        #expect(accept.title == "Accept $143,000?")
        #expect(accept.message == "A deal opens at $143,000 (one hundred forty-three thousand USD). You and the seller then sign the agreements in the deal room.")
        #expect(accept.button == "Accept $143,000")
        #expect(answer.confirmation(.decline).message
            == "You decline the seller's counter-offer of $143,000 (one hundred forty-three thousand USD). This ends the negotiation.")
        #expect(answer.confirmation(.withdraw).message.contains("$143,000 (one hundred forty-three thousand USD)"))
    }

    @Test func aSecondTapDoesNothing() async {
        let server = FakeServer()
        server[decline] = HTTPResponse(status: 204)
        let answer = await response(server)
        server.hold(decline)
        let first = Task { await answer.run(.decline) }
        await server.waitForRequest(to: decline)
        #expect(answer.working == .decline)
        #expect(await answer.run(.decline) == false)
        #expect(await answer.run(.accept) == false)
        server.release(decline)
        #expect(await first.value)
        #expect(answer.result == "You declined the seller's counter-offer.")
        #expect(server.requests(to: decline).count == 1)
        #expect(server.requests(to: accept).isEmpty)
    }

    @Test func aLostAcceptFindsTheDeal() async throws {
        let server = FakeServer()
        let answer = await response(server)
        server[accept] = .error(502, "UNKNOWN", "Bad gateway")
        server[briefwellPath] = try listingJSON { $0["status"] = "under_offer"; $0["viewer"] = viewer(pending: nil, dealID: "d9") }
        #expect(await answer.run(.accept))
        #expect(answer.dealID == "d9")
        #expect(server.requests(to: accept).count == 1)
    }

    /// A lost withdraw or decline counts as done only when nothing is pending and no deal opened.
    @Test func aLostAnswerWhenTheSellerMovedMeanwhileSaysSo() async throws {
        let cases: [(OfferResponse.Action, String, [String: Any])] = [
            (.withdraw, withdraw, viewer(pending: nil, dealID: "d9")),
            (.withdraw, withdraw, viewer(pending: pendingOffer("n2", 14_400_000, awaiting: "buyer"))),
            (.decline, decline, viewer(pending: nil, dealID: "d9")),
        ]
        for (action, path, now) in cases {
            let server = FakeServer()
            let changes = Changes()
            let answer = await response(server, changes: changes)
            server[path] = .error(502, "UNKNOWN", "Bad gateway")
            server[briefwellPath] = try listingJSON { $0["viewer"] = now }
            #expect(await answer.run(action) == false)
            #expect(answer.done == nil, "\(action)")
            #expect(answer.result == nil)
            #expect(answer.notice == "This negotiation has changed. Look at where it stands now.")
            #expect(changes.count == 0, "the check was the screen's own re-read")
        }
    }

    /// From the Offers tab the thread's own status says what happened.
    @Test func aThreadsStatusSettlesALostAnswer() async {
        for (status, done) in [(OfferStatus.withdrawn, true), (.accepted, false), (.expired, false)] {
            let answer = OfferResponse(
                offerID: counterID, amountCents: 14_300_000, currency: "USD", awaiting: .buyer, locale: enUS,
                perform: { _ in throw APIError.network(URLError(.timedOut)) },
                recheck: { OfferStanding(pendingOfferID: nil, dealID: nil, threadStatus: status) }, changed: {}
            )
            #expect(await answer.run(.withdraw) == done, "\(status)")
        }
    }

    /// A thread missing from the buyer's offers says nothing about what happened to it.
    @Test func aThreadMissingFromMyOffersIsAChangeNotAnAnswer() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        server["/api/v1/me/offers"] = .json(#"{"offers":[]}"#)
        let offers = MyOffers(api: OffersAPI(client: session.client))
        for action in [OfferResponse.Action.withdraw, .decline] {
            let answer = OfferResponse(
                offerID: counterID, amountCents: 14_300_000, currency: "USD", awaiting: .buyer, locale: enUS,
                perform: { _ in throw APIError.network(URLError(.timedOut)) },
                recheck: { await offers.standing(of: "40000000-0000-4000-8000-000000000002") }, changed: {}
            )
            #expect(await answer.run(action) == false)
            #expect(answer.done == nil)
            #expect(answer.notice == "This negotiation has changed. Look at where it stands now.")
        }
    }

    @Test func aLostAnswerThatDidNothingCanBeTriedAgain() async throws {
        let server = FakeServer()
        let answer = await response(server)
        server[withdraw] = .error(500, "INTERNAL", "Something went wrong.")
        #expect(await answer.run(.withdraw) == false)
        #expect(answer.notice == "That didn't go through. You can try again.")
        #expect(answer.actions == [.accept, .decline, .withdraw])
        server[withdraw] = HTTPResponse(status: 204)
        #expect(await answer.run(.withdraw))
        #expect(answer.result == "You withdrew your offer.")
    }

    @Test func whenNobodyCanTellNothingMoreIsSent() async throws {
        let server = FakeServer()
        let answer = await response(server)
        server[withdraw] = .error(504, "UNKNOWN", "Timed out")
        server[briefwellPath] = .error(503, "UNAVAILABLE", "Try again soon.")
        #expect(await answer.run(.withdraw) == false)
        #expect(answer.isUnconfirmed)
        #expect(answer.actions.isEmpty)
        #expect(!answer.canCounter)
        #expect(await answer.run(.withdraw) == false)
        #expect(server.requests(to: withdraw).count == 1)
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: nil) }
        await answer.checkAgain()
        #expect(!answer.isUnconfirmed)
        #expect(answer.result == "You withdrew your offer.")
        #expect(server.requests(to: withdraw).count == 1)
    }

    @Test func aRefusalShowsTheServersWordsAndRereadsThePage() async {
        let server = FakeServer()
        let changes = Changes()
        let answer = await response(server, changes: changes)
        server[accept] = .error(403, "IDENTITY_REQUIRED", "Verify your identity to bid, make an offer or sign a deal of $50,000 or more.")
        #expect(await answer.run(.accept) == false)
        #expect(answer.notice == nil)
        #expect(answer.requirements?.message == "Verify your identity to bid, make an offer or sign a deal of $50,000 or more.")
        #expect(answer.requirements?.actions == [.verifyIdentity])
        #expect(changes.count == 1)
        server[accept] = .error(409, "CONFLICT", "This offer has expired.")
        #expect(await answer.run(.accept) == false)
        #expect(answer.notice == "This offer has expired.")
        #expect(answer.requirements == nil)
        #expect(server.requests(to: briefwellPath).isEmpty, "a refusal is not checked as a lost answer")
    }
}

@MainActor
@Suite struct CounterFormTests {
    private func form(_ server: FakeServer, minInspectionDays: Int = 1, changes: Changes = Changes()) async -> CounterForm {
        let session = await server.signedIn()
        server[briefwellPath] = try? listingJSON { $0["viewer"] = viewer(pending: pendingOffer(counterID, 14_300_000, awaiting: "buyer")) }
        let api = OffersAPI(client: session.client)
        return CounterForm(
            offerID: counterID, currentCents: 14_300_000, currency: "USD", minInspectionDays: minInspectionDays, locale: enUS,
            send: { try await api.counter(offerID: counterID, $0) }, recheck: server.recheck(session.client), changed: changes.record
        )
    }

    @Test func sendsTheTermsAsTheAPINamesThem() async throws {
        let server = FakeServer()
        server[counter] = offerRefJSON("n1", 14_000_000)
        let form = await form(server)
        #expect(form.amountText == "143,000")
        #expect(form.expiresText == "7")
        form.amountText = "140,000"
        form.inspectionText = "14"
        form.supportText = "30"
        form.message = " Meet in the middle? "
        form.termsNote = "Includes the domain."
        form.expiresText = "5"
        #expect(form.confirmation()?.title == "Counter with $140,000?")
        #expect(form.confirmation()?.message
            == "You propose $140,000 (one hundred forty thousand USD) instead of $143,000. It stays open for 5 days.")
        #expect(await form.submit())
        let body = try #require(server.bodies(to: counter).first)
        #expect(body["amountCents"] as? Int == 14_000_000)
        #expect(body["inspectionDays"] as? Int == 14)
        #expect(body["supportDays"] as? Int == 30)
        #expect(body["message"] as? String == "Meet in the middle?")
        #expect(body["termsNote"] as? String == "Includes the domain.")
        #expect(body["expiresInDays"] as? Int == 5)
    }

    /// A blank term keeps the listing's own, so it isn't sent.
    @Test func blankTermsAreLeftOut() async throws {
        let server = FakeServer()
        server[counter] = offerRefJSON("n1", 14_300_000)
        let form = await form(server)
        #expect(await form.submit())
        let body = try #require(server.bodies(to: counter).first)
        #expect(Set(body.keys) == ["amountCents", "message", "termsNote", "expiresInDays"])
    }

    @Test func eachTermIsCheckedOnItsField() async {
        let server = FakeServer()
        let cases: [(ReferenceWritableKeyPath<CounterForm, String>, String, OfferField?)] = [
            (\.inspectionText, "0", .inspection), (\.inspectionText, "31", .inspection), (\.inspectionText, "1", nil), (\.inspectionText, "30", nil),
            (\.inspectionText, "7.5", .inspection),
            (\.supportText, "-1", .support), (\.supportText, "366", .support), (\.supportText, "0", nil), (\.supportText, "365", nil),
            (\.expiresText, "0", .expiry), (\.expiresText, "31", .expiry), (\.expiresText, "", .expiry), (\.expiresText, "30", nil),
            (\.amountText, "0.99", .amount), (\.amountText, "lots", .amount), (\.amountText, "1", nil),
            (\.message, String(repeating: "a", count: 2001), .message), (\.message, String(repeating: "a", count: 2000), nil),
            (\.termsNote, String(repeating: "a", count: 2001), .termsNote),
        ]
        for (field, text, problem) in cases {
            let form = await form(server)
            form[keyPath: field] = text
            if let problem {
                #expect(form.confirmation() == nil, "\(text)")
                #expect(await form.submit() == false)
                #expect(form.problems.keys.sorted { "\($0)" < "\($1)" } == [problem], "\(text)")
            } else {
                #expect(form.confirmation() != nil, "\(text)")
            }
        }
        #expect(server.requests(to: counter).isEmpty)
    }

    /// The inspection period starts at the platform's minimum, as on the website.
    @Test func theInspectionMinimumIsThePlatforms() async {
        let server = FakeServer()
        let form = await form(server, minInspectionDays: 7)
        #expect(form.inspectionHint == "7 to 30. Blank keeps the listing's own.")
        form.inspectionText = "6"
        #expect(await form.submit() == false)
        #expect(form.problems == [.inspection: "Enter 7 to 30 days, or leave it blank."])
        form.inspectionText = "7"
        #expect(form.confirmation() != nil)
    }

    @Test func aSecondTapWhileSendingSendsNothing() async {
        let server = FakeServer()
        server[counter] = offerRefJSON("n1", 14_300_000)
        let form = await form(server)
        server.hold(counter)
        let first = Task { await form.submit() }
        await server.waitForRequest(to: counter)
        #expect(await form.submit() == false)
        server.release(counter)
        #expect(await first.value)
        #expect(server.requests(to: counter).count == 1)
    }

    @Test func aLostAnswerIsCheckedBeforeAnotherCanBeSent() async throws {
        let server = FakeServer()
        let changes = Changes()
        let form = await form(server, changes: changes)
        server[counter] = .error(502, "UNKNOWN", "Bad gateway")
        // It arrived: their counter is the one waiting now.
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: pendingOffer("n1", 14_300_000, awaiting: "seller")) }
        #expect(await form.submit())
        #expect(changes.count == 0) // the check was the screen's own re-read

        let again = await self.form(server)
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: pendingOffer(counterID, 14_300_000, awaiting: "buyer")) }
        #expect(await again.submit() == false)
        #expect(again.notice == "Your counter-offer didn't reach the seller. You can send it again.")

        let unsure = await self.form(server)
        server[briefwellPath] = .error(503, "UNAVAILABLE", "Try again soon.")
        #expect(await unsure.submit() == false)
        #expect(unsure.status == .unconfirmed)
        #expect(await unsure.submit() == false)
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: nil) }
        await unsure.checkAgain()
        #expect(unsure.notice == "This negotiation has changed. Close this and look at where it stands.")
        #expect(server.requests(to: counter).count == 3)
    }

    /// "Check again" compares with what was sent, not with what has been typed since.
    @Test func checkingAgainUsesWhatWasSent() async throws {
        let server = FakeServer()
        let form = await form(server)
        form.amountText = "140,000"
        server[counter] = .error(502, "UNKNOWN", "Bad gateway")
        server[briefwellPath] = .error(503, "UNAVAILABLE", "Try again soon.")
        #expect(await form.submit() == false)
        #expect(form.status == .unconfirmed)
        form.amountText = "150,000"
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: pendingOffer("n1", 14_000_000, awaiting: "seller")) }
        await form.checkAgain()
        #expect(form.status == .sent)
        #expect(server.requests(to: counter).count == 1)
    }

    /// A sheet may close under its result (the reload replaces what opened it), so every ending comes back as a note
    /// for the screen behind it.
    @Test func everyEndingHandsBackANote() async throws {
        let server = FakeServer()
        let sent = await form(server)
        #expect(sent.note == nil) // nothing has happened yet
        server[counter] = offerRefJSON("n1", 14_300_000)
        #expect(await sent.submit())
        #expect(sent.note == OfferFormNote(text: "Your counter-offer is with the seller.", isProblem: false))

        let refused = await form(server)
        server[counter] = .error(409, "CONFLICT", "This offer has expired.")
        #expect(await refused.submit() == false)
        #expect(refused.note == OfferFormNote(text: "This offer has expired.", isProblem: true))

        let changed = await form(server)
        server[counter] = .error(502, "UNKNOWN", "Bad gateway")
        server[briefwellPath] = try listingJSON { $0["viewer"] = viewer(pending: nil) }
        #expect(await changed.submit() == false)
        #expect(changed.note == OfferFormNote(text: "This negotiation has changed. Close this and look at where it stands.", isProblem: true))

        let unsure = await form(server)
        server[briefwellPath] = .error(503, "UNAVAILABLE", "Try again soon.")
        #expect(await unsure.submit() == false)
        #expect(unsure.note?.isProblem == true)
        #expect(unsure.note?.text.hasPrefix("We couldn't tell") == true)

        let missing = await form(server)
        server[counter] = .error(403, "IDENTITY_REQUIRED", "Verify your identity first.")
        #expect(await missing.submit() == false)
        #expect(missing.note == OfferFormNote(text: "Verify your identity first.", isProblem: true))

        let field = await form(server)
        field.inspectionText = "0"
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
            let form = await self.form(server, changes: changes)
            server[counter] = .error(status, code, message)
            #expect(await form.submit() == false)
            #expect(form.problems[field] == message, "\(code)")
            #expect(form.note == OfferFormNote(text: message, isProblem: true), "\(code)")
            #expect(changes.count == 1, "\(code)")
        }
    }

    @Test func refusalsLandOnTheirFields() async {
        let cases: [(Int, String, String, OfferField)] = [
            (400, "VALIDATION_FAILED", "The inspection period must be 7 to 30 days.", .inspection),
            (400, "VALIDATION_FAILED", "Post-sale support must be 0 to 365 days.", .support),
            (400, "VALIDATION_FAILED", "Terms note must be at most 2000 characters.", .termsNote),
            (400, "VALIDATION_FAILED", "An offer can stay open for 1 to 30 days.", .expiry),
            (400, "VALIDATION_FAILED", "The amount must be between $1 and $100,000,000.", .amount),
            (409, "CONFLICT", "This negotiation has reached its limit of 10 rounds. Accept or decline the current offer.", .form),
        ]
        for (status, code, message, field) in cases {
            let server = FakeServer()
            let form = await form(server)
            server[counter] = .error(status, code, message)
            #expect(await form.submit() == false)
            #expect(form.problems == [field: message], "\(message)")
        }
        let server = FakeServer()
        let form = await form(server)
        server[counter] = .error(403, "IDENTITY_REQUIRED", "Verify your identity first.")
        #expect(await form.submit() == false)
        #expect(form.problems.isEmpty)
        #expect(form.requirements?.actions == [.verifyIdentity])
    }
}
