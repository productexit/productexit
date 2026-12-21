import Foundation
import Observation
import ProductExitKit

extension ListingSections.ActionArea {
    /// Bids are open to this visitor: the bidding panel is showing.
    public var isBidding: Bool { if case .bidding = offer { true } else { false } }
}

/// `POST /api/v1/listings/{id}/bids`.
@MainActor
public final class BidsAPI {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Only the documented fields. The answer (the listing as it now is) isn't used: the page reads itself again, in
    /// the visitor's display currency, before saying what happened.
    public func place(listingID: String, amountCents: Int64, currency: String) async throws {
        try await client.send(
            .post, "/api/v1/listings/\(ListingRoute(id: listingID).ref)/bids",
            body: Body(amountCents: amountCents, currency: currency)
        )
    }

    private struct Body: Encodable, Sendable {
        let amountCents: Int64
        let currency: String
    }
}

/// Bidding on a live auction: the minimum, the bid field, its confirmation and what came of it, and reading the
/// listing again every 15 seconds while it runs.
///
/// Everything it says comes from the server's answer: the minimum is `minNextBidCents` (the server's rule,
/// `AuctionRules.MinNextBid`, with the platform's settings), and the reserve is only met or not.
@MainActor
@Observable
public final class Bidding {
    public typealias Place = @MainActor (_ amountCents: Int64, _ currency: String) async throws -> Void
    /// Reads the listing again (with `view=0`) and returns it, or nil when that failed.
    public typealias Reload = @MainActor () async -> ListingDetail?
    public typealias Sleep = @Sendable (Duration) async throws -> Void

    /// The terms a bidder agrees to, as the website's `BuyerAcknowledgement` words them. "Terms" opens them.
    public static let acknowledgement =
        "I understand the figures are provided by the seller and I'll do my own due diligence. I agree to the Terms."
    /// Under the button, as on the website.
    public static let notes = "Bids are binding. A bid in the last 10 minutes extends the auction so everyone can respond."
    public static let pollInterval = Duration.seconds(15)

    public private(set) var listing: ListingDetail
    /// Whole units of the listing's currency. Empty bids the minimum, as on the website.
    public var amountText = "" { didSet { if amountText != oldValue { fieldError = nil } } }
    public var acknowledged = false { didSet { if acknowledged { acknowledgementError = nil } } }
    /// What is wrong with the amount.
    public private(set) var fieldError: String?
    public private(set) var acknowledgementError: String?
    /// Why the bid as a whole was refused, or that nobody knows yet whether it went through.
    public private(set) var formError: String?
    /// A refusal for `BUYER_REQUIREMENTS_NOT_MET` or `IDENTITY_REQUIRED`: the server's message and what would fix it.
    /// `formError` stays nil then.
    public private(set) var requirements: Requirements?
    /// What came of the last bid, once the listing was read again.
    public private(set) var result: String?
    /// Waiting for the person to confirm this bid.
    public private(set) var confirming: Confirmation?
    public private(set) var isPlacing = false

    public struct Confirmation: Hashable, Sendable {
        public let amountCents: Int64
        /// "Place a bid of $57,120?"
        public let title: String
        public let message: String
    }

    @ObservationIgnored private let now: () -> Date
    @ObservationIgnored private let format: Format
    @ObservationIgnored private let send: Place
    @ObservationIgnored private let reload: Reload
    @ObservationIgnored private let sleep: Sleep
    /// A bid whose answer was lost and that the listing hasn't shown yet.
    @ObservationIgnored private var unconfirmed: Int64?

    public init(
        listing: ListingDetail, now: @escaping () -> Date = Date.init, locale: Locale = .current, timeZone: TimeZone = .current,
        place: @escaping Place, reload: @escaping Reload, sleep: @escaping Sleep = { try await Task.sleep(for: $0) }
    ) {
        self.listing = listing
        self.now = now
        format = Format(currency: listing.currency, locale: locale, timeZone: timeZone)
        let formatter = NumberFormatter()
        formatter.locale = locale
        formatter.numberStyle = .currency
        formatter.currencyCode = listing.currency
        currencySymbol = formatter.currencySymbol ?? listing.currency
        send = place
        self.reload = reload
        self.sleep = sleep
    }

    public convenience init(listing: ListingDetail, api: BidsAPI, reload: @escaping Reload) {
        let id = listing.id
        self.init(listing: listing, place: { try await api.place(listingID: id, amountCents: $0, currency: $1) }, reload: reload)
    }

    // MARK: What it shows

    private var auction: AuctionDetail? { listing.auction }

    /// The server's minimum for the next bid.
    public var minimumNextBid: Int64 { auction?.minNextBidCents ?? 0 }
    /// "Minimum bid $57,120".
    public var minimumText: String { "Minimum bid \(money(minimumNextBid))" }
    /// The minimum in whole units, as the field's placeholder: "57,120".
    public var placeholder: String { Self.wholeUnits(minimumNextBid, currency: listing.currency, locale: format.locale) }
    /// The currency's symbol, before the field. Worked out once: a listing's currency doesn't change.
    public let currencySymbol: String

