import Foundation
import Network

/// Where the API is. Build it from the app's Info.plist with `fromMainBundle()`.
public struct APIConfiguration: Sendable, Equatable {
    /// The Info.plist key that holds the base URL.
    public static let infoPlistKey = "PEAPIBaseURL"

    /// Plain http is for local development: debug builds only, and only to a local or private address.
    public static var allowsLocalHTTPByDefault: Bool {
        #if DEBUG
        true
        #else
        false
        #endif
    }

    public enum ConfigurationError: Error, Equatable, CustomStringConvertible {
        case missing
        case invalid(String)

        public var description: String {
            switch self {
            case .missing:
                "\(APIConfiguration.infoPlistKey) is missing from Info.plist. Set it from a build setting, such as https://example.com."
            case .invalid(let reason):
                "\(APIConfiguration.infoPlistKey) is not usable: \(reason)"
            }
        }
    }

    /// Scheme, host and port only.
    public let baseURL: URL

    /// - Parameter baseURL: an origin such as `https://example.com`, with no path.
    public init(
        baseURL: String,
        allowsLocalHTTP: Bool = APIConfiguration.allowsLocalHTTPByDefault
    ) throws(ConfigurationError) {
        let text = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { throw .missing }
        guard !text.contains("$(") else { throw .invalid("the build setting was not substituted.") }
        guard let parts = URLComponents(string: text),
              let scheme = parts.scheme?.lowercased(),
              let host = parts.host?.lowercased(), !host.isEmpty
        else { throw .invalid("it must be a full URL such as https://example.com.") }
        guard parts.path.isEmpty || parts.path == "/",
              parts.query == nil, parts.fragment == nil, parts.user == nil, parts.password == nil
        else { throw .invalid("it must be only a scheme, host and port.") }
        switch scheme {
        case "https":
            break
        case "http":
            guard Self.isLocal(host) else { throw .invalid("http is allowed only for localhost, .local names and private addresses.") }
            guard allowsLocalHTTP else { throw .invalid("http is allowed only in debug builds.") }
        default:
            throw .invalid("it must start with https.")
        }
        var origin = URLComponents()
        origin.scheme = scheme
        origin.host = parts.host
        origin.port = parts.port
        guard let url = origin.url else { throw .invalid("it must be a full URL such as https://example.com.") }
        self.baseURL = url
    }

    public init(
        infoDictionary: [String: Any],
        allowsLocalHTTP: Bool = APIConfiguration.allowsLocalHTTPByDefault
    ) throws(ConfigurationError) {
        guard let value = infoDictionary[Self.infoPlistKey] as? String else { throw .missing }
        try self.init(baseURL: value, allowsLocalHTTP: allowsLocalHTTP)
    }

    /// Reads the app's Info.plist and stops the app with an explanation when the URL is missing or invalid.
    public static func fromMainBundle() -> APIConfiguration {
        do {
            return try APIConfiguration(infoDictionary: Bundle.main.infoDictionary ?? [:])
        } catch {
            fatalError(String(describing: error))
        }
    }

    /// The origin as text. The Keychain item is filed under it, so a token is only ever sent to the host that issued it.
    public var origin: String { baseURL.absoluteString }

    /// This machine, a `.local` name, or an address in a private or link-local range. A real phone reaches
    /// the developer's Mac through one of the last two.
    private static func isLocal(_ host: String) -> Bool {
        let bare = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if bare == "localhost" || bare.hasSuffix(".local") { return true }
        // Only a complete address counts: "10.0.0.1.example.com" is a public name.
        if let v4 = IPv4Address(bare) {
            let b = [UInt8](v4.rawValue)
            return bare == v4.debugDescription && (
                b[0] == 127 || b[0] == 10 || (b[0] == 172 && (16...31).contains(b[1]))
                    || (b[0] == 192 && b[1] == 168) || (b[0] == 169 && b[1] == 254)
            )
        }
        if let v6 = IPv6Address(bare) {
            let b = [UInt8](v6.rawValue)
            return v6 == .loopback || b[0] & 0xFE == 0xFC || (b[0] == 0xFE && b[1] & 0xC0 == 0x80)
        }
        return false
    }
}
