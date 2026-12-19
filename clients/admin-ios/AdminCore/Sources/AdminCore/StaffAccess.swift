import ProductExitKit

/// Who may use this app. The server checks every request; this only explains it at sign-in.
public enum StaffAccess {
    /// Why this person can't use the app, or nil when they can.
    public static func rejection(for user: User) -> String? {
        user.platformRole.isStaff ? nil : "This app is for Product Exit staff. Use the website to buy or sell."
    }
}

extension PlatformRole {
    public var label: String {
        switch self {
        case .user: "User"
        case .support: "Support"
        case .admin: "Admin"
        case .unknown: "Unknown"
        }
    }
}

/// The answer from a staff route. Staff without two-factor get their own case, because it isn't an error to
/// retry: they have something to do first.
public enum StaffResult<Value: Sendable>: Sendable {
    case allowed(Value)
    case twoFactorRequired

    /// Makes the request, turning the server's `MFA_REQUIRED` into `.twoFactorRequired`. Other errors are thrown.
    public static func from(_ request: @Sendable () async throws -> Value) async throws -> Self {
        do {
            return .allowed(try await request())
        } catch let error as APIError where error.code == .mfaRequired {
            return .twoFactorRequired
        }
    }
}

extension StaffResult: Equatable where Value: Equatable {}

extension APIError {
    /// For something looked for in a list and not there.
    static func gone(_ message: String) -> APIError { .response(.init(status: 404, code: .notFound, message: message)) }
}
