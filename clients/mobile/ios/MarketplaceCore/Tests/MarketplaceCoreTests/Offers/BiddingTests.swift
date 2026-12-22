import Foundation
import Synchronization
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let us = Locale(identifier: "en_US")
private let denver = TimeZone(identifier: "America/Denver")!
private let bioframe = "/api/v1/listings/20000103-0000-4000-8000-000000000103"

/// The captured auction (Bioframe, $56,000 after 3 bids, minimum $57,120), with its auction changed.
private func auction(_ change: (inout [String: Any]) -> Void = { _ in }, listing more: (inout [String: Any]) -> Void = { _ in }) throws -> ListingDetail {
    try detail("auction-anon") { listing in
        var auction = listing["auction"] as! [String: Any]
        change(&auction)
        listing["auction"] = auction
        more(&listing)
    }
}

/// The server's rule (`AuctionRules.MinNextBid` in server/internal/service/auctions.go) with its default settings:
/// the starting bid, or the current bid plus the larger of $100 and 2% rounded up to whole dollars.
private func serverMinimum(starting: Int64, current: Int64?, count: Int) -> Int64 {
    guard count > 0, let current else { return starting }
    var percent = (current * 200 + 9_999) / 10_000
    percent = (percent + 99) / 100 * 100
    return current + max(10_000, percent)
}

/// The viewer's own bid at the top of the list.
private func withViewerBid(_ cents: Int64, status: String = "leading", endsAt: Date? = nil, minimum: Int64? = nil) throws -> ListingDetail {
    try auction { a in
        var bids = a["bids"] as! [[String: Any]]
        bids.insert(["alias": "Bidder 3", "amountCents": cents, "createdAt": "2026-12-21T09:31:00-07:00", "isViewer": true], at: 0)
        a["bids"] = bids
        a["currentBidCents"] = cents
        a["bidCount"] = 4
        a["viewerStatus"] = status
        a["minNextBidCents"] = minimum ?? serverMinimum(starting: 5_000_000, current: cents, count: 4)
        if let endsAt { a["endsAt"] = endsAt.formatted(.iso8601) }
    }
}

/// The waits a poll asked for.
private final class SleepLog: Sendable {
    private let list = Mutex<[Duration]>([])
    func sleep(_ duration: Duration) async throws {
        list.withLock { $0.append(duration) }
        try await Task.sleep(for: .milliseconds(1))
    }
    var all: [Duration] { list.withLock { $0 } }
}

/// A clock that a poll's waits move on.
private final class TestClock: Sendable {
    private let state: Mutex<(now: Date, slept: [Duration])>
    init(_ now: Date) { state = Mutex((now, [])) }
    var now: Date { state.withLock { $0.now } }
    var slept: [Duration] { state.withLock { $0.slept } }
    func sleep(_ duration: Duration) async throws {
        state.withLock {
            $0.slept.append(duration)
            $0.now += TimeInterval(duration.components.seconds) + TimeInterval(duration.components.attoseconds) / 1e18
        }
        await Task.yield()
    }
}

@MainActor
private final class Recorder {
    var placed: [(Int64, String)] = []
    var reloads = 0
    var placeError: Error?
    var next: [ListingDetail?] = []
    /// What it answers once `next` is used up.
    var always: ListingDetail?
    var gate: CheckedContinuation<Void, Never>?
    var holdPlace = false

    func place(_ cents: Int64, _ currency: String) async throws {
        placed.append((cents, currency))
        if holdPlace { await withCheckedContinuation { gate = $0 } }
        if let placeError { throw placeError }
    }

    func reload() async -> ListingDetail? {
        reloads += 1
        return next.isEmpty ? always : next.removeFirst()
    }
}

@MainActor
private func bidding(_ listing: ListingDetail, _ recorder: Recorder, now: Date = captured) -> Bidding {
    Bidding(
        listing: listing, now: { now }, locale: us, timeZone: denver,
        place: { try await recorder.place($0, $1) }, reload: { await recorder.reload() }
    )
}

