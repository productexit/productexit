import Foundation

/// A signed-in person and their access token. Kept in memory only, and never printed.
public struct Session: Decodable, Sendable, Equatable {
    public let user: User
    public let accessToken: String
    public let accessTokenExpiresAt: Date
}

extension Session: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "Session(user: \(user.id))" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: ["user": user.id]) }
}

/// The password was right and a second factor is needed. Grants no access.
public struct MFAChallenge: Sendable, Equatable {
    let token: String
    public let expiresAt: Date?
}

extension MFAChallenge: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "MFAChallenge" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }
}

public enum SecondFactor: Sendable, Equatable {
    /// From an authenticator app.
    case code(String)
    case recoveryCode(String)
}