    public var viewerStatus: AuctionDetail.ViewerStatus { auction?.viewerStatus ?? .notBidding }

    /// How the viewer's bid is doing, as the website says it.
    public var standing: String? {
        switch viewerStatus {
        case .leading: isLive ? "You're the highest bidder." : "Your bid was the highest."
        case .outbid: isLive ? "You've been outbid." : nil
        case .notBidding, .unknown: nil
        }
    }

    /// Taking bids: open on the server, published, and before its end by this phone's clock.
    public var isLive: Bool { isLive(at: now()) }

    /// The same at `date`, for a view's clock: the form goes in the second the countdown says "Ended".
    public func isLive(at date: Date) -> Bool {
        guard serverOpen else { return false }
        return auction?.endsAt.map { $0 > date } ?? false
    }

    /// Past its end by `date`, while the server still takes bids: a last-second bid may have moved the end on, and the
    /// next read says.
    public func isClosing(at date: Date) -> Bool {
        guard serverOpen, let end = auction?.endsAt else { return false }
        return end <= date
    }

    /// The countdown box once bids aren't taken at `date`.
    public func endedText(at date: Date) -> String {
        isClosing(at: date) ? "This auction is closing." : Self.ended
    }

    /// What VoiceOver hears when bidding stops: the end and the viewer's standing, together.
    public func endAnnouncement(at date: Date) -> String {
        [endedText(at: date), standing].compactMap(\.self).joined(separator: " ")
    }

    /// What the server said when it was last read: open and published. Polling follows this, not the phone's clock,
    /// so a bid at the end that moved the end on is seen.
    private var serverOpen: Bool { auction?.open == true && listing.status == .published }

    public var clock: AuctionClock? { clock(at: now()) }

    public func clock(at date: Date) -> AuctionClock? { auction?.endsAt.map { AuctionClock(endsAt: $0, now: date) } }

    /// "Ends December 23, 2026 at 9:24 AM".
    public var ends: String? { auction?.endsAt.map { "Ends \(format.dateTime($0))" } }

    // MARK: Bidding

    /// Checks the amount and the acknowledgement, and asks for confirmation.
    /// - Returns: whether `confirming` is set.
    @discardableResult
    public func review() -> Bool {
        guard !isPlacing else { return false }
        formError = nil
        requirements = nil
        result = nil
        guard isLive else {
            formError = Self.ended
            return false
        }
        let amount: Int64
        if amountText.trimmingCharacters(in: .whitespaces).isEmpty {
            amount = minimumNextBid
        } else if let typed = Self.parse(amountText, currency: listing.currency, locale: format.locale) {
            amount = typed
        } else {
            fieldError = "Enter a whole amount, like \(placeholder)."
            return false
        }
        if amount < minimumNextBid {
            fieldError = "Bids must be at least \(money(minimumNextBid))."
            return false
        }
        guard acknowledged else {
            acknowledgementError = "Tick the box to confirm before bidding."
            return false
        }
        confirming = Confirmation(amountCents: amount, title: "Place a bid of \(money(amount))?", message: Self.notes)
        return true
    }

    public func cancelReview() { confirming = nil }

    /// Places the bid they confirmed.
    public func confirm() async {
        guard let confirming else { return }
        self.confirming = nil
        await place(amountCents: confirming.amountCents)
    }

    /// Sends one bid, then reads the listing again before saying what happened. A second call while one is being
    /// sent sends nothing, and a bid whose answer was lost is never sent again by itself.
    public func place(amountCents: Int64) async {
        guard !isPlacing else { return }
        guard isLive else {
            formError = Self.ended
            return
        }
        isPlacing = true
        defer { isPlacing = false }
        formError = nil
        fieldError = nil
        requirements = nil
        result = nil
        unconfirmed = nil
        let endsBefore = auction?.endsAt
        let amount = money(amountCents)
        do {
            try await send(amountCents, listing.currency)
        } catch is CancellationError {
            // It may have gone before the request was dropped: the listing tells.
            lost(amountCents, fresh: await read(), endsBefore: endsBefore)
            return
        } catch let error as APIError {
            let fresh = await read()
            let code = error.code ?? .unknown
            if code == Self.bidTooLow, let fresh, Self.hasViewerBid(amountCents, in: fresh) {
                // A retry of a bid that had landed.
                result = "Your bid of \(amount) was already placed. \(fresh.auction?.viewerStatus == .leading ? "It's the highest." : "Someone has since bid more.")"
                amountText = ""
                return
            }
            // No answer, or one that says nothing about the bid: the listing tells.
            let unanswered = error.isNetwork || error.status.map { $0 >= 500 } ?? (error.response == nil)
            if unanswered {
                lost(amountCents, fresh: fresh, endsBefore: endsBefore)
                return
            }
            if let missing = Requirements(error: error) {
                requirements = missing
                return
            }
            switch code {
            case Self.bidTooLow, Self.currencyMismatch, .validationFailed: fieldError = error.message
            default: formError = error.message
            }
            return
        } catch {
            formError = error.userMessage
            _ = await read()
            return
        }
        let fresh = await read()
        amountText = ""
        result = placed(amount, in: fresh ?? listing, endsBefore: endsBefore)
    }

