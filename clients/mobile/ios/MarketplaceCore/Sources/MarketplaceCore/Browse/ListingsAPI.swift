import Foundation
import ProductExitKit

/// `GET /api/v1/listings`. Public: it works signed out.
@MainActor
public final class ListingsAPI {
    public static let pageSize = 24

    private let client: APIClient
    private let deviceCurrency: String?
    private let chosenCurrency: @MainActor () -> String?
    private let currencies: SupportedCurrencies

    /// - Parameter chosenCurrency: what they chose in their account to see prices in, if they did.
    public init(
        client: APIClient, preferredCurrency: String? = Locale.current.currency?.identifier,
        chosenCurrency: @escaping @MainActor () -> String? = { nil }
    ) {
        self.client = client
        deviceCurrency = preferredCurrency
        self.chosenCurrency = chosenCurrency
        currencies = SupportedCurrencies(client: client)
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

    /// The person's currency, if the server converts to it: it refuses a search that names any other.
    private func displayCurrency() async throws -> String? {
        try await currencies.supported(chosenCurrency() ?? deviceCurrency)
    }
}
