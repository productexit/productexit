import Foundation
import Testing
@testable import ProductExitKit

@Suite struct ValueTests {
    private struct Box: Decodable { let at: Date }
    private func date(_ text: String) throws -> Date {
        try APIJSON.decoder().decode(Box.self, from: Data(#"{"at":"\#(text)"}"#.utf8)).at
    }

    @Test func datesWithAndWithoutFractions() throws {
        let base = try date("2026-12-10T13:10:23Z")
        #expect(base.timeIntervalSince1970 == 1_796_908_223)
        for (text, extra) in [(".5", 0.5), (".123", 0.123), (".123456", 0.123456), (".123456789", 0.123456789)] {
            let got = try date("2026-12-10T13:10:23\(text)Z")
            #expect(abs(got.timeIntervalSince(base) - extra) < 0.000_01)
        }
        #expect(try date("2026-12-10T06:10:23-07:00") == base)
        #expect(abs(try date("2026-12-10T15:10:23.25+02:00").timeIntervalSince(base) - 0.25) < 0.000_01)
        for bad in ["", "yesterday", "2026-12-10", "2026-12-10T13:10:23.Z"] {
            #expect(throws: (any Error).self) { try date(bad) }
        }
    }

    @Test func unknownEnumValuesDecode() throws {
        let user = try APIJSON.decoder().decode(User.self, from: Data("""
        {"id":"1","email":"e","displayName":"d","platformRole":"superadmin","kycStatus":"new-thing",
         "backgroundCheckStatus":"clear","expertise":null,"future":{"x":1},"createdAt":"2026-01-01T00:00:00.123456Z"}
        """.utf8))
        #expect(user.platformRole == .unknown)
        #expect(!user.platformRole.isStaff)
        #expect(user.kycStatus == .unknown)
        #expect(user.backgroundCheckStatus == .clear)
        #expect(user.expertise == [])
        #expect(user.createdAt != nil)
    }

    @Test func tokensAreNeverPrinted() throws {
        let session = try APIJSON.decoder().decode(Session.self, from: Reply.session(access: "SECRET").body)
        let challenge = MFAChallenge(token: "SECRET", expiresAt: nil)
        for value in [session, challenge] as [Any] {
            var dumped = ""
            dump(value, to: &dumped)
            #expect(!"\(value) \(String(reflecting: value)) \(dumped) \([value])".contains("SECRET"))
        }
    }

    @Test func cookieParsing() {
        func token(_ header: String?) -> String? {
            RefreshCookie.token(in: HTTPResponse(status: 200, headers: header.map { ["set-cookie": $0] } ?? [:]))
        }
        #expect(token(nil) == nil)
        #expect(token("bts_refresh=abc-_9; Path=/api/v1/auth") == "abc-_9")
        #expect(token("other=1; Expires=Thu, 10 Dec 2026 00:00:00 GMT, bts_refresh=abc; Path=/") == "abc")
        #expect(token("bts_refresh=abc; Path=/, other=1") == "abc")
        #expect(token("bts_refresh=; Max-Age=0") == nil)
        #expect(token("xbts_refresh=abc") == nil)
        #expect(token("other=bts_refresh=abc") == nil)
    }

    @Test func keychainQuery() {
        let store = KeychainRefreshTokenStore(service: "com.x", account: "https://api.test")
        #expect(store.query[kSecAttrService] as? String == "com.x")
        #expect(store.query[kSecAttrAccount] as? String == "https://api.test")
        #expect(store.values(for: "t")[kSecAttrAccessible] as! CFString == kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly)
    }
}

@Suite struct MoneyTests {
    let us = Locale(identifier: "en_US")

    @Test func matchesTheWeb() {
        // The cases in clients/web/src/lib/money.test.ts.
        #expect(Money(cents: 1_250_000, currency: "USD").formatted(locale: us) == "$12,500.00")
        #expect(Money(cents: 5000, currency: "JPY").formatted(locale: us) == "¥5,000")
        #expect(Money(cents: 6_400_000, currency: "USD").formatted(trimZeroFraction: true, locale: us) == "$64,000")
        #expect(Money(cents: 214_050, currency: "USD").formatted(trimZeroFraction: true, locale: us) == "$2,140.50")
    }

    @Test func edges() {
        #expect(Money(cents: 0, currency: "usd").formatted(locale: us) == "$0.00")
        #expect(Money(cents: -1, currency: "USD").formatted(locale: us) == "-$0.01")
        #expect(Money(cents: 1234, currency: "KWD").formatted(locale: us).contains("1.234"))
        // Exact where a Double is not.
        #expect(Money(cents: .max, currency: "USD").formatted(locale: us) == "$92,233,720,368,547,758.07")
        #expect(Money(cents: .min, currency: "USD").formatted(locale: us) == "-$92,233,720,368,547,758.08")
        #expect(Money(cents: 5_900_000, currency: "EUR").formattedApproximate(locale: us) == "≈ €59,000")
    }
}

@Suite struct ConfigurationTests {
    private func error(_ url: String, local: Bool = true) -> APIConfiguration.ConfigurationError? {
        do { _ = try APIConfiguration(baseURL: url, allowsLocalHTTP: local); return nil } catch { return error }
    }

    static let localURLs = [
        "http://localhost:8080", "http://127.0.0.1:8080", "http://[::1]:8080", "http://wills-mac.local:8080", "http://Wills-Mac.LOCAL:8080",
        "http://10.0.0.5:8080", "http://10.255.255.255", "http://172.16.0.1:8080", "http://172.31.255.1:8080",
        "http://192.168.1.20:8080", "http://169.254.10.1:8080", "http://[fd12:3456::1]:8080", "http://[fe80::1]:8080",
    ]

    @Test(arguments: localURLs) func plainHTTPForLocalHostsInDebugOnly(url: String) {
        #expect(error(url, local: true) == nil)
        #expect(error(url, local: false) == .invalid("http is allowed only in debug builds."))
    }

    @Test(arguments: [
        "http://productexit.com", "http://8.8.8.8", "http://172.15.0.1", "http://172.32.0.1", "http://192.169.1.1", "http://11.0.0.1",
        "http://100.64.0.1", "http://10.0.0.1.example.com", "http://192.168.1.1.nip.io", "http://localhost.example.com", "http://local",
        "http://notlocalhost", "http://010.0.0.1", "http://10.1", "http://167772161", "http://[2001:db8::1]", "http://[::ffff:8.8.8.8]",
    ]) func plainHTTPIsRefusedElsewhere(url: String) {
        #expect(error(url) == .invalid("http is allowed only for localhost, .local names and private addresses."))
    }

    @Test func httpsAnywhere() throws {
        #expect(try APIConfiguration(baseURL: " https://productexit.com/ ", allowsLocalHTTP: false).baseURL.absoluteString == "https://productexit.com")
        #expect(error("https://192.168.1.20:8443", local: false) == nil)
    }

    @Test(arguments: ["", "   "]) func missing(url: String) { #expect(error(url) == .missing) }

    @Test(arguments: [
        "$(PE_API_BASE_URL)", "productexit.com", "https://", "https:", "ftp://x.com", "https://x.com/api", "https://x.com?a=1",
        "https://user:pw@x.com", "https://x.com#f",
    ]) func invalid(url: String) { #expect(error(url) != nil) }

    @Test func infoPlist() throws {
        #expect(throws: APIConfiguration.ConfigurationError.missing) { try APIConfiguration(infoDictionary: [:]) }
        #expect(throws: APIConfiguration.ConfigurationError.missing) { try APIConfiguration(infoDictionary: ["PEAPIBaseURL": 1]) }
        #expect(try APIConfiguration(infoDictionary: ["PEAPIBaseURL": "https://x.com"]).origin == "https://x.com")
    }

    /// The tests are a debug build.
    @Test func debugBuildsAllowLocalHTTP() { #expect(APIConfiguration.allowsLocalHTTPByDefault) }
}
