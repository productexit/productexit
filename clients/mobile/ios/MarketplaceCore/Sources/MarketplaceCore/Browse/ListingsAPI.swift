import Foundation
import ProductExitKit

/// `GET /api/v1/listings`. Public: it works signed out.
@MainActor
public final class ListingsAPI {
    public static let pageSize = 24

    private let client: APIClient
    private let preferredCurrency: String?
    /// What to ask prices in. Nil until the server has said which it supports.
    private var currency: String??

    public init(client: APIClient, preferredCurrency: String? = Locale.current.currency?.identifier) {
        self.client = client
        self.preferredCurrency = preferredCurrency
    }

    public func page(text: String, offset: Int) async throws -> ListingPage {
        var query = [
            URLQueryItem(name: "sort", value: "newest"),
            URLQueryItem(name: "limit", value: String(Self.pageSize)),
            URLQueryItem(name: "offset", value: String(offset)),
        ]
        if !text.isEmpty { query.append(URLQueryItem(name: "q", value: text)) }
        if let currency = try await displayCurrency() { query.append(URLQueryItem(name: "currency", value: currency)) }
        return try await client.get("/api/v1/listings", query: query)
    }

    private struct Settings: Decodable {
        let supportedCurrencies: [String]
    }

    /// The person's currency, if the server converts to it: it refuses a search that names any other.
    private func displayCurrency() async throws -> String? {
        if let currency { return currency }
        guard let preferredCurrency else { return nil }
        do {
            let settings: Settings = try await client.get("/api/v1/settings")
            let found = settings.supportedCurrencies.contains(preferredCurrency) ? preferredCurrency : nil
            currency = .some(found)
            return found
        } catch let error as APIError where !error.isNetwork {
            return nil // Converted prices are a nicety. Ask again with the next page.
        }
        // Without a connection the search would fail too, after a second timeout.
    }
}
