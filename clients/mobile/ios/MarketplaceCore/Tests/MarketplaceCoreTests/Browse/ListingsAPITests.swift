import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

@MainActor
@Suite struct ListingsAPITests {
    /// What they chose in Account comes first. The server refuses a currency it doesn't know, so that is never asked for.
    @Test(arguments: [(nil, "EUR"), ("USD", "USD"), ("XXX", nil)] as [(String?, String?)])
    func asksForPricesInTheChosenCurrency(chosen: String?, asked: String?) async throws {
        let server = FakeServer()
        server["/api/v1/settings"] = .json(#"{"supportedCurrencies":["USD","EUR"]}"#)
        server["/api/v1/listings"] = .json(#"{"listings":[],"total":0,"limit":24,"offset":0}"#)
        let api = ListingsAPI(client: server.session().client, preferredCurrency: "EUR", chosenCurrency: { chosen })
        _ = try await api.page(ListingFilter().priced(in: await api.priceCurrency()), offset: 0)
        let url = try #require(server.requests(to: "/api/v1/listings").first?.url)
        let query = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems
        #expect(query?.first { $0.name == "currency" }?.value == asked)
    }

    private func query(_ server: FakeServer) throws -> [URLQueryItem] {
        let url = try #require(server.requests(to: "/api/v1/listings").last?.url)
        return URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
    }

    /// As the website: bounds typed in the person's currency are read in it, so it goes with them.
    @Test func priceBoundsTypedInTheDisplayCurrencySendIt() async throws {
        let server = FakeServer()
        server["/api/v1/settings"] = .json(#"{"supportedCurrencies":["USD","EUR"]}"#)
        server["/api/v1/listings"] = .json(#"{"listings":[],"total":0,"limit":24,"offset":0}"#)
        let api = ListingsAPI(client: server.session().client, preferredCurrency: "EUR")
        var draft = FilterDraft(ListingFilter(), currency: await api.priceCurrency())
        draft[text: .minPrice] = "50000"
        draft[text: .maxPrice] = "90000"
        var filter = try #require(draft.result)
        _ = try await api.page(filter, offset: 48)
        #expect(try query(server) == [
            URLQueryItem(name: "minPriceCents", value: "5000000"), URLQueryItem(name: "maxPriceCents", value: "9000000"),
            URLQueryItem(name: "currency", value: "EUR"), URLQueryItem(name: "sort", value: "newest"),
            URLQueryItem(name: "limit", value: "24"), URLQueryItem(name: "offset", value: "48"),
        ])
        // A currency the filter names wins.
        filter.currency = "USD"
        _ = try await api.page(filter, offset: 0)
        #expect(try query(server).filter { $0.name == "currency" } == [URLQueryItem(name: "currency", value: "USD")])
    }

    @Test func withoutACurrencyTheServerConvertsToNoneIsSent() async throws {
        let server = FakeServer()
        server["/api/v1/settings"] = .json(#"{"supportedCurrencies":["USD"]}"#)
        server["/api/v1/listings"] = .json(#"{"listings":[],"total":0,"limit":24,"offset":0}"#)
        let api = ListingsAPI(client: server.session().client, preferredCurrency: "JPY")
        #expect(await api.priceCurrency() == nil)
        _ = try await api.page(ListingFilter().priced(in: await api.priceCurrency()), offset: 0)
        #expect(try query(server).map(\.name) == ["sort", "limit", "offset"])
    }

    @Test func thePriceCurrencyIsAskedAgainAfterAFailedRead() async throws {
        let server = FakeServer()
        server["/api/v1/settings"] = .error(500, "INTERNAL", "Try again.")
        let api = ListingsAPI(client: server.session().client, preferredCurrency: "EUR")
        #expect(await api.priceCurrency() == nil)
        server["/api/v1/settings"] = .json(#"{"supportedCurrencies":["USD","EUR"]}"#)
        #expect(await api.priceCurrency() == "EUR")
    }

    @Test func aPageSendsOnlyTheCurrencyItsFilterNames() async throws {
        let server = FakeServer()
        server["/api/v1/settings"] = .json(#"{"supportedCurrencies":["USD","EUR"]}"#)
        server["/api/v1/listings"] = .json(#"{"listings":[],"total":0,"limit":24,"offset":0}"#)
        let api = ListingsAPI(client: server.session().client, preferredCurrency: "EUR")
        _ = try await api.page(ListingFilter(), offset: 24)
        #expect(try query(server).map(\.name) == ["sort", "limit", "offset"])
    }
}
