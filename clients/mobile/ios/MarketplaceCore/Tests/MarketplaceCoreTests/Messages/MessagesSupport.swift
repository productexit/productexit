import Foundation
import ProductExitKit
@testable import MarketplaceCore

/// The fixtures follow `server/api/openapi.yaml` and what the dev API answers.
enum Fixture {
    static let time = "2026-12-19T11:24:48.938114-07:00"

    static func summary(_ id: String = "c1", unread: Int = 0, role: String = "buyer", last: String = "Is it **still** for sale?") -> String {
        #"""
        {"id":"\#(id)","listingId":"l1","listingName":"Invoicely","role":"\#(role)",
         "other":{"id":"u2","displayName":"Sam Lee","avatarUrl":""},
         "lastMessage":"\#(last)","lastMessageAt":"\#(time)","unreadCount":\#(unread)}
        """#
    }

    static func inbox(_ rows: String...) -> HTTPResponse { .json(#"{"conversations":[\#(rows.joined(separator: ","))]}"#) }

    static func message(
        _ id: String, from sender: String, body: String = "Hello", liked: Bool = false, likes: Int = 0, reported: Bool = false,
        removed: Bool = false, attachments: String = ""
    ) -> String {
        #"""
        {"id":"\#(id)","senderId":"\#(sender)","body":"\#(body)","removed":\#(removed),"createdAt":"\#(time)",
         "likeCount":\#(likes),"likedByMe":\#(liked),"reportedByMe":\#(reported),"attachments":[\#(attachments)],"futureField":1}
        """#
    }

    static let buyer = #"""
    {"id":"u2","displayName":"Sam Lee","avatarUrl":"","buyerType":"company","budgetMinCents":5000000,"budgetMaxCents":25000000,
     "currency":"USD","identityVerified":true,"backgroundClear":false,"proofOfFunds":true,"proofTier":"50k_250k",
     "memberSince":"2024-03-01T00:00:00Z","acquisitions":2,"responseRateBps":8500,"ratingAverage":4.5,"ratingCount":3,"proBuyer":true}
    """#

    static func conversation(
        _ id: String = "c1", unread: Int = 0, role: String = "buyer", blocked: Bool = false, buyer: String = "null", messages: [String]
    ) -> HTTPResponse {
        let summary = summary(id, unread: unread, role: role).dropLast()
        return .json(#"{"conversation":\#(summary),"messages":[\#(messages.joined(separator: ","))],"buyer":\#(buyer),"blockedByMe":\#(blocked)}}"#)
    }

    static let sent = HTTPResponse.json(#"{"conversationId":"c1","messageId":"m9"}"#, status: 201)
    static let done = HTTPResponse(status: 204)
}

extension URLRequest {
    /// The parts of a multipart body, as (name, filename, bytes) in the order sent.
    var formParts: [(name: String, filename: String?, data: Data)] {
        guard let type = value(forHTTPHeaderField: "Content-Type"), let range = type.range(of: "boundary="),
              let body = httpBody else { return [] }
        let boundary = Data("--\(type[range.upperBound...])".utf8)
        var parts: [(String, String?, Data)] = []
        var rest = body[...]
        while let start = rest.range(of: boundary) {
            rest = rest[start.upperBound...]
            guard let end = rest.range(of: boundary) else { break }
            let part = rest[..<end.lowerBound]
            guard let split = part.range(of: Data("\r\n\r\n".utf8)) else { continue }
            let head = String(decoding: part[..<split.lowerBound], as: UTF8.self)
            var data = Data(part[split.upperBound...])
            if data.suffix(2) == Data("\r\n".utf8) { data.removeLast(2) }
            func value(_ key: String) -> String? {
                guard let found = head.range(of: "\(key)=\"") else { return nil }
                return String(head[found.upperBound...].prefix { $0 != "\"" })
            }
            parts.append((value("name") ?? "", value("filename"), data))
        }
        return parts
    }
}
