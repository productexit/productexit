import Foundation
import Observation
import ProductExitKit

/// The buyer's negotiations from `GET /me/offers`, newest first: the Offers tab until deals come to the app.
@MainActor
@Observable
public final class MyOffers {
    public private(set) var state = Loadable<[OfferThread]>.loading
    /// Why a reload failed while the list stays on screen.
    public private(set) var reloadError: String?

    @ObservationIgnored private let fetch: @MainActor () async throws -> [OfferThread]
    @ObservationIgnored private var latest = 0

    public init(fetch: @escaping @MainActor () async throws -> [OfferThread]) { self.fetch = fetch }

    public convenience init(api: OffersAPI) { self.init { try await api.myOffers() } }

    public static let empty = EmptyMessage(
        title: "No offers yet",
        message: "Open a listing in Browse and choose Make an offer. Every negotiation you start shows here.",
        systemImage: "tag"
    )

    public var threads: [OfferThread] { state.value ?? [] }

    public func thread(_ threadID: String) -> OfferThread? { threads.first { $0.threadId == threadID } }

    public func loadIfNeeded() async {
        if state.value == nil { await load() }
    }

    public func load() async {
        latest += 1
        let mine = latest
        do {
            let list = try await Task { try await fetch() }.value
            guard mine == latest else { return }
            reloadError = nil
            // Newest first, by the latest proposal.
            state = .loaded(list.sorted { $0.createdAt > $1.createdAt })
        } catch is CancellationError {
        } catch {
            guard mine == latest else { return }
            if state.value == nil { state = .failed(message: error.userMessage) } else { reloadError = error.userMessage }
        }
    }

    /// Where one negotiation stands now, read from the server: for checking an answer that was lost. Nil when that read
    /// failed. It is the newest load, so one that started earlier can't put the older list back.
    public func standing(of threadID: String) async -> OfferStanding? {
        latest += 1
        let mine = latest
        guard let list = try? await Task(operation: { try await fetch() }).value else { return nil }
        if mine == latest {
            state = .loaded(list.sorted { $0.createdAt > $1.createdAt })
            reloadError = nil
        }
        return OfferStanding(list.first { $0.threadId == threadID })
    }
}

/// One negotiation, in words, as the website's offers list and `OfferHistory` show it.
public struct OfferThreadSummary: Hashable, Sendable {
    public let title: String
    /// "Seller countered: your move · Dec 3".
    public let status: String
    public let amount: String
    public let history: [Step]
    /// "Your answer is due by Today, 3:04 pm."
    public let due: String?
    public let isPending: Bool

    public struct Step: Hashable, Sendable, Identifiable {
        public let id: String
        /// "You offered $120,000 · 7-day inspection · Today, 3:04 pm".
        public let line: String
        public let message: String?
        public let termsNote: String?
        public let isMine: Bool
    }

    public init(_ thread: OfferThread, now: Date = .now, locale: Locale = .current, timeZone: TimeZone = .current) {
        func money(_ cents: Int64) -> String { Money(cents: cents, currency: thread.currency).formatted(trimZeroFraction: true, locale: locale) }
        title = thread.productName
        status = buyerOfferLabel(status: thread.status, awaiting: thread.awaiting, paused: thread.pausedAt != nil)
            + " · " + OfferDates.shortDate(thread.createdAt, now: now, locale: locale, timeZone: timeZone)
        amount = money(thread.amountCents)
        history = thread.history.map { step in
            let who = step.proposedBy == .buyer ? "You" : "The seller"
            let parts = ["\(who) offered \(money(step.amountCents))", offerTerms(inspectionDays: step.inspectionDays, supportDays: step.supportDays),
                         OfferDates.activityTime(step.createdAt, now: now, locale: locale, timeZone: timeZone)]
            return Step(
                id: step.id, line: parts.filter { !$0.isEmpty }.joined(separator: " · "),
                message: step.message.isEmpty ? nil : "“\(step.message)”", termsNote: step.termsNote.isEmpty ? nil : step.termsNote,
                isMine: step.proposedBy == .buyer
            )
        }
        isPending = thread.status == .pending
        if isPending, let expires = thread.expiresAt, thread.pausedAt == nil {
            let when = OfferDates.activityTime(expires, now: now, locale: locale, timeZone: timeZone)
            due = thread.awaiting == .buyer ? "Your answer is due by \(when)." : "Waiting for the seller by \(when)."
        } else {
            due = nil
        }
    }
}

/// The seller's counter-offer as the listing page shows it: price, terms, note and when it lapses.
public struct CounterSummary: Hashable, Sendable {
    /// "The seller countered with $120,000".
    public let title: String
    public let terms: String?
    public let message: String?
    public let termsNote: String?
    /// "Answer by Today, 3:04 pm."
    public let answerBy: String?

    public init(
        amountCents: Int64, currency: String, inspectionDays: Int?, supportDays: Int?, message: String, termsNote: String,
        expiresAt: Date?, now: Date = .now, locale: Locale = .current, timeZone: TimeZone = .current
    ) {
        title = "The seller countered with \(Money(cents: amountCents, currency: currency).formatted(trimZeroFraction: true, locale: locale))"
        let terms = offerTerms(inspectionDays: inspectionDays, supportDays: supportDays)
        self.terms = terms.isEmpty ? nil : terms
        self.message = message.isEmpty ? nil : "“\(message)”"
        self.termsNote = termsNote.isEmpty ? nil : termsNote
        answerBy = expiresAt.map { "Answer by \(OfferDates.activityTime($0, now: now, locale: locale, timeZone: timeZone))." }
    }

    public init(_ offer: ListingDetail.PendingOffer, currency: String, now: Date = .now, locale: Locale = .current, timeZone: TimeZone = .current) {
        self.init(
            amountCents: offer.amountCents, currency: currency, inspectionDays: offer.inspectionDays, supportDays: offer.supportDays,
            message: offer.message, termsNote: offer.termsNote, expiresAt: offer.expiresAt, now: now, locale: locale, timeZone: timeZone
        )
    }

    public init(_ thread: OfferThread, now: Date = .now, locale: Locale = .current, timeZone: TimeZone = .current) {
        self.init(
            amountCents: thread.amountCents, currency: thread.currency, inspectionDays: thread.proposedInspectionDays,
            supportDays: thread.proposedSupportDays, message: thread.message, termsNote: thread.termsNote,
            expiresAt: thread.pausedAt == nil ? thread.expiresAt : nil, now: now, locale: locale, timeZone: timeZone
        )
    }
}