@MainActor
@Suite struct BiddingTests {
    // MARK: The minimum

    @Test func theServersRuleGivesTheCapturedMinimum() throws {
        // The fixture is a real server's answer: the rule above is the server's.
        let a = try #require(try auction().auction)
        #expect(serverMinimum(starting: a.startingBidCents, current: a.currentBidCents, count: a.bidCount) == a.minNextBidCents)
    }

    @Test(arguments: [
        (5_000_000, nil, 0), (5_000_000, 5_600_000, 3), (100_000, 300_000, 1), (100_000, 1_234_567, 7), (100_000, 499_999, 2),
    ] as [(Int64, Int64?, Int)])
    func theMinimumNextBidIsTheServersForTheSameState(starting: Int64, current: Int64?, count: Int) throws {
        let minimum = serverMinimum(starting: starting, current: current, count: count)
        let listing = try auction { a in
            a["startingBidCents"] = starting
            a["currentBidCents"] = current ?? NSNull()
            a["bidCount"] = count
            a["minNextBidCents"] = minimum
        }
        let model = bidding(listing, Recorder())
        #expect(model.minimumNextBid == minimum)
        #expect(model.minimumText == "Minimum bid \(Money(cents: minimum, currency: "USD").formatted(trimZeroFraction: true, locale: us))")
    }

    @Test func theServersMinimumWinsOverTheDefaultRule() throws {
        // An admin may raise the increment in platform_settings: the app never works it out itself.
        let model = bidding(try auction { $0["minNextBidCents"] = 6_000_000 }, Recorder())
        #expect(model.minimumNextBid == 6_000_000)
        #expect(model.placeholder == "60,000")
    }

    // MARK: The amount

    @Test func anEmptyFieldBidsTheMinimum() throws {
        let model = bidding(try auction(), Recorder())
        model.acknowledged = true
        #expect(model.review())
        #expect(model.confirming?.amountCents == 5_712_000)
        #expect(model.confirming?.title == "Place a bid of $57,120?")
        #expect(model.confirming?.message == "Bids are binding. A bid in the last 10 minutes extends the auction so everyone can respond.")
    }

    @Test(arguments: [("60,000", 6_000_000), ("60000", 6_000_000), (" 57,120 ", 5_712_000)] as [(String, Int64)])
    func amountsAreWholeUnitsOfTheListingsCurrency(text: String, cents: Int64) throws {
        let model = bidding(try auction(), Recorder())
        model.acknowledged = true
        model.amountText = text
        #expect(model.review())
        #expect(model.confirming?.amountCents == cents)
    }

    @Test func yenHaveNoMinorUnits() throws {
        let listing = try auction({ $0["minNextBidCents"] = 5_000_000 }, listing: { $0["currency"] = "JPY" })
        let model = bidding(listing, Recorder())
        model.acknowledged = true
        model.amountText = "6,000,000"
        #expect(model.review())
        #expect(model.confirming?.amountCents == 6_000_000)
    }

    @Test(arguments: ["57,120.50", "abc", "-60000", "1e9", "99999999999999999999"])
    func amountsThatArentWholeAreRefusedOnTheField(text: String) throws {
        let model = bidding(try auction(), Recorder())
        model.acknowledged = true
        model.amountText = text
        #expect(!model.review())
        #expect(model.fieldError == "Enter a whole amount, like 57,120.")
        #expect(model.confirming == nil)
    }

    @Test func belowTheMinimumIsRefusedOnTheField() throws {
        let model = bidding(try auction(), Recorder())
        model.acknowledged = true
        model.amountText = "57,000"
        #expect(!model.review())
        #expect(model.fieldError == "Bids must be at least $57,120.")
        model.amountText = "57,1"
        #expect(model.fieldError == nil)
    }

    @Test func theTermsMustBeAcknowledged() throws {
        let model = bidding(try auction(), Recorder())
        #expect(!model.review())
        #expect(model.acknowledgementError == "Tick the box to confirm before bidding.")
        model.acknowledged = true
        #expect(model.acknowledgementError == nil)
        #expect(Bidding.acknowledgement == "I understand the figures are provided by the seller and I'll do my own due diligence. I agree to the Terms.")
    }

