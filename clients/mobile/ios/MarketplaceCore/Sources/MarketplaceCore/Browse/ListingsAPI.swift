import Foundation
import ProductExitKit

/// `GET /api/v1/listings`. Public: it works signed out.
@MainActor
public final class ListingsAPI {
    public static let pageSize = 24

    let client: APIClient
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

    /// One page of the listings `filter` matches. Without a currency of its own, prices are shown, and price bounds
    /// read, in the person's: so the website sends it.
    public func page(_ filter: ListingFilter, offset: Int) async throws -> ListingPage {
        try await client.get("/api/v1/listings", query: query(filter, limit: Self.pageSize, offset: offset))
    }

    /// How many listings `filter` matches, for "Show N results".
    public func count(_ filter: ListingFilter) async throws -> Int {
        let page: ListingPage = try await client.get("/api/v1/listings", query: query(filter, limit: 1, offset: 0))
        return page.total
    }

    /// What the price bounds are typed in when the filter doesn't say: the person's currency, when the server
    /// converts to it. Nil means each listing's own currency.
    public func priceCurrency() async -> String? {
        try? await displayCurrency()
    }

    private func query(_ filter: ListingFilter, limit: Int, offset: Int) async throws -> [URLQueryItem] {
        var filter = filter
        if filter.currency == nil { filter.currency = try await displayCurrency() }
        return filter.query + [
            URLQueryItem(name: "limit", value: String(limit)),
            URLQueryItem(name: "offset", value: String(offset)),
        ]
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
