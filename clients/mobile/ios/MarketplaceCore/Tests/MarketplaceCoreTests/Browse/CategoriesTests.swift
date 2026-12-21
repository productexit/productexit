import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

@MainActor
@Suite struct CategoriesTests {
    private let legal = #"{"category":"legal","label":"Legal","intro":"First  line\n of one.\n\n  Second.\n \n\n","listings":3}"#

    @Test func readsCategoriesWithTheirCountsAndIntro() async throws {
        let server = FakeServer()
        server["/api/v1/categories"] = .json(#"{"categories":[\#(legal),{"category":"space","label":"Space","intro":"","listings":0,"extra":1}]}"#)
        server["/api/v1/categories/legal"] = .json(#"{"category":\#(legal)}"#)
        let api = ListingsAPI(client: server.session().client)
        let all = try await api.categories()
        #expect(all.map(\.category) == ["legal", "space"] && all[0].listings == 3)
        let one = try await api.category("legal")
        #expect(one.paragraphs == ["First line of one.", "Second."]) // as the web's introParagraphs
        #expect(one.heading == "Legal software and SaaS businesses for sale")
    }

    @Test func findsCategoriesByNameOrSlugAndKeepsTheChosenOnes() {
        let all = [
            CategoryPage(category: "food_and_beverage", label: "Food & beverage", intro: "", listings: 1),
            CategoryPage(category: "legal", label: "Legal", intro: "", listings: 2),
            CategoryPage(category: "real_estate", label: "Real estate", intro: "", listings: 0),
        ]
        #expect(CategoryPage.matching(" ", in: all, chosen: []) == all)
        #expect(CategoryPage.matching("FOOD", in: all, chosen: []).map(\.category) == ["food_and_beverage"])
        #expect(CategoryPage.matching("and bev", in: all, chosen: []).map(\.category) == ["food_and_beverage"])
        #expect(CategoryPage.matching("real", in: all, chosen: ["legal"]).map(\.category) == ["legal", "real_estate"])
    }

    @Test func readsTheFeaturedStripOfTheHomepageOrOfACategory() async throws {
        let server = FakeServer()
        server["/api/v1/listings/featured"] = .json(#"{"listings":[]}"#)
        let api = ListingsAPI(client: server.session().client)
        #expect(try await api.featured().isEmpty)
        _ = try await api.featured(category: "legal")
        let queries = server.requests(to: "/api/v1/listings/featured").map {
            URLComponents(url: $0.url!, resolvingAgainstBaseURL: false)?.queryItems ?? []
        }
        #expect(queries == [[], [URLQueryItem(name: "category", value: "legal")]])
    }

    @Test func aFeaturedCardSaysSoFirst() throws {
        #expect(ListingPresentation(try listing(["featured": true, "ndaRequired": true])).badges == [.featured, .nda])
        #expect(ListingPresentation(try listing()).badges.isEmpty)
        #expect(ListingPresentation.Badge.featured.label == "Featured")
    }
}
