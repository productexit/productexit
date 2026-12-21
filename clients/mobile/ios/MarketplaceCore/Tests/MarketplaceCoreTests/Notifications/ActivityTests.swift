import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/notifications"
private let readPath = "/api/v1/me/notifications/read"
private let countPath = "/api/v1/me/notifications/unread-count"

enum ActivityFixture {
    static func item(_ id: String, read: Bool = false, link: String = "/listings/20000102-0000-4000-8000-000000000102") -> String {
        #"""
        {"id":"\#(id)","kind":"offer_countered","title":"Your offer on Invoicely has a reply","body":"Sam countered at $40,000",
         "link":"\#(link)","readAt":\#(read ? #""2026-12-20T10:00:00Z""# : "null"),"createdAt":"2026-12-19T11:24:48.938114-07:00"}
        """#
    }

    static func page(_ items: String..., next: String = "") -> HTTPResponse {
        .json(#"{"notifications":[\#(items.joined(separator: ","))],"nextCursor":"\#(next)"}"#)
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ActivityTests {
    private let server = FakeServer()

    @Test func pagesNewestFirst() async throws {
        server[path] = ActivityFixture.page(ActivityFixture.item("n1"), ActivityFixture.item("n2", read: true), next: "cur2")
        server[countPath] = .json(#"{"count":1}"#)
        let activity = Activity(session: await server.signedIn())
        await activity.load()
        let rows = try #require(activity.state.value)
        #expect(rows.map(\.id) == ["n1", "n2"] && rows[0].isUnread && !rows[1].isUnread && activity.canLoadMore)
        #expect(rows[0].title == "Your offer on Invoicely has a reply" && rows[0].body == "Sam countered at $40,000")
        #expect(activity.unreadCount == 1)

        server[path] = ActivityFixture.page(ActivityFixture.item("n3"))
        await activity.loadMore()
        #expect(activity.state.value?.map(\.id) == ["n1", "n2", "n3"] && !activity.canLoadMore)
        let query = server.requests(to: path).last?.url?.query() ?? ""
        #expect(query.contains("cursor=cur2"))
    }

    @Test func aRowIsReadWhenOpened() async throws {
        server[path] = ActivityFixture.page(ActivityFixture.item("n1"), ActivityFixture.item("n2"))
        server[countPath] = .json(#"{"count":2}"#)
        server[readPath] = HTTPResponse(status: 204)
        let activity = Activity(session: await server.signedIn())
        await activity.load()
        let row = try #require(activity.state.value?.first)
        let link = await activity.open(row)
        #expect(link == .listing(ListingRoute("/listings/20000102-0000-4000-8000-000000000102")!))
        #expect(activity.state.value?.first?.isUnread == false && activity.unreadCount == 1)
        #expect(server.bodies(to: readPath).last?["ids"] as? [String] == ["n1"])

        // Opening it again sends nothing more.
        _ = await activity.open(try #require(activity.state.value?.first))
        #expect(server.requests(to: readPath).count == 1)
    }

    @Test func markAllRead() async {
        server[path] = ActivityFixture.page(ActivityFixture.item("n1"), ActivityFixture.item("n2"))
        server[countPath] = .json(#"{"count":2}"#)
        server[readPath] = HTTPResponse(status: 204)
        let activity = Activity(session: await server.signedIn())
        await activity.load()
        #expect(await activity.markAllRead() == nil)
        #expect(activity.state.value?.allSatisfy { !$0.isUnread } == true && activity.unreadCount == 0)
        #expect(server.bodies(to: readPath).last?["all"] as? Bool == true)
        #expect(server.bodies(to: readPath).last?.count == 1)

        server[readPath] = .error(500, "INTERNAL", "Something went wrong.")
        #expect(await activity.markAllRead() == "Something went wrong.")
    }

    @Test func aFirstLoadThatFailsCanBeRetriedAndAFailedReloadKeepsTheList() async {
        server[path] = .error(500, "INTERNAL", "Something went wrong.")
        let activity = Activity(session: await server.signedIn())
        await activity.load()
        #expect(activity.state == .failed(message: "Something went wrong."))
        server[path] = ActivityFixture.page(ActivityFixture.item("n1"))
        await activity.load()
        #expect(activity.state.value?.count == 1)
        server.failure = URLError(.notConnectedToInternet)
        await activity.load()
        #expect(activity.state.value?.count == 1 && activity.reloadError != nil)
    }

    @Test func itShowsNothingToAnotherAccount() async {
        server[path] = ActivityFixture.page(ActivityFixture.item("n1"))
        server[countPath] = .json(#"{"count":1}"#)
        let session = await server.signedIn("u1")
        let activity = Activity(session: session)
        await activity.load()
        await session.signOut()
        await server.signIn("u2", to: session)
        #expect(activity.state == .failed(message: Conversations.otherAccount) && activity.unreadCount == 0)
    }

    /// A notification about a listing that has since gone: its page says so, never a blank screen.
    @Test func aLinkWhoseListingIsGoneSaysSo() async throws {
        let link = AppLink(path: "/listings/tallymatch-20000102?src=email")
        guard case .listing(let route) = link else { Issue.record("not a listing: \(link)"); return }
        server["/api/v1/listings/tallymatch-20000102"] = .error(404, "NOT_FOUND", "Listing not found.")
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(route: route, currency: nil, counted: $0) }
        await page.loadIfNeeded()
        #expect(page.state == .missing(message: "Listing not found."))
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct UnreadCountsTests {
    private let server = FakeServer()

    /// The Inbox tab's badge: conversations with unread messages, plus unread activity.
    @Test func theInboxBadgeCountsMessagesAndActivity() async {
        server["/api/v1/me/conversations/unread"] = .json(#"{"count":2}"#)
        server[countPath] = .json(#"{"count":3}"#)
        let session = await server.signedIn()
        let counts = UnreadCounts(session: session)
        await counts.load()
        #expect(counts.messages == 2 && counts.activity == 3 && counts.inbox == 5)

        server.failure = URLError(.notConnectedToInternet)
        await counts.load()
        #expect(counts.inbox == 5) // a failure keeps the last counts

        counts.update(activity: 0)
        #expect(counts.inbox == 2)

        await session.signOut()
        #expect(counts.inbox == 0 && counts.activity == 0)
    }

    @Test func anAnswerForSomeoneWhoLeftIsDropped() async {
        server["/api/v1/me/conversations/unread"] = .json(#"{"count":2}"#)
        server[countPath] = .json(#"{"count":3}"#)
        let session = await server.signedIn()
        let counts = UnreadCounts(session: session)
        server.hold(countPath)
        let loading = Task { await counts.load() }
        await server.waitForRequest(to: countPath)
        await session.signOut()
        server.release(countPath)
        await loading.value
        #expect(counts.inbox == 0)
    }
}