    /// The page has the listing as it now is: after a reload, a poll or another person signing in.
    public func update(_ fresh: ListingDetail) {
        listing = fresh
        // A read that worked is the answer to a bid whose answer was lost: it's there, or it isn't.
        if let cents = unconfirmed {
            unconfirmed = nil
            lost(cents, fresh: fresh, endsBefore: nil)
        }
    }

    /// Someone else signed in, or out: what came of the last person's bid isn't theirs to see. What is typed stays,
    /// so signing in to bid keeps the amount.
    public func personChanged() {
        result = nil
        formError = nil
        fieldError = nil
        requirements = nil
        confirming = nil
        unconfirmed = nil
    }

    /// Reads the listing again every 15 seconds while the server says the auction is open, and once more as soon as
    /// this phone's clock reaches its end, so a bid at the end that moved it on is seen. Run it from the view's `.task`
    /// while the app is active: it stops when the task is cancelled (the screen went, or the app left the foreground)
    /// and when the server says the auction is closed.
    public func poll(every interval: Duration = Bidding.pollInterval) async {
        while serverOpen, !Task.isCancelled {
            var wait = interval
            if let end = auction?.endsAt {
                let left = end.timeIntervalSince(now())
                if left > 0, left < Double(interval.components.seconds) {
                    wait = .milliseconds(Int64((left * 1000).rounded(.up)))
                }
            }
            do { try await sleep(wait) } catch { return }
            guard !Task.isCancelled else { return }
            _ = await read()
        }
    }

    // MARK: Plumbing

    private static let ended = "This auction has ended."
    private static let bidTooLow: APIErrorCode = "BID_TOO_LOW"
    private static let currencyMismatch: APIErrorCode = "CURRENCY_MISMATCH"

    private func read() async -> ListingDetail? {
        guard let fresh = await reload() else { return nil }
        update(fresh)
        return fresh
    }

    /// The answer never came, or wasn't readable: the listing says whether the bid is there.
    private func lost(_ cents: Int64, fresh: ListingDetail?, endsBefore: Date?) {
        let amount = money(cents)
        guard let fresh else {
            unconfirmed = cents
            formError = "We couldn't tell whether your bid of \(amount) went through. We'll check when the connection is back."
            return
        }
        if Self.hasViewerBid(cents, in: fresh) {
            amountText = ""
            formError = nil
            result = placed(amount, in: fresh, endsBefore: endsBefore)
        } else {
            formError = "Your bid of \(amount) didn't go through. Try again."
        }
    }

    private func placed(_ amount: String, in fresh: ListingDetail, endsBefore: Date?) -> String {
        var text = fresh.auction?.viewerStatus == .outbid
            ? "Your bid of \(amount) was placed, but someone has since bid more."
            : "Your bid of \(amount) is the highest."
        if let before = endsBefore, let after = fresh.auction?.endsAt, after > before {
            text += " The auction now ends \(format.dateTime(after))."
        }
        return text
    }

    private static func hasViewerBid(_ cents: Int64, in listing: ListingDetail) -> Bool {
        listing.auction?.bids.contains { $0.isViewer && $0.amountCents == cents } == true
    }

    private func money(_ cents: Int64) -> String { format.money(cents) }

    /// Whole units of the currency, digits and grouping only, without floating point. Nil for anything else.
    static func parse(_ text: String, currency: String, locale: Locale) -> Int64? {
        let separators = Set([",", locale.groupingSeparator ?? ",", "\u{00A0}", "\u{202F}", " "].joined())
        let digits = text.trimmingCharacters(in: .whitespaces).filter { !separators.contains($0) }
        guard !digits.isEmpty, digits.count <= 12, digits.allSatisfy({ $0.isASCII && $0.isNumber }), let units = Int64(digits) else {
            return nil
        }
        let unit = (0..<Money.fractionDigits(currency)).reduce(Int64(1)) { value, _ in value * 10 }
        return units * unit
    }

    static func wholeUnits(_ cents: Int64, currency: String, locale: Locale) -> String {
        let unit = (0..<Money.fractionDigits(currency)).reduce(Int64(1)) { value, _ in value * 10 }
        // Rounded up, so the placeholder is never below the minimum.
        return ((cents + unit - 1) / unit).formatted(.number.locale(locale))
    }
}
