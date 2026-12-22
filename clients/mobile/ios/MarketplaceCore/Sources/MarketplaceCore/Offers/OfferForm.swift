import Foundation
import Observation
import ProductExitKit

// Making an offer, countering one, and answering the seller's. Every action guards against a second tap, and an
// answer that may have been lost is checked against the server before anything can be sent again.

/// Reads where the negotiation stands now, from the server. Nil when that read failed: a page that kept what it showed
/// must never be taken for an answer.
public typealias OfferRecheck = @MainActor () async -> OfferStanding?
/// Something changed on the server: the screen around it should read itself again.
public typealias OfferChanged = @MainActor () async -> Void

// MARK: Amounts

/// An amount typed in a currency, read as whole minor units with no floating point.
public enum AmountText {
    /// "120,000" or "120000.50" in `currency` is 12000000 or 12000050 cents. Nil when it isn't an amount: more
    /// minor digits than the currency has, letters, two decimal separators, or too large.
    public static func cents(_ text: String, currency: String, locale: Locale = .current) -> Int64? {
        let decimal = locale.decimalSeparator ?? "."
        let grouping: Set<Character> = Set([",", ".", " ", "'", "\u{00A0}", "\u{202F}"] + (locale.groupingSeparator.map { Array($0) } ?? []))
            .subtracting(decimal)
        var trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard Self.groupsAreSound(trimmed, decimal: decimal, grouping: grouping) else { return nil }
        trimmed.removeAll { grouping.contains($0) }
        let parts = trimmed.split(separator: Character(decimal), omittingEmptySubsequences: false)
        guard (1...2).contains(parts.count), let whole = parts.first, !whole.isEmpty else { return nil }
        let fraction = parts.count == 2 ? parts[1] : ""
        let digits = Money.fractionDigits(currency.uppercased())
        guard fraction.count <= digits, (whole + fraction).allSatisfy({ $0.isASCII && $0.isNumber }) else { return nil }
        let padded = fraction + String(repeating: "0", count: digits - fraction.count)
        var cents: Int64 = 0
        for character in whole + padded {
            let (times, overflow) = cents.multipliedReportingOverflow(by: 10)
            let (sum, overflow2) = times.addingReportingOverflow(Int64(character.wholeNumberValue ?? 0))
            guard !overflow, !overflow2 else { return nil }
            cents = sum
        }
        return cents
    }

    /// A separator before the decimal point must sit between groups of digits: one to three first, two or three in the
    /// middle (Indian grouping), and three last. So "250,50", which means 250.50 where the comma is the decimal
    /// separator, is refused where it is not, instead of being read as 25,050.
    private static func groupsAreSound(_ text: String, decimal: String, grouping: Set<Character>) -> Bool {
        let whole = text.split(separator: Character(decimal), maxSplits: 1, omittingEmptySubsequences: false).first ?? ""
        let groups = whole.split(omittingEmptySubsequences: false) { grouping.contains($0) }
        guard groups.count > 1 else { return true }
        return groups.enumerated().allSatisfy { index, group in
            switch index {
            case 0: (1...3).contains(group.count)
            case groups.count - 1: group.count == 3
            default: (2...3).contains(group.count)
            }
        }
    }

    /// `cents` as an editable amount: "132,000", with the minor digits only when there are some.
    public static func text(_ cents: Int64, currency: String, locale: Locale = .current) -> String {
        let digits = Money.fractionDigits(currency.uppercased())
        let unit = (0..<digits).reduce(Int64(1)) { value, _ in value * 10 }
        let whole = (cents / unit).formatted(.number.locale(locale))
        let fraction = cents % unit
        guard fraction != 0 else { return whole }
        let minor = String(fraction)
        return whole + (locale.decimalSeparator ?? ".") + String(repeating: "0", count: digits - minor.count) + minor
    }
}