    // MARK: Placing

    @Test func aBidIsSentInTheListingsCurrencyAndThePageReadAgain() async throws {
        let recorder = Recorder()
        recorder.next = [try withViewerBid(5_712_000)]
        let model = bidding(try auction(), recorder)
        model.acknowledged = true
        model.amountText = "57,120"
        #expect(model.review())
        await model.confirm()
        #expect(recorder.placed.map(\.0) == [5_712_000])
        #expect(recorder.placed.map(\.1) == ["USD"])
        #expect(recorder.reloads == 1)
        #expect(model.result == "Your bid of $57,120 is the highest.")
        #expect(model.amountText.isEmpty)
        #expect(model.confirming == nil)
        #expect(model.minimumText == "Minimum bid $58,263") // from the page read again
    }

    @Test func aSecondTapWhileSendingSendsNothing() async throws {
        let recorder = Recorder()
        recorder.holdPlace = true
        recorder.next = [try withViewerBid(5_712_000)]
        let model = bidding(try auction(), recorder)
        let first = Task { await model.place(amountCents: 5_712_000) }
        while recorder.gate == nil { await Task.yield() }
        #expect(model.isPlacing)
        await model.place(amountCents: 5_712_000)
        model.acknowledged = true
        #expect(!model.review()) // the button is pending too
        recorder.gate?.resume()
        await first.value
        #expect(recorder.placed.count == 1)
        #expect(!model.isPlacing)
    }

