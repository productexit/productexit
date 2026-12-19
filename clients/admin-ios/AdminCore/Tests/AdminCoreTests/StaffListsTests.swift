import AdminCore
import Foundation
import ProductExitKit
import Testing

private struct Answers: HTTPTransport {
    let body: @Sendable (URL) -> String
    func send(_ request: URLRequest) async throws -> HTTPResponse {
        HTTPResponse(status: 200, body: Data(body(request.url!).utf8))
    }
}

private struct NoTokens: RefreshTokenStore {
    func load() throws -> String? { nil }
    func save(_ token: String) throws {}
    func delete() throws {}
}

private func client(_ body: @escaping @Sendable (URL) -> String) throws -> APIClient {
    let config = try APIConfiguration(baseURL: "https://api.test")
    let transport = Answers(body: body)
    return APIClient(
        configuration: config, session: AuthSession(configuration: config, store: NoTokens(), transport: transport),
        transport: transport
    )
}

struct StaffListsTests {
    @Test func users() async throws {
        let client = try client { url in
            #expect(url.path == "/api/v1/admin/users")
            #expect(url.query == "limit=50&offset=50&q=ann")
            return """
            {"users":[{"id":"1","email":"ann@x.test","displayName":"Ann","platformRole":"admin","kycStatus":"verified",
              "suspendedAt":null,"suspensionReason":"","createdAt":"2026-12-01T10:00:00.123456Z"},
             {"id":"2","email":"b@x.test","displayName":"Bo","platformRole":"user","kycStatus":"new_value",
              "suspendedAt":"2026-12-02T10:00:00Z","suspensionReason":"x","createdAt":"2026-12-01T10:00:00Z"}],"total":99}
            """
        }
        let page = try await StaffUsersAPI.page(client, text: "ann", cursor: "50")
        #expect(page.items.map(\.displayName) == ["Ann", "Bo"])
        #expect(page.items.map(\.isSuspended) == [false, true])
        #expect(page.next == "52")
        #expect(page.total == 99)
    }

    @Test func theLastPageOfUsersHasNoNext() async throws {
        let client = try client { _ in #"{"users":[],"total":0}"# }
        #expect(try await StaffUsersAPI.page(client, text: "", cursor: nil).next == nil)
    }

    @Test func listings() async throws {
        let client = try client { url in
            #expect(url.path == "/api/v1/admin/listings")
            return """
            {"listings":[{"id":"1","productId":"p","name":"App","sellerId":"s","sellerName":"Ann","status":"pending_review",
              "listingType":"auction","askingPriceCents":6400000,"currency":"USD","publishedAt":null,
              "submittedAt":"2026-12-02T10:00:00Z","createdAt":"2026-12-01T10:00:00Z","offerCount":2,"openFlags":1,
              "verifications":["domain"]}],"nextCursor":""}
            """
        }
        let page = try await StaffListingsAPI.page(client, text: "", cursor: nil)
        let listing = try #require(page.items.first)
        #expect(listing.status == .pendingReview)
        #expect(listing.listingType == .auction)
        #expect(listing.price == Money(cents: 6_400_000, currency: "USD"))
        #expect(listing.when.label == "Submitted")
        #expect(page.next == nil)
    }
}

private struct Row: Identifiable, Equatable { let id: Int }

@MainActor
struct StaffSearchTests {
    private func ids(_ search: StaffSearch<Row>) -> [Int]? {
        if case .allowed(let rows)? = search.state.value { rows.map(\.id) } else { nil }
    }

    @Test func pagesWithoutRepeats() async {
        let search = StaffSearch<Row>(debounce: .zero) { _, cursor in
            cursor == nil ? StaffPage(items: [Row(id: 1), Row(id: 2)], next: "a", total: 3)
                : StaffPage(items: [Row(id: 2), Row(id: 3)], next: nil)
        }
        await search.show("")
        #expect(ids(search) == [1, 2])
        #expect(search.total == 3)
        await search.loadMore()
        #expect(ids(search) == [1, 2, 3])
        #expect(search.next == nil)
    }

    @Test func twoFactorRequired() async {
        let search = StaffSearch<Row>(debounce: .zero) { _, _ in
            throw APIError.response(.init(status: 403, code: .mfaRequired, message: "m"))
        }
        await search.show("")
        #expect(search.state.value == .twoFactorRequired)
    }

    /// Never old results under a new search.
    @Test func aFailedSearchClearsTheOldResults() async {
        let search = StaffSearch<Row>(debounce: .zero) { text, _ in
            if text == "x" { throw APIError.invalidRequest("no") }
            return StaffPage(items: [Row(id: 1)], next: nil)
        }
        await search.show("")
        await search.show("x")
        #expect(ids(search) == nil)
        await search.show("")
        #expect(ids(search) == [1])
    }

    @Test func aFailedRefreshKeepsTheResults() async {
        var fails = false
        let search = StaffSearch<Row>(debounce: .zero) { _, _ in
            if fails { throw APIError.invalidRequest("no") }
            return StaffPage(items: [Row(id: 1)], next: nil)
        }
        await search.show("")
        fails = true
        await search.reload()
        #expect(ids(search) == [1])
        #expect(search.reloadError != nil)
    }

    /// A new filter with the same text asks again, and never shows the old filter's rows.
    @Test func aNewFilterAsksAgain() async {
        let search = StaffSearch<Row>(debounce: .zero) { _, _ in StaffPage(items: [], next: nil) }
        await search.show("a", scope: "open") { _, _ in StaffPage(items: [Row(id: 1)], next: nil) }
        #expect(ids(search) == [1])
        await search.show("a", scope: "closed") { _, _ in throw APIError.invalidRequest("no") }
        #expect(ids(search) == nil)
        await search.show("a", scope: "open") { _, _ in StaffPage(items: [Row(id: 2)], next: nil) }
        #expect(ids(search) == [2])
    }
}
