import Foundation
import ProductExitKit

/// Which push alerts this person gets. They are the account's, on every phone it signs in to here.
public struct StaffAlertSettings: Decodable, Equatable, Sendable {
    public var signups: Bool
    public var listings: Bool
    public var flags: Bool
    public var revenue: Bool

    public subscript(kind: StaffAlertKind) -> Bool {
        get {
            switch kind {
            case .signups: signups
            case .listings: listings
            case .flags: flags
            case .revenue: revenue
            }
        }
        set {
            switch kind {
            case .signups: signups = newValue
            case .listings: listings = newValue
            case .flags: flags = newValue
            case .revenue: revenue = newValue
            }
        }
    }
}

public enum StaffAlertKind: String, CaseIterable, Identifiable, Sendable {
    case signups, listings, flags, revenue

    public var id: Self { self }

    public var title: String {
        switch self {
        case .signups: "New users"
        case .listings: "New listings"
        case .flags: "Flagged listings"
        case .revenue: "Revenue"
        }
    }

    public var hint: String {
        switch self {
        case .signups: "Someone creates an account"
        case .listings: "A listing goes live, early access included"
        case .flags: "A listing has something to review"
        case .revenue: "New Pro subscribers, renewals, purchases and success fees"
        }
    }

    /// The server sends money alerts to admins only.
    public static func visible(to role: PlatformRole) -> [Self] { allCases.filter { $0 != .revenue || role == .admin } }
}

public enum StaffAlertsAPI {
    private static let path = "/api/v1/me/staff-alerts"

    public static func settings(_ client: APIClient) async throws -> StaffAlertSettings { try await client.get(path) }

    /// Changes one and leaves the rest as they are.
    public static func set(_ client: APIClient, _ kind: StaffAlertKind, _ isOn: Bool) async throws {
        try await client.send(.put, path, body: [kind.rawValue: isOn])
    }
}

extension AdminRoute {
    /// Where a tapped alert goes, by the portal path the server sends (`service/staff_alerts.go`). Nil, for the Inbox,
    /// when this app doesn't know it or this person may not open it.
    public init?(alertLink link: String, role: PlatformRole) {
        guard let parts = URLComponents(string: link) else { return nil }
        let path = parts.path.split(separator: "/").map(String.init)
        guard path.first == "admin", (2...3).contains(path.count) else { return nil }
        let id = path.count == 3 ? path[2] : nil
        let route: (AdminRoute, AdminSection)? = switch (path[1], id) {
        case ("users", let id?): (.user(id), .accounts)
        case ("users", nil): (.section(.accounts), .accounts)
        case ("listings", let id?): (.listing(id), .listings)
        case ("listings", nil):
            parts.queryItems?.contains(URLQueryItem(name: "flagged", value: "true")) == true
                ? (.listings(ListingFilter(flagged: true)), .listings) : (.section(.listings), .listings)
        case ("billing", nil): (.section(.revenue), .revenue)
        default: nil
        }
        guard let route, route.1.isVisible(to: role) else { return nil }
        self = route.0
    }
}
