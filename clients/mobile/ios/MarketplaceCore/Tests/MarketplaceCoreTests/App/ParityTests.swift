import Foundation
import Testing

/// What a buyer can do on the website before a deal, the app can do too: every endpoint they could reach is called by
/// the app, or is on the list below with why not and when.
@Suite struct ParityTests {
    /// When an endpoint the app doesn't call comes to it.
    enum Stage: CustomStringConvertible {
        /// Deal rooms.
        case three
        /// Selling: Studio.
        case four
        /// Purchases (in-app purchase or the website), referrals and Pro teams.
        case five
        /// Never in the app: what browsers, crawlers, emails or the server's own pages use.
        case website
        /// The app reaches it through an address the server sends, never one it builds.
        case byAddress
        /// Never in the app: for the staff app.
        case staff

        var description: String {
            switch self {
            case .three: "stage 3"
            case .four: "stage 4"
            case .five: "stage 5"
            case .website: "website only"
            case .byAddress: "by address"
            case .staff: "staff app"
            }
        }
    }

    /// The endpoints a buyer can reach that the app doesn't call, by path as `openapi.yaml` has it.
    static let notCalled: [String: (Stage, String)] = [
        "/health": (.website, "for the load balancer and monitoring"),
        "/health/ready": (.website, "for deploys and monitoring"),
        "/api/v1/auth/password-reset/confirm": (.website, "the link in a reset email opens the website (stage 1)"),
        "/api/v1/auth/login/mfa/reset-identity": (.website, "the email from support sends people to the website (stage 1)"),
        "/api/v1/auth/password": (.website, "the website's; the app sends its refresh token itself to POST /me/password, which keeps its session (AGENTS.md)"),
        "/api/v1/boosts/survey": (.website, "a page the server shows from a link in the boost email"),
        "/api/v1/email/unsubscribe": (.website, "a page the server shows from a link in an email"),
        "/api/v1/me/staff-alerts": (.staff, "push alerts in the admin app (clients/admin-ios)"),
        "/api/v1/me/background-check": (.five, "background checks are stage 5 (spec)"),
        "/api/v1/avatars/{userId}": (.byAddress, "answers carry avatarUrl; ImageAddress loads it"),
        "/api/v1/logos/{productId}": (.byAddress, "answers carry logoUrl; ProductLogo loads it"),
        "/api/v1/product-images/{imageId}": (.byAddress, "answers carry each gallery image's url"),
        "/api/v1/email-images/{name}": (.byAddress, "pictures in emails, loaded by mail programs"),
        "/api/v1/nda/template": (.four, "the seller's NDA settings in Studio"),
        "/api/v1/billing/products": (.five, "the catalog: in-app purchase or the website"),
        "/api/v1/billing/checkout": (.five, "Stripe Checkout"),
        "/api/v1/billing/checkout/{sessionId}": (.five, "the return from Stripe Checkout"),
        "/api/v1/me/billing": (.five, "/account/billing opens ComingNotice"),
        "/api/v1/me/billing/portal": (.five, "/account/billing opens ComingNotice"),
        "/api/v1/integrations/github/callback": (.three, "a buyer proves a GitHub account for a repository handover in the deal room"),
        "/api/v1/me/github": (.three, "the GitHub account for a repository handover"),
        "/api/v1/me/github/link": (.three, "the GitHub account for a repository handover"),
        "/api/v1/oauth/stripe/callback": (.four, "Stripe Connect's redirect, when a seller links revenue (a browser redirect)"),
        "/api/v1/seo/render": (.website, "nginx's page shells for crawlers"),
        "/api/v1/og/listings/{file}": (.website, "link-preview images for other sites; the app has the listing itself"),
        "/robots.txt": (.website, "for crawlers"),
        "/sitemap.xml": (.website, "for crawlers"),
        "/sitemaps/{name}": (.website, "for crawlers"),
        "/api/v1/csp-report": (.website, "browsers report content security policy breaches"),
        "/r/{code}": (.five, "a referral link, read by the signup page; referrals are /account/referrals"),
        "/api/v1/me/referrals": (.five, "/account/referrals opens ComingNotice"),
        "/api/v1/me/referrals/tax-form": (.five, "referral payouts"),
        "/api/v1/managed-sale/threshold": (.four, "a seller asks for a managed sale in Studio"),
        "/api/v1/service-requests/{requestId}/cancel": (.three, "used inside the deal room"),
        "/api/v1/service-requests/{requestId}/data-room": (.five, "paid add-ons: the reviewer's view of a data room"),
        "/api/v1/service-requests/{requestId}/deliverable": (.three, "used inside the deal room"),
        "/api/v1/waitlist": (.website, "the website shows it instead of the marketplace while waitlist_mode is on, before launch; the app ships after"),
        "/api/v1/newsletter/confirm": (.website, "the confirmation link in the email opens the website"),
        "/api/v1/me/team": (.five, "Pro team seats: /account/team opens ComingNotice"),
        "/api/v1/me/team/invites": (.five, "Pro team seats"),
        "/api/v1/me/team/invites/{inviteId}": (.five, "Pro team seats"),
        "/api/v1/me/team/members/{memberId}": (.five, "Pro team seats"),
        "/api/v1/me/team/leave": (.five, "Pro team seats"),
        "/api/v1/team-invites/accept": (.five, "an emailed team invitation; Pro team seats"),
    ]

