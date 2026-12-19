import Foundation
import ProductExitKit

/// Somewhere to go. Every tab can reach every route.
public enum AdminRoute: Hashable, Sendable {
    case section(AdminSection)
    /// A section with one thing in it to deal with now.
    case waiting(AdminSection, id: String)
    case listings(ListingFilter)
    case listing(String)
    case user(String)
    /// The whole list, already searched.
    case accountsMatching(String)
    case listingsMatching(String)
    case dispute(String)
    case messageReport(String)
    case reviewReport(String)
    case boosts(BoostTab)
    case boost(String)
    case managedListing(String)
    case entitlements(userID: String, name: String)
    case audit(AuditFilter)
}

public struct ListingFilter: Hashable, Sendable {
    public var status: ListingStatus?
    public var flagged: Bool

    public init(status: ListingStatus? = nil, flagged: Bool = false) {
        self.status = status
        self.flagged = flagged
    }

    public var isEmpty: Bool { status == nil && !flagged }

    public func query(text: String, cursor: String?) -> [URLQueryItem] {
        .present(("status", status?.rawValue), ("q", text), ("flagged", flagged ? "true" : nil), ("cursor", cursor))
    }
}

public enum BoostTab: String, CaseIterable, Identifiable, ServerEnum {
    case toReview = "to_review", toLaunch = "to_launch", running, needsRefund = "needs_refund", done, unknown

    public static var allCases: [BoostTab] { [.toReview, .toLaunch, .running, .needsRefund, .done] }
    public var id: Self { self }

    public var title: String {
        switch self {
        case .toReview: "To review"
        case .toLaunch: "To launch"
        case .running: "Running"
        case .needsRefund: "Needs refund"
        case .done: "Done"
        case .unknown: "Other"
        }
    }
}

public struct AuditFilter: Hashable, Sendable {
    public var actorID: String
    /// Exact, such as `user.role_changed`.
    public var action: String
    public var entity: String
    public var entityID: String
    /// Whole days, in the person's own time zone.
    public var from: Date?
    public var to: Date?

    public init(
        actorID: String = "", action: String = "", entity: String = "", entityID: String = "", from: Date? = nil, to: Date? = nil
    ) {
        self.actorID = actorID
        self.action = action
        self.entity = entity
        self.entityID = entityID
        self.from = from
        self.to = to
    }

    public var isEmpty: Bool { self == AuditFilter() }

    public func query(cursor: String?, calendar: Calendar = .current) -> [URLQueryItem] {
        // The server's "to" is exclusive.
        let end = to.flatMap { calendar.date(byAdding: .day, value: 1, to: calendar.startOfDay(for: $0)) }
        return .present(
            ("limit", "50"), ("actorId", actorID), ("action", action), ("entity", entity), ("entityId", entityID),
            ("from", from.map { calendar.startOfDay(for: $0).ISO8601Format() }), ("to", end?.ISO8601Format()), ("cursor", cursor)
        )
    }
}

extension [URLQueryItem] {
    /// Only the ones that say something.
    static func present(_ items: (String, String?)...) -> Self {
        items.compactMap { name, value in
            let value = value?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            return value.isEmpty ? nil : URLQueryItem(name: name, value: value)
        }
    }
}