/// How a form ended, for the screen behind its sheet: a reload may close the sheet before anyone reads it there.
public struct OfferFormNote: Equatable, Sendable {
    public let text: String
    public let isProblem: Bool

    public init(text: String, isProblem: Bool) {
        self.text = text
        self.isProblem = isProblem
    }
}

func formNote(sent: Bool, success: String, requirements: Requirements?, notice: String?) -> OfferFormNote? {
    if sent { return OfferFormNote(text: success, isProblem: false) }
    if let text = requirements?.message ?? notice { return OfferFormNote(text: text, isProblem: true) }
    return nil
}

// MARK: Where a refusal goes

/// Which part of a form the server's refusal is about.
public enum OfferField: Hashable, Sendable {
    case amount, message, saleType, acknowledgement, inspection, support, termsNote, expiry
    /// The whole form.
    case form

    /// Top to bottom, as the forms lay them out: the first wrong one gets the focus.
    static let order: [OfferField] = [.amount, .saleType, .inspection, .support, .message, .termsNote, .expiry, .acknowledgement]
}

/// The first field with a problem, in the order the form shows them.
func firstProblem(in problems: [OfferField: String]) -> OfferField? {
    OfferField.order.first { problems[$0] != nil }
}

/// "That's $15.": an amount as it will be read, under the field while it is typed. Nil when it can't be read.
func amountPreview(_ text: String, currency: String, locale: Locale) -> String? {
    AmountText.cents(text, currency: currency, locale: locale).map {
        "That's \(Money(cents: $0, currency: currency).formatted(trimZeroFraction: true, locale: locale))."
    }
}

enum OfferRefusal {
    /// The server names no field, so a validation's own words say which one it is.
    static func field(_ error: any Error) -> OfferField {
        guard let response = (error as? APIError)?.response else { return .form }
        let text = response.message
        switch response.code.rawValue {
        case "CURRENCY_MISMATCH": return .amount
        case "OBJECTIONABLE_CONTENT": return .message
        case APIErrorCode.validationFailed.rawValue:
            let fields: [(prefix: String, field: OfferField)] = [
                ("Offer must be", .amount), ("The amount", .amount), ("Price must be", .amount),
                ("Message", .message), ("Terms note", .termsNote), ("Choose an asset sale", .saleType),
                ("The inspection period", .inspection), ("Post-sale support", .support), ("An offer can stay open", .expiry),
            ]
            return fields.first { text.hasPrefix($0.prefix) }?.field ?? .form
        case APIErrorCode.conflict.rawValue:
            return text.hasPrefix("This seller doesn't accept") ? .saleType : .form
        default:
            return .form
        }
    }

    /// What to say: the server's message, except where the app has its own words.
    static func text(_ error: any Error) -> String {
        error.code == .membershipRequired ? ProMembership.required : error.userMessage
    }
}

// MARK: Making an offer

/// "Make an offer" or "Buy at asking price" on a listing: an amount in the listing's currency, a note, how they'd like
/// to buy it when the seller takes both, and the acknowledgement the website asks for.
@MainActor
@Observable
public final class OfferForm {
    public enum Kind: Sendable { case offer, askingPrice }

    public enum Status: Equatable, Sendable {
        case editing
        case sending
        /// The answer was lost: reading the listing to see whether the offer arrived.
        case checking
        /// It arrived.
        case sent
        /// Nobody can tell yet whether it arrived. Nothing can be sent until `checkAgain` finds out.
        case unconfirmed
    }

    public static let maxMessage = 2000
    /// The words beside the box, as the website's `BuyerAcknowledgement`. "Terms" opens the Terms.
    public static let acknowledgement =
        "I understand the figures are provided by the seller and I'll do my own due diligence. I agree to the Terms."

    public let kind: Kind
    public let currency: String
    public let askingPriceCents: Int64
    /// As the page shows it: what the NDA lets them see.
    public let listingName: String
    /// Offered as a choice only when the seller takes both.
    public let saleTypes: [SaleType]

