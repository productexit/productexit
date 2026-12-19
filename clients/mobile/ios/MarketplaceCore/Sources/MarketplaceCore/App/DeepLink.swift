import Foundation

/// A link to the website that the app opens itself. `apple-app-site-association` in `clients/web` must claim the same ones.
public enum DeepLink: Hashable, Sendable {
    /// From the email that confirms an address. The token is a secret.
    case verifyEmail(token: String)

    /// Nil for anything the website should handle.
    /// - Parameter host: the website's, which is also the API's.
    public init?(_ url: URL, host: String) {
        guard let parts = URLComponents(url: url, resolvingAgainstBaseURL: true), parts.scheme?.lowercased() == "https",
              parts.host?.lowercased() == host.lowercased(), parts.port ?? 443 == 443, parts.user == nil, parts.password == nil
        else { return nil }
        switch parts.path {
        case "/verify-email", "/verify-email/":
            guard let token = parts.queryItems?.first(where: { $0.name == "token" })?.value, !token.isEmpty else { return nil }
            self = .verifyEmail(token: token)
        default:
            return nil
        }
    }
}

extension DeepLink: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String {
        switch self {
        case .verifyEmail: "DeepLink.verifyEmail"
        }
    }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }
}
