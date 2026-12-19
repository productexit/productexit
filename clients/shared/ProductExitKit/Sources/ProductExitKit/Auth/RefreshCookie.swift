import Foundation

enum RefreshCookie {
    static let name = "bts_refresh"

    /// The token a response sets, or nil when it sets none or clears it.
    ///
    /// URLSession joins several Set-Cookie headers with commas, and Expires has a comma too, so a cookie
    /// is recognised by its name at the start or after a comma. The value is base64url, which has neither.
    static func token(in response: HTTPResponse) -> String? {
        guard let header = response.header("Set-Cookie") else { return nil }
        let pattern = /(?:^|,)\s*bts_refresh=([^;,]*)/
        guard let last = header.matches(of: pattern).last else { return nil }
        let value = last.1.trimmingCharacters(in: CharacterSet(charactersIn: "\" "))
        return value.isEmpty ? nil : value
    }
}