    public var amountText: String { didSet { if amountText != oldValue { problems[.amount] = nil } } }
    public var message = "" { didSet { if message != oldValue { problems[.message] = nil } } }
    public var saleType: SaleType { didSet { problems[.saleType] = nil } }
    public var acknowledged = false { didSet { problems[.acknowledgement] = nil } }

    public private(set) var status = Status.editing
    public private(set) var problems: [OfferField: String] = [:]
    /// Refused for `BUYER_REQUIREMENTS_NOT_MET` or `IDENTITY_REQUIRED`: the server's words and what would fix it, in
    /// place of the form's notice.
    public private(set) var requirements: Requirements?
    /// The last refusal that reloaded the page.
    private var reloadedRefusal: String?

    @ObservationIgnored private let locale: Locale
    @ObservationIgnored private let initialAmount: String
    @ObservationIgnored private let send: @MainActor (MakeOfferRequest) async throws -> OfferRef
    @ObservationIgnored private let recheck: OfferRecheck
    @ObservationIgnored private let changed: OfferChanged

    public init(
        listing: ListingDetail, kind: Kind = .offer, locale: Locale = .current,
        send: @escaping @MainActor (MakeOfferRequest) async throws -> OfferRef,
        recheck: @escaping OfferRecheck, changed: @escaping OfferChanged
    ) {
        self.kind = kind
        currency = listing.currency
        askingPriceCents = listing.askingPriceCents
        listingName = ListingSections.title(of: listing, format: Format(currency: listing.currency, locale: locale, timeZone: .current))
        let types = listing.saleTypesAccepted.filter { $0 != .unknown }
        saleTypes = types.count > 1 ? types : []
        saleType = types.count == 1 ? types[0] : .asset
        self.locale = locale
        initialAmount = AmountText.text(listing.askingPriceCents, currency: listing.currency, locale: locale)
        amountText = initialAmount
        self.send = send
        self.recheck = recheck
        self.changed = changed
    }

    public convenience init(
        listing: ListingDetail, kind: Kind = .offer, api: OffersAPI, recheck: @escaping OfferRecheck, changed: @escaping OfferChanged
    ) {
        let id = listing.id
        self.init(listing: listing, kind: kind, send: { try await api.make(listingID: id, $0) }, recheck: recheck, changed: changed)
    }

    public var title: String { kind == .askingPrice ? "Buy at asking price" : "Make an offer" }

    /// The asking price, or what they typed.
    public var amountCents: Int64? {
        kind == .askingPrice ? askingPriceCents : AmountText.cents(amountText, currency: currency, locale: locale)
    }

    public var askingPrice: String { Money(cents: askingPriceCents, currency: currency).formatted(trimZeroFraction: true, locale: locale) }

    /// "Offer $132,000" or "Send offer".
    public var sendTitle: String { kind == .askingPrice ? "Offer \(askingPrice)" : "Send offer" }

    /// What goes wrong with the whole form.
    public var notice: String? { problems[.form] }

    /// How it ended, for the page behind the sheet. Nil while nothing has, or when the problem is a field's own.
    public var note: OfferFormNote? {
        formNote(sent: status == .sent, success: "Your offer is with the seller.", requirements: requirements, notice: notice ?? reloadedRefusal)
    }

    /// What they typed, as it will be read.
    public var amountPreview: String? { kind == .offer ? MarketplaceCore.amountPreview(amountText, currency: currency, locale: locale) : nil }
    /// Where the focus goes after a refusal.
    public var firstProblem: OfferField? { MarketplaceCore.firstProblem(in: problems) }

