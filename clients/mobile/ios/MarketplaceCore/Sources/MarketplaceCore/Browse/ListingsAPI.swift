import Foundation
import ProductExitKit

/// `GET /api/v1/listings`. Public: it works signed out.
@MainActor
public final class ListingsAPI {
    public static let pageSize = 24

    let client: APIClient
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

    /// One page of the listings `filter` matches, in the currency it names (`ListingFilter.priced(in:)`): a search
    /// sends the same one on every page, so prices are never converted halfway down.
    public func page(_ filter: ListingFilter, offset: Int) async throws -> ListingPage {
        try await client.get("/api/v1/listings", query: query(filter, limit: Self.pageSize, offset: offset))
    }

    /// How many listings `filter` matches, for "Show N results".
    public func count(_ filter: ListingFilter) async throws -> Int {
        let page: ListingPage = try await client.get("/api/v1/listings", query: query(filter, limit: 1, offset: 0))
        return page.total
    }

    /// What the price bounds are typed in when the filter doesn't say: the person's currency, when the server
    /// converts to it. Nil means each listing's own currency, or that settings couldn't be read: the next call asks again.
    public func priceCurrency() async -> String? {
        try? await displayCurrency()
    }

    private func query(_ filter: ListingFilter, limit: Int, offset: Int) -> [URLQueryItem] {
        filter.query + [
            URLQueryItem(name: "limit", value: String(limit)),
            URLQueryItem(name: "offset", value: String(offset)),
        ]
    }

    /// The person's currency, if the server converts to it: it refuses a search that names any other.
    private func displayCurrency() async throws -> String? {
        try await currencies.supported(chosenCurrency() ?? deviceCurrency)
    }
}
