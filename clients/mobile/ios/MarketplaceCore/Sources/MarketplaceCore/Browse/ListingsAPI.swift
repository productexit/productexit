import Foundation
import ProductExitKit

/// `GET /api/v1/listings`. Public: it works signed out.
@MainActor
public final class ListingsAPI {
    public static let pageSize = 24

    private let client: APIClient
    private let deviceCurrency: String?
    private let chosenCurrency: @MainActor () -> String?
    /// What the server converts prices to. Nil until it has said.
    private var supported: [String]?

    /// - Parameter chosenCurrency: what they chose in their account to see prices in, if they did.
    public init(
        client: APIClient, preferredCurrency: String? = Locale.current.currency?.identifier,
        chosenCurrency: @escaping @MainActor () -> String? = { nil }
    ) {
        self.client = client
        deviceCurrency = preferredCurrency
        self.chosenCurrency = chosenCurrency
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
        guard let wanted = chosenCurrency() ?? deviceCurrency else { return nil }
        if supported == nil {
            do {
                let settings: Settings = try await client.get("/api/v1/settings")
                supported = settings.supportedCurrencies
            } catch let error as APIError where !error.isNetwork {
                return nil // Converted prices are a nicety. Ask again with the next page.
            }
            // Without a connection the search would fail too, after a second timeout.
        }
        return supported?.contains(wanted) == true ? wanted : nil
    }
}
