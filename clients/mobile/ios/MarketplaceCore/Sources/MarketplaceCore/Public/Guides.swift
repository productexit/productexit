import Foundation
import ProductExitKit

/// A guide in the list: articles for people buying or selling a software business, shipped with the server.
public struct GuideSummary: Decodable, Hashable, Identifiable, Sendable {
    public let slug: String
    public let title: String
    public let description: String
    /// "2026-03-14".
    let date: String
    public let author: String
    public let tags: [String]

    public var id: String { slug }

    /// The day it is dated, as written, in the reader's style. Nil when the server's date can't be read.
    public func dateText(locale: Locale = .current) -> String? {
        guard let day = GuideDate.day(date) else { return nil }
        var style = Date.FormatStyle(date: .abbreviated, time: .omitted).locale(locale)
        style.timeZone = .gmt
        return day.formatted(style)
    }

    /// "Mar 14, 2026 · selling, valuation".
    public func byline(locale: Locale = .current) -> String {
        ([dateText(locale: locale)] + [tags.isEmpty ? nil : tags.joined(separator: ", ")]).compactMap { $0 }
            .joined(separator: " · ")
    }
}

/// A guide with its text, in markdown.
public struct Guide: Decodable, Sendable {
    public let summary: GuideSummary
    public let body: String

    public init(from decoder: any Decoder) throws {
        summary = try GuideSummary(from: decoder)
        body = try decoder.container(keyedBy: Key.self).decode(String.self, forKey: .body)
    }

    private enum Key: CodingKey { case body }
}

enum GuideDate {
    static func day(_ text: String) -> Date? {
        var strategy = Date.ISO8601FormatStyle().year().month().day()
        strategy.timeZone = .gmt
        return try? Date(text, strategy: strategy)
    }
}

/// `GET /api/v1/guides`. No account needed.
public struct GuidesAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Newest first, without their text.
    public func list() async throws -> [GuideSummary] {
        struct Answer: Decodable { let guides: [GuideSummary] }
        let answer: Answer = try await client.get("/api/v1/guides")
        return answer.guides
    }

    public func guide(slug: String) async throws -> Guide {
        struct Answer: Decodable { let guide: Guide }
        let answer: Answer = try await client.get("/api/v1/guides/\(PathSegment.escaped(slug))")
        return answer.guide
    }
}

/// A public page of the website that the app shows itself, such as a link in a guide.
public enum PublicPage: Hashable, Sendable {
    case sold
    case sale(id: String)
    case story(id: String)
    case guides
    case guide(slug: String)
    case valuation
    case newsletter
    case profile(userID: String)

    /// Nil for anything the app doesn't show itself, which opens on the website.
    /// - Parameter host: the website's, which is also the API's. A link with no host is to the website.
    public init?(link url: URL, host: String) {
        guard let parts = URLComponents(url: url, resolvingAgainstBaseURL: true), parts.user == nil, parts.password == nil
        else { return nil }
        if let linkHost = parts.host {
            guard ["https", "http"].contains(parts.scheme?.lowercased() ?? ""), linkHost.lowercased() == host.lowercased()
            else { return nil }
        } else if parts.scheme != nil || !parts.path.hasPrefix("/") {
            return nil
        }
        let segments = parts.path.split(separator: "/", omittingEmptySubsequences: true).map(String.init)
        switch segments.count {
        case 1:
            switch segments[0] {
            case "sold": self = .sold
            case "guides": self = .guides
            case "valuation": self = .valuation
            case "newsletter": self = .newsletter
            default: return nil
            }
        case 2:
            switch segments[0] {
            case "sold" where segments[1] != "stories": self = .sale(id: segments[1])
            case "guides": self = .guide(slug: segments[1])
            case "u": self = .profile(userID: segments[1])
            default: return nil
            }
        case 3 where segments[0] == "sold" && segments[1] == "stories":
            self = .story(id: segments[2])
        default:
            return nil
        }
    }
}

/// Where a link on a public page goes.
public enum PublicLinkTarget: Hashable, Sendable {
    /// A page the app shows itself.
    case page(PublicPage)
    case listing(ListingRoute)
    /// Elsewhere on the website, which the app doesn't have yet: `ComingNotice` says so. With its query.
    case website(path: String)
    /// Another site, or an email address: Safari or Mail.
    case external(URL)

    /// Nil for a link that must not be followed, such as a script or an address with a password.
    /// - Parameter host: the website's, which is also the API's. A link with no host is to the website.
    public init?(_ url: URL, host: String) {
        guard let parts = URLComponents(url: url, resolvingAgainstBaseURL: true), parts.user == nil, parts.password == nil
        else { return nil }
        let scheme = parts.scheme?.lowercased()
        let isOurs: Bool
        if let linkHost = parts.host {
            guard scheme == "https" || scheme == "http" else { return nil }
            isOurs = linkHost.lowercased() == host.lowercased()
        } else if scheme == "mailto" {
            self = .external(url)
            return
        } else {
            guard scheme == nil, parts.path.hasPrefix("/") else { return nil }
            isOurs = true
        }
        guard isOurs else {
            self = .external(url)
            return
        }
        // The same map as notifications and universal links. Public pages only open what works signed out.
        let path = parts.path + (parts.percentEncodedQuery.map { "?\($0)" } ?? "")
        switch AppLink(path: path) {
        case .page(let page): self = .page(page)
        case .profile(let userID): self = .page(.profile(userID: userID))
        case .listing(let route): self = .listing(route)
        default: self = .website(path: path)
        }
    }
}