    /// What the person agrees to before it is sent, with the amount in words. Nil while a field is wrong: `submit` says which.
    public func confirmation() -> (title: String, message: String)? {
        guard let request = validated(marking: false) else { return nil }
        let money = Money(cents: request.amountCents, currency: currency).formatted(trimZeroFraction: true, locale: locale)
        let words = amountInWords(request.amountCents, currency: currency, locale: locale)
        let after = "The seller can accept, decline or counter it."
        return switch kind {
        case .offer: ("Send an offer of \(money)?", "You offer \(words) for \(listingName). \(after)")
        case .askingPrice: ("Offer the asking price of \(money)?", "You offer the full asking price, \(words), for \(listingName). \(after)")
        }
    }

    public var isWorking: Bool { status == .sending || status == .checking }

    /// Closing would lose what they typed.
    public var hasEntries: Bool {
        guard status == .editing || status == .unconfirmed else { return false }
        return !message.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || (kind == .offer && amountText != initialAmount)
    }

    /// - Returns: whether the offer is with the seller.
    @discardableResult
    public func submit() async -> Bool {
        guard status == .editing else { return status == .sent }
        guard let request = validated(marking: true) else { return false }
        status = .sending
        do {
            _ = try await send(request)
            status = .sent
            await changed()
        } catch {
            // Cancelled once sent: like a lost answer, it may have arrived.
            if error is CancellationError || error.mayHaveWorked {
                await confirm()
            } else {
                status = .editing
                if let missing = Requirements(error: error) {
                    requirements = missing
                } else {
                    problems[OfferRefusal.field(error)] = OfferRefusal.text(error)
                }
                // A refusal that reloads the page may close the sheet, so it is the note too, whatever field shows it.
                if error.code != .validationFailed { reloadedRefusal = OfferRefusal.text(error) }
                // Refused because the listing changed under them: the page shows how it is now.
                if error.code != .validationFailed { await changed() }
            }
        }
        return status == .sent
    }

    /// While unconfirmed: reads the listing again to find out whether the offer arrived.
    public func checkAgain() async {
        guard status == .unconfirmed else { return }
        await confirm()
    }

    /// The re-read is the screen's own refresh: nothing more to reload after it.
    private func confirm() async {
        status = .checking
        guard let standing = await recheck() else {
            status = .unconfirmed
            problems[.form] = "We couldn't tell whether your offer reached the seller. Check again before sending another."
            return
        }
        if standing.pendingOfferID != nil || standing.dealID != nil {
            problems[.form] = nil
            status = .sent
        } else {
            status = .editing
            problems[.form] = "Your offer didn't reach the seller. You can send it again."
        }
    }

    private func validated(marking: Bool) -> MakeOfferRequest? {
        var problems: [OfferField: String] = [:]
        let amount = amountCents
        if kind == .offer {
            if amount == nil {
                problems[.amount] = "Enter an amount in \(currency)."
            } else if let amount, amount < 100 {
                problems[.amount] = "Offer at least \(Money(cents: 100, currency: currency).formatted(trimZeroFraction: true, locale: locale))."
            }
        }
        let note = message.trimmingCharacters(in: .whitespacesAndNewlines)
        // The server counts Unicode scalars.
        if note.unicodeScalars.count > Self.maxMessage { problems[.message] = "Use at most \(Self.maxMessage.formatted()) characters." }
        if !saleTypes.isEmpty, !saleTypes.contains(saleType) { problems[.saleType] = "Choose an asset sale or a share sale." }
        if !acknowledged { problems[.acknowledgement] = "Tick this to send your offer." }
        if marking {
            self.problems = problems
            requirements = nil
            reloadedRefusal = nil
        }
        guard problems.isEmpty, let amount else { return nil }
        return MakeOfferRequest(amountCents: amount, message: note, currency: currency, saleType: saleType == .share ? .share : nil)
    }
}

// MARK: Countering

/// A counter-offer to the seller's: a price, optionally the inspection period and post-sale support, a note, terms,
/// and how long it stays open. Leave a term blank to keep the listing's own.
@MainActor
@Observable
public final class CounterForm {
    public enum Status: Equatable, Sendable { case editing, sending, checking, sent, unconfirmed }