    @Test func aLostAnswerIsCheckedOnTheListing() async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.network(URLError(.timedOut))
        recorder.next = [try withViewerBid(5_712_000)]
        let model = bidding(try auction(), recorder)
        await model.place(amountCents: 5_712_000)
        #expect(recorder.placed.count == 1) // never sent again by itself
        #expect(model.result == "Your bid of $57,120 is the highest.")
        #expect(model.formError == nil)
    }

    @Test func aLostAnswerWithNoBidOnTheListingSaysSo() async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.network(URLError(.networkConnectionLost))
        recorder.next = [try auction()]
        let model = bidding(try auction(), recorder)
        await model.place(amountCents: 5_712_000)
        #expect(model.result == nil)
        #expect(model.formError == "Your bid of $57,120 didn't go through. Try again.")
    }

    @Test func aLostAnswerThatCantBeCheckedIsCheckedOnTheNextLoad() async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.network(URLError(.notConnectedToInternet))
        let model = bidding(try auction(), recorder)
        await model.place(amountCents: 5_712_000)
        #expect(model.formError == "We couldn't tell whether your bid of $57,120 went through. We'll check when the connection is back.")
        model.update(try withViewerBid(5_712_000, status: "outbid", minimum: 6_000_000))
        #expect(model.formError == nil)
        #expect(model.result == "Your bid of $57,120 was placed, but someone has since bid more.")
    }

    @Test func aLaterReadWithoutTheBidSaysItDidntGoThrough() async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.network(URLError(.notConnectedToInternet))
        let model = bidding(try auction(), recorder)
        await model.place(amountCents: 5_712_000)
        model.update(try auction()) // read, and the bid isn't there
        #expect(model.formError == "Your bid of $57,120 didn't go through. Try again.")
        #expect(model.result == nil)
        model.update(try withViewerBid(5_712_000)) // a later bid of theirs is not this one's answer
        #expect(model.result == nil)
    }

    /// The page keeps showing the last listing when a read fails: that is no answer about the bid.
    @Test func aFailedReReadOfThePageIsNoAnswer() async throws {
        let server = FakeServer()
        server[bioframe] = HTTPResponse(status: 200, body: try fixture("auction-anon"))
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "20000103-0000-4000-8000-000000000103", currency: nil, counted: $0) }
        await page.loadIfNeeded()
        let model = Bidding(
            listing: try #require(page.listing), now: { captured }, locale: us, timeZone: denver,
            place: { _, _ in
                server.failure = URLError(.notConnectedToInternet) // and the re-read fails too
                throw APIError.network(URLError(.networkConnectionLost))
            },
            reload: { await page.reloaded() }
        )
        await model.place(amountCents: 5_712_000)
        #expect(page.listing != nil) // the page still shows the old listing
        #expect(model.formError == "We couldn't tell whether your bid of $57,120 went through. We'll check when the connection is back.")
    }

    @Test func aCancelledSendIsCheckedOnTheListing() async throws {
        let recorder = Recorder()
        recorder.placeError = CancellationError()
        recorder.next = [try withViewerBid(5_712_000)]
        let model = bidding(try auction(), recorder)
        await model.place(amountCents: 5_712_000)
        #expect(recorder.reloads == 1)
        #expect(model.result == "Your bid of $57,120 is the highest.")
    }

    @Test func theFormRefusesOnceThePhonesClockSaysEnded() async throws {
        let recorder = Recorder()
        let listing: ListingDetail = try auction() // the server still said open
        let model = bidding(listing, recorder, now: listing.auction!.endsAt!.addingTimeInterval(1))
        model.acknowledged = true
        #expect(!model.review())
        #expect(model.formError == "This auction has ended.")
        await model.place(amountCents: 5_712_000)
        #expect(recorder.placed.isEmpty)
        #expect(model.formError == "This auction has ended.")
        #expect(!model.isLive(at: listing.auction!.endsAt!))
        #expect(model.isLive(at: listing.auction!.endsAt!.addingTimeInterval(-1)))
    }

    @Test func aRetryOfABidThatLandedSaysItWasPlaced() async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.response(.init(status: 400, code: "BID_TOO_LOW", message: "Bids must be at least $58,263."))
        recorder.next = [try withViewerBid(5_712_000)]
        let model = bidding(try withViewerBid(5_712_000), recorder)
        await model.place(amountCents: 5_712_000)
        #expect(model.result == "Your bid of $57,120 was already placed. It's the highest.")
        #expect(model.fieldError == nil)
    }

    @Test func bidTooLowShowsTheNewMinimumAfterAReload() async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.response(.init(status: 400, code: "BID_TOO_LOW", message: "Bids must be at least $59,000."))
        recorder.next = [try auction { $0["currentBidCents"] = 5_780_000; $0["minNextBidCents"] = 5_900_000; $0["bidCount"] = 4 }]
        let model = bidding(try auction(), recorder)
        model.amountText = "57,120"
        await model.place(amountCents: 5_712_000)
        #expect(recorder.reloads == 1)
        #expect(model.fieldError == "Bids must be at least $59,000.")
        #expect(model.minimumText == "Minimum bid $59,000")
        #expect(model.placeholder == "59,000")
        #expect(model.amountText == "57,120") // kept, to change
    }

    @Test func aBidInTheLastTenMinutesShowsTheExtendedEnd() async throws {
        let now = captured
        let recorder = Recorder()
        recorder.next = [try withViewerBid(5_712_000, endsAt: now.addingTimeInterval(600))]
        let model = bidding(try auction { $0["endsAt"] = now.addingTimeInterval(300).formatted(.iso8601) }, recorder, now: now)
        await model.place(amountCents: 5_712_000)
        #expect(model.result?.replacing("\u{202F}", with: " ") == "Your bid of $57,120 is the highest. The auction now ends December 21, 2026 at 9:40 AM.")
        #expect(model.clock?.text == "10m 0s")
    }

    @Test(arguments: [
        ("CURRENCY_MISMATCH", 422, "Bids are in USD on this listing.", true),
        ("VALIDATION_FAILED", 400, "Bid must be between $1 and $100,000,000.", true),
        ("USER_BLOCKED", 403, "You can't bid on this listing.", false),
        ("SANCTIONS_CHECK_FAILED", 403, "We can't take bids from your country of residence.", false),
        ("CONFLICT", 409, "This auction has ended.", false),
        ("RATE_LIMITED", 429, "Too many requests.", false),
    ] as [(String, Int, String, Bool)])
    func refusalsShowTheServersMessageWhereTheyBelong(code: String, status: Int, message: String, onField: Bool) async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.response(.init(status: status, code: .init(rawValue: code), message: message))
        recorder.next = [try auction()]
        let model = bidding(try auction(), recorder)
        await model.place(amountCents: 5_712_000)
        #expect(recorder.reloads == 1) // what the server now allows
        #expect(model.fieldError == (onField ? message : nil))
        #expect(model.formError == (onField ? nil : message))
        #expect(model.result == nil)
    }

    @Test func anotherPersonSeesNothingOfTheLastOnesBid() async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.network(URLError(.notConnectedToInternet))
        let model = bidding(try auction(), recorder)
        await model.place(amountCents: 5_712_000)
        model.amountText = "58,000"
        model.personChanged()
        #expect(model.formError == nil)
        model.update(try withViewerBid(5_712_000)) // not theirs to hear about
        #expect(model.result == nil)
        #expect(model.amountText == "58,000")
    }

    @Test func requirementRefusalsOpenWhatIsMissing() async throws {
        let recorder = Recorder()
        recorder.placeError = APIError.response(.init(
            status: 403, code: "BUYER_REQUIREMENTS_NOT_MET", message: "This seller requires a verified identity and proof of funds.",
            missing: ["identity", "proof_of_funds"]
        ))
        recorder.next = [try auction()]
        let model = bidding(try auction(), recorder)
        await model.place(amountCents: 5_712_000)
        #expect(model.requirements?.message == "This seller requires a verified identity and proof of funds.")
        #expect(model.requirements?.actions == [.verifyIdentity, .addProofOfFunds])
        #expect(model.formError == nil)
        #expect(model.fieldError == nil)
        #expect(recorder.reloads == 1)

        recorder.placeError = APIError.response(.init(status: 403, code: "IDENTITY_REQUIRED", message: "Verify your identity to bid this much."))
        recorder.next = [try auction()]
        await model.place(amountCents: 5_712_000)
        #expect(model.requirements?.actions == [.verifyIdentity])
        #expect(model.requirements?.afterwards == "Then try again.")

        model.acknowledged = true
        #expect(model.review()) // trying again starts clean
        #expect(model.requirements == nil)
    }

    // MARK: Standing and reserve

    @Test(arguments: [
        ("leading", true, "You're the highest bidder."), ("outbid", true, "You've been outbid."), ("none", true, nil),
        ("leading", false, "Your bid was the highest."), ("outbid", false, nil),
    ] as [(String, Bool, String?)])
    func leadingAndOutbid(status: String, open: Bool, text: String?) throws {
        let model = bidding(try auction { $0["viewerStatus"] = status; $0["open"] = open }, Recorder())
        #expect(model.viewerStatus == AuctionDetail.ViewerStatus(rawValue: status))
        #expect(model.standing == text)
    }

    @Test func theReserveIsOnlyMetOrNot() throws {
        // Said on the price card above the panel. Even if a server ever sent the amount, nothing reads it.
        for met in [true, false] {
            let listing = try auction { $0["reserveMet"] = met; $0["reservePriceCents"] = 9_999_900 }
            let price = try #require(ListingSections(listing, now: captured, locale: us, timeZone: denver).sections.lazy.compactMap {
                if case .price(let p) = $0 { p } else { nil }
            }.first)
            let status = try #require(price.auctionStatus(now: captured))
            #expect(status.hasSuffix(met ? "· Reserve met" : "· Reserve not met"))
            let model = bidding(listing, Recorder())
            let shown = [status, price.amount, model.minimumText, model.placeholder, model.standing, Bidding.notes, model.clock?.text, model.clock?.spoken, model.ends]
            #expect(shown.allSatisfy { !($0 ?? "").contains("99,999") })
        }
    }

    // MARK: Polling

    @Test func pollingReloadsEveryFifteenSecondsUntilTheScreenGoes() async throws {
        let recorder = Recorder()
        recorder.always = try auction()
        let slept = SleepLog()
        let model = Bidding(
            listing: try auction(), now: { captured }, locale: us, timeZone: denver,
            place: { _, _ in }, reload: { await recorder.reload() }, sleep: { try await slept.sleep($0) }
        )
        let poll = Task { await model.poll() }
        while recorder.reloads < 3 { await Task.yield() }
        poll.cancel()
        await poll.value
        let after = recorder.reloads
        try await Task.sleep(for: .milliseconds(20))
        #expect(recorder.reloads == after)
        #expect(!slept.all.isEmpty)
        #expect(slept.all.allSatisfy { $0 == .seconds(15) })
    }

    @Test func pollingStopsWhenTheAuctionEnds() async throws {
        let recorder = Recorder()
        recorder.next = [try auction(), try auction { $0["open"] = false }, try auction()]
        let model = Bidding(
            listing: try auction(), now: { captured }, locale: us, timeZone: denver,
            place: { _, _ in }, reload: { await recorder.reload() }, sleep: { _ in await Task.yield() }
        )
        await model.poll() // returns by itself
        #expect(recorder.reloads == 2)
        #expect(!model.isLive)
    }

    @Test func pollingReadsAgainAtTheEndAndStopsWhenTheServerCloses() async throws {
        let clock = TestClock(captured)
        let recorder = Recorder()
        recorder.next = [try auction { $0["open"] = false }]
        let model = Bidding(
            listing: try auction { $0["endsAt"] = captured.addingTimeInterval(5).formatted(.iso8601) },
            now: { clock.now }, locale: us, timeZone: denver,
            place: { _, _ in }, reload: { await recorder.reload() }, sleep: { try await clock.sleep($0) }
        )
        await model.poll()
        #expect(recorder.reloads == 1)
        #expect(clock.slept.count == 1)
        #expect(clock.slept[0] <= .seconds(5) + .milliseconds(10) && clock.slept[0] >= .seconds(5))
    }

    @Test func aLateBidExtendsTheEndAndPollingCarriesOn() async throws {
        let clock = TestClock(captured)
        let recorder = Recorder()
        recorder.next = [
            try auction { $0["endsAt"] = captured.addingTimeInterval(605).formatted(.iso8601) }, // someone bid at the end
            try auction { $0["endsAt"] = captured.addingTimeInterval(605).formatted(.iso8601) },
            try auction { $0["open"] = false },
        ]
        let model = Bidding(
            listing: try auction { $0["endsAt"] = captured.addingTimeInterval(5).formatted(.iso8601) },
            now: { clock.now }, locale: us, timeZone: denver,
            place: { _, _ in }, reload: { await recorder.reload() }, sleep: { try await clock.sleep($0) }
        )
        await model.poll()
        #expect(recorder.reloads == 3)
        #expect(Array(clock.slept.dropFirst()) == [.seconds(15), .seconds(15)])
    }

    @Test func pollingCarriesOnPastThePhonesEndUntilTheServerCloses() async throws {
        // This phone's clock runs ahead: the server still takes bids.
        let clock = TestClock(captured.addingTimeInterval(3 * 86_400))
        let recorder = Recorder()
        recorder.next = [try auction(), try auction { $0["open"] = false }]
        let model = Bidding(
            listing: try auction(), now: { clock.now }, locale: us, timeZone: denver,
            place: { _, _ in }, reload: { await recorder.reload() }, sleep: { try await clock.sleep($0) }
        )
        await model.poll()
        #expect(recorder.reloads == 2)
        #expect(clock.slept == [.seconds(15), .seconds(15)])
    }

    /// Through the page, as the app does it: a poll is never a visit.
    @Test func pollsReloadThePageWithoutCountingAVisit() async throws {
        let server = FakeServer()
        server[bioframe] = HTTPResponse(status: 200, body: try fixture("auction-anon"))
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "20000103-0000-4000-8000-000000000103", currency: nil, counted: $0) }
        await page.loadIfNeeded()
        let model = Bidding(
            listing: try #require(page.listing), now: { captured }, locale: us, timeZone: denver,
            place: { _, _ in }, reload: { () async -> ListingDetail? in await page.reload(); return page.listing },
            sleep: { _ in try await Task.sleep(for: .milliseconds(1)) }
        )
        let poll = Task { await model.poll() }
        while server.requests(to: bioframe).count < 3 { await Task.yield() }
        poll.cancel()
        await poll.value
        let views = server.requests(to: bioframe).dropFirst().map {
            URLComponents(url: $0.url!, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == "view" }?.value
        }
        #expect(views.allSatisfy { $0 == "0" })
    }

    /// The phone passes the end while the server still takes bids: the page keeps bidding, and a read with a new end
    /// brings the form back.
    @Test func pastThePhonesEndThePageKeepsBiddingUntilTheServerSays() async throws {
        let server = FakeServer()
        let end = captured.addingTimeInterval(60)
        func answer(endsAt: Date, open: Bool = true) throws -> HTTPResponse {
            var root = try #require(try JSONSerialization.jsonObject(with: fixture("auction-anon")) as? [String: Any])
            var listing = root["listing"] as! [String: Any]
            var auction = listing["auction"] as! [String: Any]
            auction["endsAt"] = endsAt.formatted(.iso8601)
            auction["open"] = open
            listing["auction"] = auction
            root["listing"] = listing
            return HTTPResponse(status: 200, body: try JSONSerialization.data(withJSONObject: root))
        }
        server[bioframe] = try answer(endsAt: end)
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "20000103-0000-4000-8000-000000000103", currency: nil, counted: $0) }
        await page.loadIfNeeded()
        let later = end.addingTimeInterval(2) // the phone's clock, past the end
        let model = Bidding(
            listing: try #require(page.listing), now: { later }, locale: us, timeZone: denver,
            place: { _, _ in }, reload: { await page.reloaded() }
        )
        var shown = ListingSections(try #require(page.listing), now: later)
        #expect(shown.actions?.isBidding == true) // the panel and its poll stay
        #expect(shown.isLive)
        #expect(!model.isLive) // the form is hidden: the countdown says it's closing

        // The server still says open, with the old end.
        _ = await page.reloaded()
        shown = ListingSections(try #require(page.listing), now: later)
        #expect(shown.actions?.isBidding == true)

        // A last-second bid moved the end on.
        server[bioframe] = try answer(endsAt: later.addingTimeInterval(600))
        model.update(try #require(await page.reloaded()))
        shown = ListingSections(try #require(page.listing), now: later)
        #expect(shown.actions?.isBidding == true)
        #expect(model.isLive) // the form is back

        // The server closes it.
        server[bioframe] = try answer(endsAt: later, open: false)
        model.update(try #require(await page.reloaded()))
        #expect(ListingSections(try #require(page.listing), now: later).actions?.isBidding == false)
    }

    @Test func pastTheEndTheBoxSaysClosingUntilTheServerCloses() throws {
        let listing = try auction { $0["viewerStatus"] = "leading" }
        let end = try #require(listing.auction?.endsAt)
        let model = bidding(listing, Recorder(), now: end.addingTimeInterval(1))
        #expect(model.isClosing(at: end.addingTimeInterval(1)))
        #expect(!model.isClosing(at: end.addingTimeInterval(-1)))
        #expect(model.endedText(at: end.addingTimeInterval(1)) == "This auction is closing.")
        #expect(model.endAnnouncement(at: end.addingTimeInterval(1)) == "This auction is closing. Your bid was the highest.")
        let closed = bidding(try auction { $0["viewerStatus"] = "leading"; $0["open"] = false }, Recorder(), now: end.addingTimeInterval(-60))
        #expect(closed.endedText(at: end.addingTimeInterval(-60)) == "This auction has ended.")
        #expect(closed.endAnnouncement(at: end.addingTimeInterval(-60)) == "This auction has ended. Your bid was the highest.")
    }

    @Test func anOvertakenReReadIsAnsweredByTheReadThatOvertookIt() async throws {
        let server = FakeServer()
        server[bioframe] = HTTPResponse(status: 200, body: try fixture("auction-anon"))
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "20000103-0000-4000-8000-000000000103", currency: nil, counted: $0) }
        await page.loadIfNeeded()
        // The first re-read is held; a second one overtakes it and answers.
        server.hold(bioframe)
        let first = Task { await page.reloaded() }
        await server.waitForRequest(to: bioframe)
        while server.requests(to: bioframe).count < 2 { await Task.yield() }
        let second = Task { await page.reloaded() }
        while server.requests(to: bioframe).count < 3 { await Task.yield() }
        server.release(bioframe)
        let overtaken = await first.value
        let latest = await second.value
        #expect(latest != nil)
        #expect(overtaken == latest) // not nil: the listing that overtook it is the answer
    }

    // MARK: The request

    @Test func theAPISendsOnlyTheDocumentedFields() async throws {
        let server = FakeServer()
        let path = "\(bioframe)/bids"
        server[path] = HTTPResponse(status: 201, body: try fixture("auction-anon"))
        let session = await server.signedIn()
        try await BidsAPI(client: session.client).place(listingID: "20000103-0000-4000-8000-000000000103", amountCents: 5_712_000, currency: "USD")
        let body = try #require(server.bodies(to: path).first)
        #expect(body.count == 2)
        #expect(body["amountCents"] as? Int == 5_712_000)
        #expect(body["currency"] as? String == "USD")
        #expect(server.requests(to: path).first?.httpMethod == "POST")
    }
}

@MainActor @Suite struct BidAmountTests {
    @Test func bidsAreWholeUnitsAndACommaDecimalIsRefused() {
        #expect(Bidding.parse("57,120", currency: "USD", locale: us) == 5_712_000)
        #expect(Bidding.parse("57120", currency: "USD", locale: us) == 5_712_000)
        #expect(Bidding.parse("5,000", currency: "JPY", locale: us) == 5_000)
        #expect(Bidding.parse("57.000,00", currency: "EUR", locale: Locale(identifier: "de_DE")) == nil)
        for text in ["250,50", "250.50", "", "12a", "1,2345"] {
            #expect(Bidding.parse(text, currency: "USD", locale: us) == nil, "\(text)")
        }
    }
}

@Suite struct AuctionClockTests {
    @Test(arguments: [
        (2 * 86_400 + 3 * 3600 + 59, "2d 3h", "2 days 3 hours left"),
        (86_400 + 60, "1d 0h", "1 day left"),
        (4 * 3600 + 12 * 60 + 30, "4h 12m", "4 hours 12 minutes left"),
        (9 * 60 + 5, "9m 5s", "9 minutes left"),
        (60, "1m 0s", "1 minute left"),
        (42, "0m 42s", "Less than a minute left"),
        (0, "Ended", "Ended"),
        (-30, "Ended", "Ended"),
    ] as [(Int, String, String)])
    func timeLeftInWords(seconds: Int, text: String, spoken: String) {
        let clock = AuctionClock(endsAt: captured.addingTimeInterval(TimeInterval(seconds)), now: captured)
        #expect(clock.text == text) // as the website's `timeLeft`
        #expect(clock.spoken == spoken)
        #expect(clock.hasEnded == (seconds <= 0))
    }

    @Test func theSpokenValueChangesAtMostOnceAMinute() {
        // Sampled every second over an auction's last two hours: between two changes there is always a minute.
        let end = captured.addingTimeInterval(2 * 3600)
        var changes: [Int] = []
        var previous: String?
        for second in 0...(2 * 3600 + 5) {
            let spoken = AuctionClock(endsAt: end, now: captured.addingTimeInterval(TimeInterval(second))).spoken
            if let previous, previous != spoken, spoken != "Ended" { changes.append(second) }
            previous = spoken
        }
        #expect(changes.count == 120) // every minute, from 1 hour 59 minutes down to less than one
        #expect(zip(changes, changes.dropFirst()).allSatisfy { $1 - $0 >= 60 })
    }
}
