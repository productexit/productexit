import Foundation

/// Other companies' pages that the app opens in a browser sheet of its own.
public enum WebPage {
    /// Where Stripe checks someone's identity.
    public static let stripeHosts = ["stripe.com"]

    /// Whether `url` is a secure page on one of `hosts`, or on a subdomain of one.
    public static func isAllowed(_ url: URL, hosts: [String]) -> Bool {
        guard let parts = URLComponents(url: url, resolvingAgainstBaseURL: true), parts.scheme?.lowercased() == "https",
              parts.user == nil, parts.password == nil, parts.port ?? 443 == 443, let host = parts.host?.lowercased()
        else { return false }
        return hosts.contains { host == $0 || host.hasSuffix(".\($0)") }
    }
}
