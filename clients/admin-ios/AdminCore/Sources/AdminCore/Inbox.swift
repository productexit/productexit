import Foundation
import ProductExitKit

/// The kinds of thing that wait for staff.
public enum InboxKind: CaseIterable, Identifiable, Sendable {
    case listingReview, flaggedListing, dispute, messageReport, reviewReport, boostReview, boostRefund
    case dueDiligence, proofOfFunds, channelReview, flaggedReferral, rewardToPay, managedLead, staffTask

    public var id: Self { self }

    private var info: (title: String, short: String, image: String, section: AdminSection) {
        switch self {
        case .listingReview: ("Listing to review", "To review", "checklist", .listings)
        case .flaggedListing: ("Flagged listing", "Flags", "flag", .listings)
        case .dispute: ("Dispute", "Disputes", "exclamationmark.bubble", .disputes)
        case .messageReport: ("Reported message", "Messages", "envelope.badge", .messageReports)
        case .reviewReport: ("Reported review", "Reviews reported", "star.bubble", .reviewReports)
        case .boostReview: ("Boost to review", "Boosts", "megaphone", .boosts)
        case .boostRefund: ("Boost refund to issue", "Refunds", "arrow.uturn.backward.circle", .boosts)
        case .dueDiligence: ("Due diligence request", "Due diligence", "doc.text.magnifyingglass", .dueDiligence)
        case .proofOfFunds: ("Proof of funds", "Proof of funds", "banknote", .proofOfFunds)
        case .channelReview: ("Channel revenue to review", "Channels", "play.rectangle", .channelReviews)
        case .flaggedReferral: ("Flagged referral", "Referrals", "person.line.dotted.person", .referrals)
        case .rewardToPay: ("Reward to pay", "Payouts", "dollarsign.circle", .referrals)
        case .managedLead: ("Managed sale inquiry", "Inquiries", "briefcase", .managedSales)
        case .staffTask: ("Staff task", "Tasks", "checkmark.circle", .revenue)
        }
    }

    public var title: String { info.title }
    /// For a filter chip.
    public var shortTitle: String { info.short }
    public var systemImage: String { info.image }
    public var section: AdminSection { info.section }
    public var isAdminOnly: Bool { section.isAdminOnly }

    /// All of them, when the inbox holds only the first page.
    public var all: AdminRoute {
        switch self {
        case .listingReview: .listings(ListingFilter(status: .pendingReview))
        case .flaggedListing: .listings(ListingFilter(flagged: true))
        case .boostRefund: .boosts(.needsRefund)
        default: .section(section)
        }
    }

    fileprivate var queue: StaffQueue? {
        switch self {
        case .listingReview: .pendingReview
        case .flaggedListing: .openFlags
        case .dispute: .openDisputes
        case .messageReport: .openReports
        case .reviewReport: .openReviewReports
        case .boostReview: .boostsToReview
        case .boostRefund: .boostsNeedRefund
        default: nil
        }
    }
}

public struct InboxItem: Identifiable, Equatable, Sendable {
    public let id: String
    public let kind: InboxKind
    public let title: String
    public let detail: String
    public let waitingSince: Date?
    public let route: AdminRoute
    /// The item this one repeats, if that is listed.
    let sameAs: String?

    init(_ kind: InboxKind, _ id: String, title: String, detail: String, since: Date?, route: AdminRoute, sameAs: String? = nil) {
        self.sameAs = sameAs
        self.id = "\(kind)-\(id)"
        self.kind = kind
        self.title = title
        self.detail = detail
        waitingSince = since
        self.route = route
    }
}

public struct InboxSnapshot: Equatable, Sendable {
    /// Oldest first.
    public let items: [InboxItem]
    /// Kinds that didn't load.
    public let failed: [InboxKind]
    /// Some kinds are missing until this account has two-factor on.
    public let needsTwoFactor: Bool
    private let counts: [InboxKind: Int]

