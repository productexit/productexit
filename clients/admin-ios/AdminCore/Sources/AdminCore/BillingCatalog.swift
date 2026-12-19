import Foundation
import ProductExitKit

public enum BillingKind: String, ServerEnum { case oneTime = "one_time", subscription, unknown }
public enum BillingInterval: String, ServerEnum { case none = "", month, year, unknown }
public enum SubjectType: String, ServerEnum { case listing, user, unknown }

/// Something Product Exit sells. Code knows it by its key.
public struct BillingProduct: Decodable, Equatable, Identifiable, Sendable {
    public let key: String
    public let name: String
    public let description: String
    public let kind: BillingKind
    let amountCents: Int64
    public let currency: String
    public let interval: BillingInterval
    public let active: Bool
    public let synced: Bool
    let metadata: [String: JSONValue]

    public var id: String { key }
    public var price: Money { Money(cents: amountCents, currency: currency) }
    public var subject: SubjectType { metadata["subject"]?.string == "listing" ? .listing : .user }
    public var priceText: String {
        let every = kind == .subscription ? (interval == .year ? "per year" : "per month") : "one-time"
        return "\(price.formatted()) \(every)"
    }
}

/// The product form. Settings it doesn't show go back as they came.
public struct ProductDraft: Equatable, Sendable {
    private static let pro = "buyer_pro"

    public var key = ""
    public var name = ""
    public var description = ""
    public var kind = BillingKind.oneTime
    public var amount = ""
    public var currency = "usd"
    public var interval = BillingInterval.month
    public var isActive = true
    public var subject = SubjectType.user
    /// How long a one-time purchase lasts. Blank for no end.
    public var days = ""
    public var isPro = false
    private var metadata: [String: JSONValue] = [:]

    public init() {}

    public init(editing product: BillingProduct) {
        key = product.key
        name = product.name
        description = product.description
        kind = product.kind
        amount = FormParsing.text(cents: product.amountCents, currency: product.currency)
        currency = product.currency
        interval = product.interval == .year ? .year : .month
        isActive = product.active
        subject = product.subject
        days = product.metadata["duration_days"]?.int.map(String.init) ?? ""
        isPro = product.metadata["grants"]?.string == Self.pro
        metadata = product.metadata
    }

    public var canBePro: Bool { kind == .subscription && subject == .user }
    public var cents: Int64? { FormParsing.cents(amount, currency: currency) }
    private var dayCount: Int? { FormParsing.wholeNumber(days).flatMap { $0 > 0 ? $0 : nil } }

    public var isValid: Bool {
        !key.trimmingSpaces.isEmpty && !name.trimmingSpaces.isEmpty && name.count <= 120 && description.count <= 500
            && cents != nil && currency.count == 3 && (kind != .oneTime || days.trimmingSpaces.isEmpty || dayCount != nil)
    }

    struct Body: Encodable {
        let name: String, description: String, kind: BillingKind, amountCents: Int64, currency: String, interval: String, active: Bool
        let metadata: [String: JSONValue]
    }

    var body: Body? {
        guard isValid, let cents else { return nil }
        var metadata = metadata
        metadata["subject"] = .string(subject.rawValue)
        metadata["duration_days"] = kind == .oneTime ? dayCount.map { .int(Int64($0)) } : nil
        // Boosts and extra seats are grants too, and this form doesn't show them.
        if canBePro, isPro { metadata["grants"] = .string(Self.pro) } else if metadata["grants"] == .string(Self.pro) { metadata["grants"] = nil }
        return Body(
            name: name, description: description, kind: kind, amountCents: cents, currency: currency,
            interval: kind == .subscription ? interval.rawValue : "", active: isActive, metadata: metadata
        )
    }
}

public enum CatalogAPI {
    private static let path = "/api/v1/admin/billing/products"

    public static func list(_ client: APIClient) async throws -> [BillingProduct] {
        struct Answer: Decodable { let products: [BillingProduct] }
        return try await client.get(path, as: Answer.self).products
    }

    /// Creates or updates the Stripe product and price too.
    public static func save(_ client: APIClient, key: String, _ draft: ProductDraft) async throws {
        guard let body = draft.body else { throw APIError.response(.init(status: 400, code: .validationFailed, message: "Check the form.")) }
        try await client.send(.put, "\(path)/\(key.trimmingSpaces)", body: body)
    }
}