    public static let maxText = 2000
    /// Escrow.com's cap on the inspection period.
    public static let maxInspectionDays = 30
    public static let supportRange = 0...365
    public static let expiryRange = 1...30

    public let offerID: String
    public let currency: String
    /// The price on the table now.
    public let currentCents: Int64
    /// The platform's shortest inspection period: the listing's `inspectionDays`, or the website's 7 without a listing.
    public let minInspectionDays: Int

    public var amountText: String { didSet { if amountText != oldValue { problems[.amount] = nil } } }
    public var inspectionText = "" { didSet { if inspectionText != oldValue { problems[.inspection] = nil } } }
    public var supportText = "" { didSet { if supportText != oldValue { problems[.support] = nil } } }
    public var message = "" { didSet { if message != oldValue { problems[.message] = nil } } }
    public var termsNote = "" { didSet { if termsNote != oldValue { problems[.termsNote] = nil } } }
    public var expiresText = "7" { didSet { if expiresText != oldValue { problems[.expiry] = nil } } }

    public private(set) var status = Status.editing
    public private(set) var problems: [OfferField: String] = [:]
    /// Refused for `BUYER_REQUIREMENTS_NOT_MET` or `IDENTITY_REQUIRED`: the server's words and what would fix it, in
    /// place of the form's notice.
    public private(set) var requirements: Requirements?
    /// The last refusal that reloaded the page.
    private var reloadedRefusal: String?

    @ObservationIgnored private let locale: Locale
    @ObservationIgnored private let initialAmount: String
    /// What the last send carried, for "Check again".
    @ObservationIgnored private var sentRequest: CounterRequest?
    @ObservationIgnored private let send: @MainActor (CounterRequest) async throws -> OfferRef
    @ObservationIgnored private let recheck: OfferRecheck
    @ObservationIgnored private let changed: OfferChanged

    public init(
        offerID: String, currentCents: Int64, currency: String, minInspectionDays: Int = 7, locale: Locale = .current,
        send: @escaping @MainActor (CounterRequest) async throws -> OfferRef,
        recheck: @escaping OfferRecheck, changed: @escaping OfferChanged
    ) {
        self.offerID = offerID
        self.minInspectionDays = min(max(1, minInspectionDays), Self.maxInspectionDays)
        self.currentCents = currentCents
        self.currency = currency
        self.locale = locale
        initialAmount = AmountText.text(currentCents, currency: currency, locale: locale)
        amountText = initialAmount
        self.send = send
        self.recheck = recheck
        self.changed = changed
    }

    public convenience init(
        offerID: String, currentCents: Int64, currency: String, minInspectionDays: Int = 7, api: OffersAPI,
        recheck: @escaping OfferRecheck, changed: @escaping OfferChanged
    ) {
        self.init(
            offerID: offerID, currentCents: currentCents, currency: currency, minInspectionDays: minInspectionDays,
            send: { try await api.counter(offerID: offerID, $0) }, recheck: recheck, changed: changed
        )
    }

    public var current: String { Money(cents: currentCents, currency: currency).formatted(trimZeroFraction: true, locale: locale) }
    public var notice: String? { problems[.form] }
    /// How it ended, for the screen behind the sheet. Nil while nothing has, or when the problem is a field's own.
    public var note: OfferFormNote? {
        formNote(sent: status == .sent, success: "Your counter-offer is with the seller.", requirements: requirements, notice: notice ?? reloadedRefusal)
    }

    /// What they typed, as it will be read.
    public var amountPreview: String? { MarketplaceCore.amountPreview(amountText, currency: currency, locale: locale) }
    /// Where the focus goes after a refusal.
    public var firstProblem: OfferField? { MarketplaceCore.firstProblem(in: problems) }
    /// "7 to 30. Blank keeps the listing's own."
    public var inspectionHint: String { "\(minInspectionDays) to \(Self.maxInspectionDays). Blank keeps the listing's own." }
    public var isWorking: Bool { status == .sending || status == .checking }

