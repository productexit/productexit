import Foundation
import ProductExitKit

// The API's offers, as a buyer sees them, and the words the screens use for them. Checked against
// `server/api/openapi.yaml` (`Offer`, `OfferStep`, `OfferRef`) and the website's `features/offers/`.

public enum OfferStatus: String, ServerEnum {
    case pending, accepted, declined, withdrawn, countered, expired, unknown
}

/// How a business changes hands: its assets, or the company itself.
public enum SaleType: String, ServerEnum { case asset, share, unknown }

/// Who pays Escrow.com's own fee.
public enum EscrowFeePayer: String, ServerEnum { case buyer, seller, split, unknown }

/// The API's `OfferRef`: what making or countering an offer answers with.
public struct OfferRef: Decodable, Hashable, Sendable {
    public let id: String
    public let amountCents: Int64
    public let awaiting: OfferSide
}

/// One negotiation from `GET /me/offers`: the fields of its latest proposal, and every proposal, oldest first.
public struct OfferThread: Decodable, Hashable, Sendable, Identifiable {
    /// The latest proposal: act on this one.
    public let id: String
    public let threadId: String
    public let listingId: String
    /// What is being sold, such as `web_app` or `social_channel`.
    public let assetType: String?
    /// The name, or what the NDA lets them see of it.
    public let productName: String
    public let amountCents: Int64
    public let currency: String
    public let message: String
    public let status: OfferStatus
    public let createdAt: Date
    /// Who must answer while it is pending. `unknown` once it is decided.
    public let awaiting: OfferSide
    public let expiresAt: Date?
    public let proposedInspectionDays: Int?
    public let proposedSupportDays: Int?
    public let termsNote: String
    public let dealId: String?
    /// The seller is in exclusive talks with someone else: it stays pending, and its expiry is frozen.
    public let pausedAt: Date?
    public let history: [OfferStep]
}

/// One proposal in a negotiation.
public struct OfferStep: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    public let proposedBy: OfferSide
    public let amountCents: Int64
    public let message: String
    public let inspectionDays: Int?
    public let supportDays: Int?
    public let termsNote: String
    public let createdAt: Date
}

struct OfferList: Decodable { let offers: [OfferThread] }

/// Where a negotiation stands, read again from the server after an answer was lost: whether the offer it had is
/// still the one waiting, and whether a deal opened.
public struct OfferStanding: Equatable, Sendable {
    /// The proposal waiting for an answer, if there is one.
    public let pendingOfferID: String?
    public let awaiting: OfferSide
    public let amountCents: Int64?
    public let dealID: String?
    /// The negotiation's status, where the source has it (the buyer's offers). Nil from a listing's page.
    public let threadStatus: OfferStatus?

    public init(
        pendingOfferID: String?, awaiting: OfferSide = .unknown, amountCents: Int64? = nil, dealID: String?, threadStatus: OfferStatus? = nil
    ) {
        self.pendingOfferID = pendingOfferID
        self.awaiting = awaiting
        self.amountCents = amountCents
        self.dealID = dealID
        self.threadStatus = threadStatus
    }

    /// From a listing's page.
    public init(_ viewer: ListingDetail.Viewer?) {
        let offer = viewer?.pendingOffer
        self.init(pendingOfferID: offer?.id, awaiting: offer?.awaiting ?? .unknown, amountCents: offer?.amountCents, dealID: viewer?.dealId)
    }

    /// From the buyer's offers. A thread that isn't among them has status `unknown`, which settles no answer.
    public init(_ thread: OfferThread?) {
        let pending = thread?.status == .pending
        self.init(
            pendingOfferID: pending ? thread?.id : nil, awaiting: pending ? thread?.awaiting ?? .unknown : .unknown,
            amountCents: pending ? thread?.amountCents : nil, dealID: thread?.dealId,
            // This source has statuses: a thread missing from it is unknown, never "nothing pending".
            threadStatus: thread?.status ?? .unknown
        )
    }
}

// MARK: Words

/// An offer's status as the buyer who made it reads it, as the website's `buyerOfferLabel`.
public func buyerOfferLabel(status: OfferStatus, awaiting: OfferSide, paused: Bool) -> String {
    switch status {
    case .pending:
        if paused { return "Paused: the seller is in exclusive talks" }
        return awaiting == .buyer ? "Seller countered: your move" : "With the seller"
    case .accepted: return "Accepted"
    case .declined: return "Declined"
    case .withdrawn: return "Withdrawn"
    case .countered: return "Countered"
    case .expired: return "Expired"
    case .unknown: return "Updated"
    }
}

/// "7-day inspection · 30 days of support", or empty when the proposal keeps the listing's terms.
func offerTerms(inspectionDays: Int?, supportDays: Int?) -> String {
    [
        inspectionDays.map { "\($0)-day inspection" },
        supportDays.map { "\($0) \($0 == 1 ? "day" : "days") of support" },
    ].compactMap(\.self).joined(separator: " · ")
}