    init(items: [InboxItem], failed: [InboxKind], needsTwoFactor: Bool, counts: [InboxKind: Int]) {
        self.items = items
        self.failed = failed
        self.needsTwoFactor = needsTwoFactor
        self.counts = counts
    }

    /// How many wait in all, which can be more than are listed.
    public func count(_ kind: InboxKind) -> Int { counts[kind] ?? 0 }
    public var waitingKinds: [InboxKind] { InboxKind.allCases.filter { count($0) > 0 } }
    public var total: Int { counts.values.reduce(0, +) }
}

public enum InboxAPI {
    /// One kind's answer. A struct, not a tuple: optimised builds (Xcode 27.3) lost the kind from a tuple here, and
    /// filed every answer under the first one. `swift test -c release` covers it.
    private struct Answer: Sendable {
        let kind: InboxKind
        let result: Result<[InboxItem], any Error>
    }

    /// Asks every queue this role may read, at once. One that fails doesn't hide the others.
    public static func load(_ client: APIClient, role: PlatformRole) async throws -> InboxSnapshot {
        async let queues: StaffQueues? = try? client.get(StaffQueues.path)
        let kinds = InboxKind.allCases.filter { role == .admin || !$0.isAdminOnly }
        var results = await withTaskGroup(of: Answer.self) { group in
            for kind in kinds {
                group.addTask { Answer(kind: kind, result: await result { try await items(kind, client) }) }
            }
            var results: [InboxKind: Result<[InboxItem], any Error>] = [:]
            for await answer in group { results[answer.kind] = answer.result }
            return results
        }
        // A refund, and a new ad to review, also open a staff task. Show the boost, not both.
        if case .success(let tasks)? = results[.staffTask] {
            let listed = [InboxKind.boostRefund, .boostReview].flatMap { (try? results[$0]?.get()) ?? [] }.map(\.id)
            results[.staffTask] = .success(tasks.filter { $0.sameAs == nil || !listed.contains($0.sameAs!) })
        }
        try Task.checkCancellation()

        var items: [InboxItem] = [], failed: [InboxKind] = [], counts: [InboxKind: Int] = [:]
        var needsTwoFactor = false
        var firstError: (any Error)?
        let queued = await queues
        for kind in kinds {
            switch results[kind] {
            case nil: failed.append(kind)
            case .success(let found)?:
                items += found
                counts[kind] = max(kind.queue.flatMap { queued?[$0] } ?? 0, found.count)
            case .failure(let error)? where (error as? APIError)?.code == .mfaRequired:
                needsTwoFactor = true
            case .failure(let error)?:
                failed.append(kind)
                firstError = firstError ?? error
            }
        }
        if failed.count == kinds.count, let firstError { throw firstError }
        items.sort { ($0.waitingSince ?? .distantFuture, $0.id) < ($1.waitingSince ?? .distantFuture, $1.id) }
        return InboxSnapshot(items: items, failed: failed, needsTwoFactor: needsTwoFactor, counts: counts)
    }