    /// Paths the app builds from parts, by the parts that must all be in its sources, with interpolations as `{}`.
    static let builtFromParts: [String: [String]] = [
        "/api/v1/listings/{listingId}/nda": [#""/api/v1/listings/{}""#, #""{}/nda""#],
        "/api/v1/listings/{listingId}/nda/document": [#""/api/v1/listings/{}""#, #""{}/nda/document""#],
        "/api/v1/listings/{listingId}/nda/sign": [#""/api/v1/listings/{}""#, #""{}/nda/sign""#],
        "/api/v1/listings/{listingId}/data-room/questions": [#""/api/v1/listings/{}/data-room""#, #"path + "/questions""#],
        "/api/v1/listings/{listingId}/data-room/questions/{questionId}/close": [
            #""/api/v1/listings/{}/data-room""#, #"path + "/questions/{}/close""#,
        ],
        "/api/v1/legal/{kind}/versions/{version}": [#""/api/v1/legal/{}""#, #""/versions/{}""#],
    ]

    /// Called paths with more than one method, by method, with how the app sends each (interpolations as `{}`). A new
    /// method on one of them fails `everyMethodOfACalledPathIsSent` until it is sent or listed.
    static let methodCalls: [String: [String: String]] = [
        "/api/v1/me": ["get": #"get("/api/v1/me")"#, "patch": #".patch, "/api/v1/me","#],
        "/api/v1/me/settings": ["get": #"get("/api/v1/me/settings")"#, "put": #"put("/api/v1/me/settings","#],
        "/api/v1/me/buyer-profile": ["get": #"get("/api/v1/me/buyer-profile")"#, "put": #"put("/api/v1/me/buyer-profile","#],
        "/api/v1/me/blocks/{userId}": ["put": #".put, "/api/v1/me/blocks/{}")"#, "delete": #".delete, "/api/v1/me/blocks/{}")"#],
        "/api/v1/messages/{messageId}/like": [
            "put": #".put, "/api/v1/messages/{}/like")"#, "delete": #".delete, "/api/v1/messages/{}/like")"#,
        ],
        "/api/v1/listings/{listingId}/watch": [
            "put": #".put, "/api/v1/listings/{}/watch")"#, "delete": #".delete, "/api/v1/listings/{}/watch")"#,
        ],
        "/api/v1/me/saved-searches": ["get": #"get("/api/v1/me/saved-searches")"#, "post": #"post("/api/v1/me/saved-searches","#],
        "/api/v1/me/saved-searches/{searchId}": [
            "patch": #"patch("/api/v1/me/saved-searches/{}","#, "delete": #".delete, "/api/v1/me/saved-searches/{}")"#,
        ],
    ]

    /// Not for buyers before a deal: the admin portal, other services' webhooks, Studio (stage 4) and deal rooms (stage 3).
    static func isOutOfScope(_ path: String) -> Bool {
        ["/api/v1/admin", "/api/v1/webhooks", "/api/v1/studio", "/api/v1/deals"].contains {
            path == $0 || path.hasPrefix($0 + "/")
        }
    }

    @Test func everyBuyerEndpointIsUsedOrExcluded() throws {
        let sources = try Self.appSources()
        let paths = try Self.specPaths().filter { !Self.isOutOfScope($0.key) }
        #expect(paths.count > 100, "openapi.yaml wasn't read")
        let unaccounted = paths.keys.filter {
            !Self.isCalled($0, in: sources) && Self.notCalled[$0] == nil
        }.sorted().map { "\(paths[$0]!.joined(separator: " ").uppercased()) \($0)" }
        #expect(unaccounted.isEmpty, "Call these from MarketplaceCore, or add them to notCalled with a reason and a stage:\n\(unaccounted.joined(separator: "\n"))")
    }

    /// The list stays true: what it names exists, is in scope, and isn't called after all.
    @Test func theExclusionsAreCurrent() throws {
        let sources = try Self.appSources()
        let paths = try Self.specPaths()
        for path in Self.notCalled.keys.sorted() {
            #expect(paths[path] != nil, "\(path) is no longer in openapi.yaml")
            #expect(!Self.isOutOfScope(path), "\(path) is out of scope anyway")
            #expect(!Self.isCalled(path, in: sources), "\(path) is called now: take it off notCalled")
        }
        for path in Self.builtFromParts.keys.sorted() {
            #expect(paths[path] != nil, "\(path) is no longer in openapi.yaml")
            #expect(!sources.contains(Self.literal(path)), "\(path) is written out now: take it off builtFromParts")
        }
        #expect(Set(Self.notCalled.keys).isDisjoint(with: Self.builtFromParts.keys))
    }

    /// Paths are matched without their method, so each method of a called path with several is checked here.
    @Test func everyMethodOfACalledPathIsSent() throws {
        let sources = try Self.appSources()
        let spec = try Self.specPaths()
        for (path, methods) in spec.sorted(by: { $0.key < $1.key })
        where methods.count > 1 && !Self.isOutOfScope(path) && Self.isCalled(path, in: sources) {
            let calls = Self.methodCalls[path] ?? [:]
            #expect(Set(calls.keys) == Set(methods), "\(path): list how the app sends \(methods.sorted()) in methodCalls")
            for (method, call) in calls.sorted(by: { $0.key < $1.key }) {
                #expect(sources.contains(call), "\(method.uppercased()) \(path) isn't sent as \(call)")
            }
        }
        for path in Self.methodCalls.keys.sorted() { #expect((spec[path]?.count ?? 0) > 1, "\(path) has one method now") }
    }

    /// App Review refuses an app that reads as unfinished (guideline 2.1): nothing on screen says something is still to come.
    @Test func nothingSaysItIsStillToCome() throws {
        let app = repository.appending(path: "clients/mobile/ios/ProductExit")
        let files = try #require(FileManager.default.enumerator(at: app, includingPropertiesForKeys: nil))
            .compactMap { $0 as? URL }.filter { $0.pathExtension == "swift" }
        #expect(files.count > 20, "no views found")
        for file in files {
            for line in try String(contentsOf: file, encoding: .utf8).split(separator: "\n")
            where !line.trimmingCharacters(in: .whitespaces).hasPrefix("//") {
                for phrase in ["NotInTheAppYet", "not in the app yet", "for now", "coming soon"] {
                    #expect(!line.localizedCaseInsensitiveContains(phrase), "\(file.lastPathComponent): \(line)")
                }
            }
        }
        let root = try String(contentsOf: app.appending(path: "App/RootView.swift"), encoding: .utf8)
        #expect(root.contains("SavedView(") && root.contains("InboxView("))
    }

    @Test func theMatchingReadsInterpolationsAsParameters() {
        let source = Self.normalized(#"client.get("/api/v1/listings/\(ListingRoute(id: id).ref)/watch")"#)
        #expect(source == #"client.get("/api/v1/listings/{}/watch")"#)
        #expect(Self.isCalled("/api/v1/listings/{listingId}/watch", in: source))
        #expect(!Self.isCalled("/api/v1/listings/{listingId}", in: source))
        #expect(Self.isCalled("/api/v1/listings", in: #"get("/api/v1/listings?x")"#))
    }

    // MARK: Plumbing

    /// Each path in `openapi.yaml` with its methods.
    static func specPaths() throws -> [String: [String]] {
        let spec = try String(contentsOf: repository.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        var paths: [String: [String]] = [:]
        var current: String?
        for line in spec.split(separator: "\n", omittingEmptySubsequences: false) {
            if line.hasPrefix("  /"), line.hasSuffix(":"), !line.dropFirst(2).contains(" ") {
                let path = String(line.dropFirst(2).dropLast())
                current = path
                paths[path] = []
            } else if let first = line.first, first != " " {
                current = nil
            } else if let path = current, line.hasPrefix("    "), !line.hasPrefix("     ") {
                let key = line.trimmingCharacters(in: .whitespaces).dropLast()
                if ["get", "post", "put", "patch", "delete"].contains(key) { paths[path]?.append(String(key)) }
            }
        }
        return paths
    }

    /// MarketplaceCore and ProductExitKit, whose session makes the sign-in calls.
    static func appSources() throws -> String {
        var text = ""
        for folder in ["clients/mobile/ios/MarketplaceCore/Sources", "clients/shared/ProductExitKit/Sources"] {
            let root = repository.appending(path: folder)
            let files = try #require(FileManager.default.enumerator(at: root, includingPropertiesForKeys: nil))
            for case let file as URL in files where file.pathExtension == "swift" {
                text += try String(contentsOf: file, encoding: .utf8) + "\n"
            }
        }
        #expect(text.count > 100_000, "the app's sources weren't read")
        return normalized(text)
    }

    /// Every `\(…)` as `{}`, nested parentheses included.
    static func normalized(_ source: String) -> String {
        var out = ""
        var rest = Substring(source)
        while let start = rest.range(of: #"\("#) {
            out += rest[..<start.lowerBound]
            var depth = 1
            var index = start.upperBound
            while index < rest.endIndex, depth > 0 {
                if rest[index] == "(" { depth += 1 } else if rest[index] == ")" { depth -= 1 }
                index = rest.index(after: index)
            }
            out += "{}"
            rest = rest[index...]
        }
        return out + rest
    }

    /// `/listings/{listingId}` as the app writes it: `"/listings/{}`.
    static func literal(_ path: String) -> String {
        "\"" + path.replacing(/\{[^}]+\}/, with: "{}")
    }

    static func isCalled(_ path: String, in sources: String) -> Bool {
        let literal = literal(path)
        if sources.contains(literal + "\"") || sources.contains(literal + "?") { return true }
        return builtFromParts[path]?.allSatisfy(sources.contains) ?? false
    }
}