/// An amount as a person checks it before agreeing to it: "$120,000 (one hundred twenty thousand USD)", so an
/// extra zero can't slip past.
public func amountInWords(_ cents: Int64, currency: String, locale: Locale = .current) -> String {
    let money = Money(cents: cents, currency: currency)
    let digits = Money.fractionDigits(money.currency)
    let unit = (0..<digits).reduce(Int64(1)) { value, _ in value * 10 }
    let whole = cents / unit
    let fraction = cents % unit
    let formatter = NumberFormatter()
    formatter.numberStyle = .spellOut
    formatter.locale = Locale(identifier: "en_US") // the app's sentences are English
    var words = formatter.string(from: NSNumber(value: whole)) ?? String(whole)
    if fraction > 0 { words += " and \(fraction)/\(unit)" }
    return "\(money.formatted(trimZeroFraction: true, locale: locale)) (\(words) \(money.currency))"
}

enum OfferDates {
    /// "Today, 3:04 pm", "Yesterday", "Dec 3", or "Dec 3, 2025" in another year, as the website's `activityTime`.
    static func activityTime(_ date: Date, now: Date, locale: Locale, timeZone: TimeZone) -> String {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timeZone
        let days = calendar.dateComponents([.day], from: calendar.startOfDay(for: date), to: calendar.startOfDay(for: now)).day ?? 0
        if days == 0 {
            let time = date.formatted(Date.FormatStyle(locale: locale, timeZone: timeZone).hour().minute())
            return "Today, \(time.lowercased())"
        }
        if days == 1 { return "Yesterday" }
        return shortDate(date, now: now, locale: locale, timeZone: timeZone)
    }

    /// "Dec 3", with the year when it isn't this year's.
    static func shortDate(_ date: Date, now: Date, locale: Locale, timeZone: TimeZone) -> String {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timeZone
        let style = Date.FormatStyle(locale: locale, timeZone: timeZone).month(.abbreviated).day()
        return calendar.component(.year, from: date) == calendar.component(.year, from: now)
            ? date.formatted(style) : date.formatted(style.year())
    }
}

/// The website's `FirstOfferNudge`, on the offer form until their first offer while the buyer profile is unfinished.
public func firstOfferNudge(_ profile: BuyerProfile) -> String? {
    guard profile.offerCount == 0, profile.completeness < 100 else { return nil }
    return "Your buyer profile is \(profile.completeness)% complete. Finish it so sellers know who you are before your first offer."
}

// MARK: Fees

/// The fee facts shown where a price is accepted, line for line as the website's `FeeSummary`. Each line appears
/// only when the server said what it is: nothing is guessed.
public struct FeeSummary: Hashable, Sendable {
    public let lines: [String]
    /// "Full fee terms", on the website at this path.
    public static let termsPath = "/legal/fees"

    /// Nil when nothing about the fees is known.
    /// - Parameter feeBps: the success fee, in basis points. 0 is waived.
    public init?(priceCents: Int64?, currency: String, feeBps: Int?, escrowFeePayer: EscrowFeePayer?, locale: Locale = .current) {
        let payer = escrowFeePayer == .unknown ? nil : escrowFeePayer
        if feeBps == nil, payer == nil { return nil }
        var lines: [String] = []
        if let feeBps {
            if feeBps == 0 {
                lines.append("Product Exit success fee: waived.")
            } else if feeBps > 0 {
                let rate = (Decimal(feeBps) / 10_000).formatted(.percent.precision(.fractionLength(0...2)).locale(locale))
                // Math.round of a positive amount: half up, in whole cents.
                let amount = priceCents.map { Money(cents: ($0 * Int64(feeBps) + 5_000) / 10_000, currency: currency).formatted(locale: locale) }
                lines.append("Product Exit success fee: \(rate) of the price\(amount.map { " (\($0))" } ?? ""), paid by the seller.")
            }
        }
        switch payer {
        case .buyer: lines.append("Escrow.com fee: paid by the buyer.")
        case .seller: lines.append("Escrow.com fee: paid by the seller.")
        case .split: lines.append("Escrow.com fee: split between buyer and seller.")
        case .unknown, nil: break
        }
        self.lines = lines
    }
}

/// What the platform charges, from `GET /api/v1/settings`.
public struct FeeTerms: Decodable, Hashable, Sendable {
    public let successFeeBps: Int?
    public let escrowFeePayer: EscrowFeePayer?
    /// The shortest inspection a counter-offer can ask for. Nil from a server that doesn't say.
    public let minInspectionDays: Int?

    public init(successFeeBps: Int?, escrowFeePayer: EscrowFeePayer?, minInspectionDays: Int? = nil) {
        self.successFeeBps = successFeeBps
        self.escrowFeePayer = escrowFeePayer
        self.minInspectionDays = minInspectionDays
    }

    public func shortestInspection(assetType: String?) -> Int { Self.shortestInspection(minInspectionDays, assetType: assetType) }

    /// The platform's minimum (7 when it isn't known), and at least 14 for a channel, as the website's `CounterDialog`.
    public static func shortestInspection(_ platformMinimum: Int?, assetType: String?) -> Int {
        max(platformMinimum ?? 7, assetType == "social_channel" ? 14 : 1)
    }

    /// The fees shown on a seller's counter. The seller pays the success fee, at a rate that depends on their listing
    /// and isn't known here, so it is left out rather than quoted at the platform's rate.
    public func summary(priceCents: Int64, currency: String, locale: Locale = .current) -> FeeSummary? {
        FeeSummary(priceCents: priceCents, currency: currency, feeBps: nil, escrowFeePayer: escrowFeePayer, locale: locale)
    }
}