    public var hasEntries: Bool {
        guard status == .editing || status == .unconfirmed else { return false }
        return amountText != initialAmount || !inspectionText.isEmpty || !supportText.isEmpty || expiresText != "7"
            || !message.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !termsNote.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    /// What the person agrees to before it is sent, with the amount in words. Nil while a field is wrong: `submit`
    /// says which.
    public func confirmation() -> (title: String, message: String)? {
        guard let request = validated(marking: false) else { return nil }
        let amount = amountInWords(request.amountCents, currency: currency, locale: locale)
        let open = request.expiresInDays.map { "It stays open for \($0) \($0 == 1 ? "day" : "days")." } ?? ""
        return ("Counter with \(Money(cents: request.amountCents, currency: currency).formatted(trimZeroFraction: true, locale: locale))?",
                "You propose \(amount) instead of \(current). \(open)".trimmingCharacters(in: .whitespaces))
    }

    /// - Returns: whether the counter-offer is with the seller.
    @discardableResult
    public func submit() async -> Bool {
        guard status == .editing else { return status == .sent }
        guard let request = validated(marking: true) else { return false }
        status = .sending
        sentRequest = request
        do {
            _ = try await send(request)
            status = .sent
            await changed()
        } catch {
            if error is CancellationError || error.mayHaveWorked {
                await confirm(request)
            } else {
                status = .editing
                if let missing = Requirements(error: error) {
                    requirements = missing
                } else {
                    problems[OfferRefusal.field(error)] = OfferRefusal.text(error)
                }
                // A refusal that reloads the page may close the sheet, so it is the note too, whatever field shows it.
                if error.code != .validationFailed { reloadedRefusal = OfferRefusal.text(error) }
                if error.code != .validationFailed { await changed() }
            }
        }
        return status == .sent
    }

    /// While unconfirmed: checks for the counter-offer that was sent, whatever has been typed since.
    public func checkAgain() async {
        guard status == .unconfirmed, let sentRequest else { return }
        await confirm(sentRequest)
    }

    /// The re-read is the screen's own refresh: nothing more to reload after it.
    private func confirm(_ request: CounterRequest) async {
        status = .checking
        guard let standing = await recheck() else {
            status = .unconfirmed
            problems[.form] = "We couldn't tell whether your counter-offer reached the seller. Check again before sending another."
            return
        }
        if standing.pendingOfferID == offerID {
            status = .editing
            problems[.form] = "Your counter-offer didn't reach the seller. You can send it again."
        } else if standing.pendingOfferID != nil, standing.awaiting == .seller, standing.amountCents == request.amountCents {
            problems[.form] = nil
            status = .sent
        } else {
            // Answered, withdrawn or expired meanwhile, or another counter: it can't be sent as it was.
            status = .editing
            problems[.form] = "This negotiation has changed. Close this and look at where it stands."
        }
    }

    private func validated(marking: Bool) -> CounterRequest? {
        var found: [OfferField: String] = [:]
        let amount = AmountText.cents(amountText, currency: currency, locale: locale)
        if amount == nil {
            found[.amount] = "Enter an amount in \(currency)."
        } else if let amount, amount < 100 {
            found[.amount] = "Offer at least \(Money(cents: 100, currency: currency).formatted(trimZeroFraction: true, locale: locale))."
        }
        let inspection = Self.optionalDays(inspectionText, in: minInspectionDays...Self.maxInspectionDays)
        if inspection == .invalid { found[.inspection] = "Enter \(minInspectionDays) to \(Self.maxInspectionDays) days, or leave it blank." }
        let support = Self.optionalDays(supportText, in: Self.supportRange)
        if support == .invalid { found[.support] = "Enter 0 to 365 days, or leave it blank." }
        let expires = Self.optionalDays(expiresText, in: Self.expiryRange)
        if expires == .invalid || expires == .blank { found[.expiry] = "Enter 1 to 30 days." }
        let note = message.trimmingCharacters(in: .whitespacesAndNewlines)
        let terms = termsNote.trimmingCharacters(in: .whitespacesAndNewlines)
        if note.unicodeScalars.count > Self.maxText { found[.message] = "Use at most \(Self.maxText.formatted()) characters." }
        if terms.unicodeScalars.count > Self.maxText { found[.termsNote] = "Use at most \(Self.maxText.formatted()) characters." }
        if marking {
            problems = found
            requirements = nil
            reloadedRefusal = nil
        }
        guard found.isEmpty, let amount else { return nil }
        return CounterRequest(
            amountCents: amount, inspectionDays: inspection.value, supportDays: support.value,
            message: note, termsNote: terms, expiresInDays: expires.value
        )
    }

    private enum Days: Equatable {
        case blank, invalid, days(Int)
        var value: Int? { if case .days(let n) = self { n } else { nil } }
    }

    private static func optionalDays(_ text: String, in range: ClosedRange<Int>) -> Days {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { return .blank }
        guard trimmed.allSatisfy({ $0.isASCII && $0.isNumber }), let n = Int(trimmed), range.contains(n) else { return .invalid }
        return .days(n)
    }
}

// MARK: Answering

/// The buyer's answers to their pending offer: withdraw it while it waits for the seller, and accept, counter or
/// decline when the seller has countered. Only the side the offer awaits can answer it, so those appear only then.
@MainActor
@Observable
public final class OfferResponse {
    public enum Action: Hashable, Sendable { case accept, decline, withdraw }

