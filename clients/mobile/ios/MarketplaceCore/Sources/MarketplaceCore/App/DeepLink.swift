import Foundation

/// A link to the website that iOS gives the app (a universal link). `apple-app-site-association` in `clients/web` must
/// claim the same ones: `/verify-email` with a token, `/listings/*`, `/u/*` and `/messages/*`.
public struct DeepLink: Hashable, Sendable {
    /// Where it opens.
    public let link: AppLink

    /// Nil for anything the website should handle.
    /// - Parameter host: the website's, which is also the API's.
    public init?(_ url: URL, host: String) {
        guard let parts = URLComponents(url: url, resolvingAgainstBaseURL: true), parts.scheme?.lowercased() == "https",
              parts.host?.lowercased() == host.lowercased(), parts.port ?? 443 == 443, parts.user == nil, parts.password == nil
        else { return nil }
        let query = parts.percentEncodedQuery.map { "?\($0)" } ?? ""
        switch parts.path {
        case "/verify-email", "/verify-email/":
            guard case .verifyEmail(let token) = AppLink(path: "/verify-email" + query) else { return nil }
            link = .verifyEmail(token: token)
        case let path where ["/listings/", "/u/", "/messages/"].contains(where: { path.hasPrefix($0) && path.count > $0.count }):
            link = AppLink(path: path + query)
        default:
            return nil
        }
    }
}

extension DeepLink: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "DeepLink(\(link))" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }
}
