import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct WatchlistTests {
    private let server = FakeServer()

    private func watchlist() async -> (Watchlist, SessionModel) {
        let session = await server.signedIn()
        server["/api/v1/settings"] = limitsReply
        return (Watchlist(session: session, limits: FreeLimits(client: session.client)), session)
    }

    @Test func theHeartChangesAtOnceAndStaysWhenTheServerAgrees() async {
        let (watchlist, _) = await watchlist()
        server[watchPath(listingA)] = HTTPResponse(status: 204)
        server.hold(watchPath(listingA))
        async let answer = watchlist.watch(listingID: listingA)
        await server.waitForRequest(to: watchPath(listingA))
        #expect(watchlist.isWatched(listingID: listingA) && watchlist.working == [listingA])
        server.release(watchPath(listingA))
        #expect(await answer)
        #expect(watchlist.isWatched(listingID: listingA) && watchlist.working.isEmpty && watchlist.problems.isEmpty)

        #expect(await watchlist.toggle(listingID: listingA))
        #expect(!watchlist.isWatched(listingID: listingA))
        #expect(server.requests(to: watchPath(listingA)).map(\.httpMethod) == ["PUT", "DELETE"])
        #expect(server.requests(to: watchPath(listingA)).allSatisfy { $0.httpBody == nil })
    }

    @Test func aRefusalPutsTheHeartBackWithTheReason() async {
        let (watchlist, _) = await watchlist()
        server[watchPath(listingA)] = .error(404, "NOT_FOUND", "Listing not found.")
        server.hold(watchPath(listingA))
        async let answer = watchlist.watch(listingID: listingA)
        await server.waitForRequest(to: watchPath(listingA))
        #expect(watchlist.isWatched(listingID: listingA))
        server.release(watchPath(listingA))
        #expect(await !answer)
        #expect(!watchlist.isWatched(listingID: listingA))
        #expect(watchlist.problems[listingA] == WatchProblem(title: "Couldn't watch this listing", message: "Listing not found."))
        watchlist.clearProblem(listingID: listingA)
        #expect(watchlist.problems.isEmpty)
    }

    @Test func unwatchingThatFailsFillsTheHeartAgain() async {
        let (watchlist, _) = await watchlist()
        watchlist.heard(listingID: listingA, watching: true)
        server[watchPath(listingA)] = .error(500, "INTERNAL", "Something went wrong.")
        #expect(await !watchlist.unwatch(listingID: listingA))
        #expect(watchlist.isWatched(listingID: listingA))
        #expect(watchlist.problems[listingA]?.title == "Couldn't stop watching this listing")
    }

    /// No price, link or button: only that it needs Pro, and the free plan's limit from /settings.
    @Test func overTheFreeLimitSaysItNeedsProWithTheLimit() async {
        let (watchlist, _) = await watchlist()
        server[watchPath(listingA)] = .error(
            403, "MEMBERSHIP_REQUIRED", "The free plan watches up to 25 listings. Upgrade to Pro for an unlimited watchlist, or remove one."
        )
        #expect(await !watchlist.watch(listingID: listingA))
        #expect(!watchlist.isWatched(listingID: listingA))
        let problem = watchlist.problems[listingA]
        #expect(problem?.title == "This needs a Pro membership.")
        #expect(problem?.message == "The free plan watches up to 25 listings. Remove one to watch another.")
        #expect(problem?.message.contains("Upgrade") == false)
    }

    @Test func withoutTheLimitItStillSaysItNeedsPro() async {
        let (watchlist, _) = await watchlist()
        server["/api/v1/settings"] = .error(500, "INTERNAL", "Try again.")
        server[watchPath(listingA)] = .error(403, "MEMBERSHIP_REQUIRED", "Upgrade to Pro.")
        await watchlist.watch(listingID: listingA)
        #expect(watchlist.problems[listingA] == WatchProblem(title: "This needs a Pro membership.", message: "Remove one to watch another."))
    }

    @Test func soldAndWithdrawnListingsStayLabelled() async throws {
        let (watchlist, _) = await watchlist()
        server["/api/v1/me/watchlist"] = watchlistReply(
            (listingA, "published"), (listingB, "sold"), (listingC, "withdrawn"),
            ("dddddddd-0000-4000-8000-000000000004", "under_offer"), ("eeeeeeee-0000-4000-8000-000000000005", "ended"),
            ("ffffffff-0000-4000-8000-000000000006", "paused_forever")
        )
        await watchlist.load()
        let list = try #require(watchlist.state.value)
        #expect(list.map(\.label) == [nil, "Sold", "Withdrawn", "Under offer", "Auction ended", "No longer listed"])
        #expect(list.map(\.isGone) == [false, true, true, false, false, false])
        #expect(list.map(\.listing.name).first == "Acme aaaa")
        // Every listing on it has a filled heart.
        #expect([listingA, listingB, listingC].allSatisfy(watchlist.isWatched))
    }

    @Test func aChangedHeartMakesTheListLoadAgain() async {
        let (watchlist, _) = await watchlist()
        server["/api/v1/me/watchlist"] = watchlistReply()
        await watchlist.loadIfStale()
        await watchlist.loadIfStale()
        #expect(server.requests(to: "/api/v1/me/watchlist").count == 1)
        server[watchPath(listingA)] = HTTPResponse(status: 204)
        await watchlist.watch(listingID: listingA)
        await watchlist.loadIfStale()
        #expect(server.requests(to: "/api/v1/me/watchlist").count == 2)
    }

    @Test func aFailedLoadSaysWhyAndARefreshKeepsTheList() async {
        let (watchlist, _) = await watchlist()
        server["/api/v1/me/watchlist"] = .error(500, "INTERNAL", "Try again later.")
        await watchlist.load()
        #expect(watchlist.state == .failed(message: "Try again later."))
        server["/api/v1/me/watchlist"] = watchlistReply((listingA, "published"))
        await watchlist.load()
        server["/api/v1/me/watchlist"] = .error(500, "INTERNAL", "Try again later.")
        await watchlist.load()
        #expect(watchlist.state.value?.count == 1 && watchlist.reloadError == "Try again later.")
    }

    @Test func theListingPageSaysWhetherTheyWatchIt() async {
        let (watchlist, _) = await watchlist()
        watchlist.heard(listingID: listingA, watching: true)
        #expect(watchlist.isWatched(listingID: listingA))
        watchlist.heard(listingID: listingA, watching: false)
        #expect(!watchlist.isWatched(listingID: listingA))
    }

    /// Nothing about one person's watchlist is shown to the next, even an answer that arrives after they change.
    @Test func someoneElseSigningInStartsAfresh() async {
        let (watchlist, session) = await watchlist()
        server["/api/v1/me/watchlist"] = watchlistReply((listingA, "published"))
        await watchlist.load()
        server[watchPath(listingB)] = HTTPResponse(status: 204)
        server.hold(watchPath(listingB))
        async let answer = watchlist.watch(listingID: listingB)
        await server.waitForRequest(to: watchPath(listingB))
        await session.signOut()
        await server.signIn("u2", to: session)
        #expect(!watchlist.isWatched(listingID: listingA) && !watchlist.isWatched(listingID: listingB))
        server.release(watchPath(listingB))
        #expect(await !answer)
        #expect(!watchlist.isWatched(listingID: listingB))
        watchlist.personChanged() // as the app does when someone signs in
        #expect(watchlist.state.value == nil && watchlist.working.isEmpty && !watchlist.isWatched(listingID: listingB))
    }

    /// The hearts on Browse's cards, category pages, the featured strip and invitations fill from the list, which loads
    /// once per person and not again after each tap (the tap already says what the heart shows).
    @Test func cardHeartsFillFromTheListLoadedOncePerPerson() async {
        let (watchlist, session) = await watchlist()
        server["/api/v1/me/watchlist"] = watchlistReply((listingA, "published"))
        #expect(!watchlist.isWatched(listingID: listingA))
        await watchlist.loadIfNeeded()
        await watchlist.loadIfNeeded()
        #expect(watchlist.isWatched(listingID: listingA) && !watchlist.isWatched(listingID: listingB))
        server[watchPath(listingB)] = HTTPResponse(status: 204)
        await watchlist.watch(listingID: listingB)
        await watchlist.loadIfNeeded()
        #expect(server.requests(to: "/api/v1/me/watchlist").count == 1 && watchlist.isWatched(listingID: listingB))

        await session.signOut()
        await server.signIn("u2", to: session)
        server["/api/v1/me/watchlist"] = watchlistReply((listingC, "published"))
        await watchlist.loadIfNeeded()
        #expect(server.requests(to: "/api/v1/me/watchlist").count == 2)
        #expect(watchlist.isWatched(listingID: listingC) && !watchlist.isWatched(listingID: listingA))
    }

    /// A failed load is tried again the next time cards ask; signed out nothing is asked.
    @Test func cardHeartsTryAgainAfterAFailureAndNeverSignedOut() async {
        let (watchlist, _) = await watchlist()
        server["/api/v1/me/watchlist"] = .error(500, "INTERNAL", "Try again later.")
        await watchlist.loadIfNeeded()
        server["/api/v1/me/watchlist"] = watchlistReply((listingA, "published"))
        await watchlist.loadIfNeeded()
        #expect(server.requests(to: "/api/v1/me/watchlist").count == 2 && watchlist.isWatched(listingID: listingA))

        let signedOut = server.session()
        let nobody = Watchlist(session: signedOut, limits: FreeLimits(client: signedOut.client))
        await nobody.loadIfNeeded()
        #expect(server.requests(to: "/api/v1/me/watchlist").count == 2)
    }

    /// Pulling down in Browse or a category, or coming back to the app, reads the list again (`refreshHearts`), so a
    /// watch made on the website fills its card's heart and a failure at launch recovers.
    @Test func refreshingHeartsReadsTheListAgain() async {
        let (watchlist, _) = await watchlist()
        server["/api/v1/me/watchlist"] = .error(500, "INTERNAL", "Try again later.")
        await watchlist.loadIfNeeded()
        server["/api/v1/me/watchlist"] = watchlistReply((listingA, "published"))
        await watchlist.refreshHearts()
        #expect(watchlist.isWatched(listingID: listingA))
        server["/api/v1/me/watchlist"] = watchlistReply((listingA, "published"), (listingB, "published"))
        await watchlist.refreshHearts()
        #expect(watchlist.isWatched(listingID: listingB))
        #expect(server.requests(to: "/api/v1/me/watchlist").count == 3)

        let signedOut = server.session()
        let nobody = Watchlist(session: signedOut, limits: FreeLimits(client: signedOut.client))
        await nobody.refreshHearts()
        #expect(server.requests(to: "/api/v1/me/watchlist").count == 3)
    }

    @Test func signedOutNothingIsWatched() async {
        let session = server.session()
        let watchlist = Watchlist(session: session, limits: FreeLimits(client: session.client))
        watchlist.heard(listingID: listingA, watching: true)
        #expect(!watchlist.isWatched(listingID: listingA))
        #expect(await !watchlist.watch(listingID: listingA))
        #expect(server.requests(to: watchPath(listingA)).isEmpty)
    }
}