    public let offerID: String
    public let amountCents: Int64
    public let currency: String
    public let awaiting: OfferSide

    /// What they are doing now.
    public private(set) var working: Action?
    public private(set) var notice: String?
    /// Refused for `BUYER_REQUIREMENTS_NOT_MET` or `IDENTITY_REQUIRED`: shown in place of `notice`.
    public private(set) var requirements: Requirements?
    /// Nothing can be done until `checkAgain` finds out whether the last action happened.
    public private(set) var isUnconfirmed = false
    /// What happened, once it did.
    public private(set) var done: Action?
    /// The deal that accepting opened.
    public private(set) var dealID: String?
    /// Its room on the website, until the app has deal rooms.
    public var dealPath: String? { dealID.map { "/deals/\($0)" } }

    @ObservationIgnored private let locale: Locale
    @ObservationIgnored private let perform: @MainActor (Action) async throws -> String?
    @ObservationIgnored private let recheck: OfferRecheck
    @ObservationIgnored private let changed: OfferChanged
    @ObservationIgnored private var lastAction: Action?

    /// - Parameter perform: does it; accepting returns the deal's id.
    public init(
        offerID: String, amountCents: Int64, currency: String, awaiting: OfferSide, locale: Locale = .current,
        perform: @escaping @MainActor (Action) async throws -> String?,
        recheck: @escaping OfferRecheck, changed: @escaping OfferChanged
    ) {
        self.offerID = offerID
        self.amountCents = amountCents
        self.currency = currency
        self.awaiting = awaiting
        self.locale = locale
        self.perform = perform
        self.recheck = recheck
        self.changed = changed
    }

    public convenience init(
        offerID: String, amountCents: Int64, currency: String, awaiting: OfferSide, api: OffersAPI,
        recheck: @escaping OfferRecheck, changed: @escaping OfferChanged
    ) {
        self.init(offerID: offerID, amountCents: amountCents, currency: currency, awaiting: awaiting, perform: { action in
            switch action {
            case .accept: return try await api.accept(offerID: offerID)
            case .decline: try await api.decline(offerID: offerID)
            case .withdraw: try await api.withdraw(offerID: offerID)
            }
            return nil
        }, recheck: recheck, changed: changed)
    }

