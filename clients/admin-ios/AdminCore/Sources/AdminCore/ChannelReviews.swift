import Foundation
import ProductExitKit

public enum ChannelReviewStatus: String, ServerEnum {
    case pending, approved, declined, withdrawn, superseded, unknown

    /// Approving says only that staff looked at the exports, never that the revenue is verified.
    public var label: String {
        switch self {
        case .pending: "To review"
        case .approved: "Reviewed by staff"
        case .declined: "Declined"
        case .withdrawn: "Withdrawn"
        case .superseded: "Replaced"
        case .unknown: "Unknown"
        }
    }
}

/// The revenue exports a social channel's seller asked staff to look at.
public struct ChannelReview: Decodable, Equatable, Identifiable, Sendable {
    public struct File: Decodable, Equatable, Identifiable, Sendable {
        public let id: String
        public let fileName: String
        public let sizeBytes: Int64
    }

    public let id: String
    public let status: ChannelReviewStatus
    let monthlyRevenueCents: Int64
    /// Days without a time, like "2026-10-01".
    let periodFrom: String
    let periodTo: String
    public let submittedAt: Date
    public let decidedAt: Date?
    /// Why it was declined.
    public let reason: String
    public let files: [File]
    public let productName: String
    public let channelUrl: String
    let currency: String
    public let sellerId: String
    public let sellerName: String
    public let sellerEmail: String
    /// How many other products claim the same channel.
    public let otherProducts: Int

    /// What the seller says the channel makes a month, in the listing's currency.
    public var claimedRevenue: Money { Money(cents: monthlyRevenueCents, currency: currency) }

    /// "Oct 1, 2026 to Nov 30, 2026". The same days wherever the phone is.
    public var period: String { "\(Self.day(periodFrom)) to \(Self.day(periodTo))" }

    private static func day(_ text: String) -> String {
        guard let date = try? Date(text, strategy: Date.ISO8601FormatStyle(timeZone: .gmt).year().month().day()) else { return text }
        return date.formatted(Date.FormatStyle(locale: Locale(identifier: "en_US"), timeZone: .gmt).month(.abbreviated).day().year())
    }

    /// Where the channel is, if the address really is YouTube's: the seller typed it.
    public var channelLink: URL? {
        guard let url = URL(string: channelUrl), url.scheme == "https", let host = url.host()?.lowercased(),
              host == "youtube.com" || host.hasSuffix(".youtube.com")
        else { return nil }
        return url
    }

    /// Nil when nobody else claims the channel.
    public var otherClaims: String? {
        switch otherProducts {
        case ...0: nil
        case 1: "1 other product claims this channel. Find out whose it is before you approve."
        default: "\(otherProducts) other products claim this channel. Find out whose it is before you approve."
        }
    }
}

public enum ChannelReviewsAPI {
    private static let path = "/api/v1/admin/channel-reviews"

    /// The server lists pending, approved and declined ones, 200 at most.
    public static func list(_ client: APIClient, status: ChannelReviewStatus) async throws -> [ChannelReview] {
        struct Answer: Decodable { let reviews: [ChannelReview] }
        return try await client.get(path, query: .present(("status", status.rawValue)), as: Answer.self).reviews
    }

    /// The server logs every download.
    public static func file(_ client: APIClient, reviewID: String, fileID: String) async throws -> Data {
        try await client.data(.get, "\(path)/\(reviewID)/files/\(fileID)")
    }

    public static func approve(_ client: APIClient, id: String) async throws {
        try await client.send(.post, "\(path)/\(id)/decision", body: ["decision": "approve"])
    }

    public static func decline(_ client: APIClient, id: String, reason: String) async throws {
        try await client.send(.post, "\(path)/\(id)/decision", body: ["decision": "decline", "reason": reason])
    }
}