    private static func items(_ kind: InboxKind, _ client: APIClient) async throws -> [InboxItem] {
        switch kind {
        case .listingReview:
            try await StaffListingsAPI.page(client, filter: ListingFilter(status: .pendingReview), text: "", cursor: nil).items.map {
                InboxItem(kind, $0.id, title: $0.name, detail: "\($0.sellerName) · \($0.price.formatted(trimZeroFraction: true))", since: $0.submittedAt, route: .listing($0.id))
            }
        case .flaggedListing:
            try await StaffListingsAPI.page(client, filter: ListingFilter(flagged: true), text: "", cursor: nil).items.map {
                InboxItem(kind, $0.id, title: $0.name, detail: "\($0.openFlags == 1 ? "1 open flag" : "\($0.openFlags) open flags") · \($0.status.label)", since: nil, route: .listing($0.id))
            }
        case .dispute:
            try await DisputesAPI.page(client, status: .open, cursor: nil).items.map {
                InboxItem(kind, $0.id, title: $0.listingName, detail: "\($0.amount.formatted(trimZeroFraction: true)) · \($0.reason)", since: $0.createdAt, route: .dispute($0.id))
            }
        case .messageReport:
            try await MessageReportsAPI.list(client, status: .open).map {
                InboxItem(kind, $0.id, title: "From \($0.sender.displayName)", detail: $0.body, since: $0.reports.map(\.createdAt).min(), route: .messageReport($0.id))
            }
        case .reviewReport:
            try await ReviewReportsAPI.list(client, status: .open).map {
                InboxItem(kind, $0.id, title: "\($0.reviewerName) about \($0.revieweeName)", detail: $0.reports.first?.reason ?? $0.body, since: $0.reports.map(\.createdAt).min(), route: .reviewReport($0.id))
            }
        case .boostReview, .boostRefund:
            try await BoostsAPI.list(client, tab: kind == .boostReview ? .toReview : .needsRefund).map {
                let owed = $0.refundOwed.map { "Refund \($0.formatted(trimZeroFraction: true))" }
                return InboxItem(kind, $0.id, title: $0.name, detail: "\($0.sellerName) · \(kind == .boostRefund ? owed ?? $0.status.label : $0.packageName)",
                          since: kind == .boostRefund ? $0.refundFlaggedAt : $0.createdAt, route: .boost($0.id))
            }
        case .dueDiligence:
            try await DueDiligenceAPI.list(client, status: .requested).map {
                InboxItem(kind, $0.id, title: $0.reference, detail: "\($0.buyerName) · \($0.sellerConsentedAt == nil ? "waiting for the seller to allow access" : "ready to assign")", since: $0.createdAt, route: .waiting(.dueDiligence, id: $0.id))
            }
        case .proofOfFunds:
            try await ProofsAPI.list(client, status: .pending).map {
                InboxItem(kind, $0.id, title: $0.displayName, detail: $0.email, since: $0.createdAt, route: .waiting(.proofOfFunds, id: $0.id))
            }
        case .channelReview:
            try await ChannelReviewsAPI.list(client, status: .pending).map {
                InboxItem(kind, $0.id, title: $0.productName, detail: "\($0.sellerName) · \($0.claimedRevenue.formatted(trimZeroFraction: true)) a month", since: $0.submittedAt, route: .waiting(.channelReviews, id: $0.id))
            }
        case .flaggedReferral:
            try await ReferralsAPI.flagged(client).map {
                InboxItem(kind, $0.id, title: "\($0.referredName), referred by \($0.referrerName)", detail: $0.reasons.joined(separator: ", "), since: $0.createdAt, route: .waiting(.referrals, id: $0.id))
            }
        case .rewardToPay:
            try await ReferralsAPI.rewardsToPay(client).map {
                InboxItem(kind, $0.id, title: "\($0.amount.formatted()) to \($0.referrerName)", detail: "For SLB-\($0.dealNumber)", since: $0.availableAt, route: .waiting(.referrals, id: $0.id))
            }
        case .managedLead:
            try await ManagedSalesAPI.leads(client, status: .new).map {
                InboxItem(kind, $0.id, title: $0.name, detail: "\($0.sellerName) · \($0.askingPrice)", since: $0.createdAt, route: .waiting(.managedSales, id: $0.id))
            }
        case .staffTask:
            try await StaffTasksAPI.open(client).map {
                let repeats: InboxKind? = $0.kind == .boostRefund ? .boostRefund : $0.kind == .boostReview ? .boostReview : nil
                let sameAs = $0.boostId.flatMap { id in repeats.map { "\($0)-\(id)" } }
                return InboxItem(kind, $0.id, title: $0.kind.label, detail: [$0.listingName, $0.sellerName].filter { !$0.isEmpty }.joined(separator: " · "), since: $0.createdAt,
                          route: $0.boostId.map(AdminRoute.boost) ?? .waiting(.revenue, id: $0.id), sameAs: sameAs)
            }
        }
    }
}