    /// The seller countered: it's the buyer's turn to accept, counter or decline.
    public var isTheirMove: Bool { awaiting == .buyer }
    public var canCounter: Bool { isTheirMove && done == nil && !isUnconfirmed }

    /// What can be done now, in the order the buttons go.
    public var actions: [Action] {
        guard done == nil, !isUnconfirmed else { return [] }
        return isTheirMove ? [.accept, .decline, .withdraw] : [.withdraw]
    }

    public var amount: String { Money(cents: amountCents, currency: currency).formatted(trimZeroFraction: true, locale: locale) }

    public func title(_ action: Action) -> String {
        switch action {
        case .accept: "Accept \(amount)"
        case .decline: "Decline"
        case .withdraw: "Withdraw offer"
        }
    }

    /// Asked before it is done, with the amount in words.
    public func confirmation(_ action: Action) -> (title: String, message: String, button: String) {
        let words = amountInWords(amountCents, currency: currency, locale: locale)
        return switch action {
        case .accept:
            ("Accept \(amount)?", "A deal opens at \(words). You and the seller then sign the agreements in the deal room.", "Accept \(amount)")
        case .decline:
            ("Decline the seller's \(amount)?", "You decline the seller's counter-offer of \(words). This ends the negotiation.", "Decline")
        case .withdraw:
            ("Withdraw your offer?", "The offer on the table is \(words). Withdrawing ends this negotiation, and the seller is told.", "Withdraw offer")
        }
    }

    /// What it says once done.
    public var result: String? {
        switch done {
        case .accept: "You accepted \(amount). Your deal room is open."
        case .decline: "You declined the seller's counter-offer."
        case .withdraw: "You withdrew your offer."
        case nil: nil
        }
    }

    /// - Returns: whether it happened.
    @discardableResult
    public func run(_ action: Action) async -> Bool {
        guard working == nil, done == nil, !isUnconfirmed, actions.contains(action) else { return false }
        working = action
        lastAction = action
        notice = nil
        requirements = nil
        defer { working = nil }
        do {
            let deal = try await perform(action)
            finish(action, dealID: deal)
            await changed()
        } catch {
            // Cancelled once sent: like a lost answer, it may have happened.
            if error is CancellationError || error.mayHaveWorked {
                await confirm(action)
            } else {
                if let missing = Requirements(error: error) { requirements = missing } else { notice = OfferRefusal.text(error) }
                await changed()
            }
        }
        return done == action
    }

    public func checkAgain() async {
        guard isUnconfirmed, let lastAction else { return }
        working = lastAction
        defer { working = nil }
        await confirm(lastAction)
    }

    /// The re-read is the screen's own refresh: nothing more to reload after it. An answer counts as given only when
    /// the server shows exactly what it would have done; anything else means the negotiation moved meanwhile.
    private func confirm(_ action: Action) async {
        guard let standing = await recheck() else {
            isUnconfirmed = true
            notice = "We couldn't tell whether that went through. Check again before trying once more."
            return
        }
        isUnconfirmed = false
        if standing.pendingOfferID == offerID {
            notice = "That didn't go through. You can try again."
        } else if Self.happened(action, standing) {
            finish(action, dealID: action == .accept ? standing.dealID : nil)
        } else {
            notice = "This negotiation has changed. Look at where it stands now."
        }
    }

    private static func happened(_ action: Action, _ standing: OfferStanding) -> Bool {
        switch action {
        case .accept:
            return standing.dealID != nil && (standing.threadStatus ?? .accepted) == .accepted
        case .withdraw, .decline:
            if let status = standing.threadStatus { return status == (action == .withdraw ? .withdrawn : .declined) }
            // From a listing's page: nothing waiting and no deal is the only state either could have left.
            return standing.pendingOfferID == nil && standing.dealID == nil
        }
    }

    private func finish(_ action: Action, dealID: String?) {
        done = action
        self.dealID = dealID
        notice = nil
    }
}
