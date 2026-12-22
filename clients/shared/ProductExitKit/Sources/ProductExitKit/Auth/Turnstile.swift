import Foundation

/// What the bot check is for. The server refuses a token made for something else. As in `server/internal/turnstile`.
public enum BotCheckAction: String, Sendable {
    case login, signup
    /// Working out a valuation, which stores nothing.
    case valuation
    /// Emailing the valuation report, which stores the figures with the address.
    case valuationReport = "valuation_report"
    case newsletter
}

/// Cloudflare's bot check, which the server may require at sign-in and signup. It is a web page: `BotCheckView` shows it.
enum Turnstile {
    /// The public key of the bot check, or nil when the server has none.
    static func siteKey(from client: APIClient) async throws -> String? {
        struct Settings: Decodable { let turnstileSiteKey: String? }
        let settings: Settings = try await client.get("/api/v1/settings")
        guard let key = settings.turnstileSiteKey, !key.isEmpty else { return nil }
        // It is written into a script, so nothing but the characters a key has.
        guard key.wholeMatch(of: /[A-Za-z0-9_\-]+/) != nil else { throw APIError.decoding("Bad Turnstile site key.") }
        return key
    }

    static let handlerName = "turnstile"

    enum Event: Equatable {
        case token(String)
        case expired
        case failed

        init?(message: Any) {
            guard let body = message as? [String: String] else { return nil }
            switch body["type"] {
            case "token":
                guard let value = body["value"], !value.isEmpty else { return nil }
                self = .token(value)
            case "expired": self = .expired
            case "failed": self = .failed
            default: return nil
            }
        }
    }

    /// Load this with the server's origin as its base URL: Cloudflare checks the host against the key's.
    /// - Parameter siteKey: from `siteKey(from:)`.
    static func html(siteKey: String, action: BotCheckAction) -> String {
        """
        <!doctype html>
        <html lang="en"><head><meta charset="utf-8">
        <meta name="viewport" content="width=device-width, initial-scale=1">
        <title>Bot check</title></head>
        <body style="margin:0"><div id="widget"></div>
        <script>
        function post(type, value) {
          window.webkit.messageHandlers.\(handlerName).postMessage({ type: type, value: value || '' });
        }
        function ready() {
          turnstile.render('#widget', {
            sitekey: '\(siteKey)', action: '\(action.rawValue)', size: 'flexible', theme: 'light',
            callback: function (token) { post('token', token); },
            'expired-callback': function () { post('expired'); },
            'error-callback': function () { post('failed'); }
          });
        }
        </script>
        <script src="https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit&onload=ready"
          onerror="post('failed')"></script>
        </body></html>
        """
    }
}
