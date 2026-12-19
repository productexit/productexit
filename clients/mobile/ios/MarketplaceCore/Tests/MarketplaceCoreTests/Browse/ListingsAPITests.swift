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
        _ = try await api.page(text: "", offset: 0)
        let url = try #require(server.requests(to: "/api/v1/listings").first?.url)
        let query = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems
        #expect(query?.first { $0.name == "currency" }?.value == asked)
    }
}
