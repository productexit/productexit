import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let profilePath = "/api/v1/profiles/p1"
private let reviewsPath = "/api/v1/profiles/p1/reviews"

func reviewJSON(
    _ id: String, reviewee: String = "p1", published: Bool = true, hidden: Bool = false, reply: String? = nil,
    role: String = "buyer", listing: String = "a SaaS business in analytics"
) -> String {
    let reply = reply.map { #"{"body":"\#($0)","createdAt":"2026-11-03T00:00:00Z"}"# } ?? "null"
    let seller = role == "buyer" // a buyer reviews the seller, with the extra scores
    return #"""
    {"id":"\#(id)","dealId":"d-\#(id)","reviewerId":"r-\#(id)","reviewerName":"Rev \#(id)","reviewerAvatarUrl":"",
    "reviewerRole":"\#(role)","revieweeId":"\#(reviewee)","rating":5,"accuracy":\#(seller ? "4" : "null"),"communication":5,
    "handover":\#(seller ? "3" : "null"),"body":"Good.","createdAt":"2026-11-01T00:00:00Z",
    "publishedAt":\#(published ? #""2026-11-02T00:00:00Z""# : "null"),"reply":\#(reply),"hidden":\#(hidden),"listingName":"\#(listing)"}
    """#
}

private func profile(reviews: [String], ratingCount: Int? = nil, buyer: String = "null", average: String = "4.75") -> HTTPResponse {
    .json(#"""
    {"profile":{"id":"p1","displayName":"sam","firstName":"Sam","lastName":"Lee","headline":"Founder","about":"Hi.",
    "expertise":["Growth"],"avatarUrl":"","backgroundClear":true,"identityVerified":false,"memberSince":"2024-06-15T12:00:00Z",
    "buyer":\#(buyer),"track":{"dealsAsBuyer":1,"dealsAsSeller":2,"volumeBand":"$100k–$500k","ratingAverage":\#(average),
    "ratingCount":\#(ratingCount ?? reviews.count),"accuracyAverage":null,"communicationAverage":null,"handoverAverage":null,
    "medianResponseSeconds":5400,"recentDeals":[{"listingName":"a SaaS business in analytics","role":"seller","completedAt":"2026-11-01T00:00:00Z"}]},
    "reviews":[\#(reviews.joined(separator: ","))]}}
    """#)
}

private func page(_ reviews: [String], next: String?) -> HTTPResponse {
    .json(#"{"reviews":[\#(reviews.joined(separator: ","))],"nextCursor":\#(next.map { #""\#($0)""# } ?? "null")}"#)
}

private let buyer = #"""
{"buyerType":"search_fund","companyName":"Acme Capital","about":"","budgetMinCents":5000000,"budgetMaxCents":null,"currency":"USD",
"categories":["food_and_beverage","developer_tools"],"businessModels":["subscription","seat_based"],"minMrrCents":null,"maxMrrCents":null,
"acquisitionsCount":null,"linkedinUrl":"https://linkedin.com/in/sam","websiteUrl":"javascript:alert(1)","proofOfFunds":true,"proofTier":"250k_1m"}
"""#

@Suite struct ProfileTextTests {
    private static let times: [(Int, String)] = [
        (3540, "under an hour"), (5400, "about 2 hours"), (5399, "about 1 hour"), (84600, "about 1 day"), (216_000, "about 3 days"),
        (122_400, "about 1 day"), (129_599, "about 2 days"),
    ]

    @Test(arguments: times)
    func responseTimesRoundAsTheWebsitesDo(seconds: Int, text: String) {
        #expect(PublicLabels.responseTime(seconds) == text)
    }

    @Test func answersAreOneToAThousandCharacters() {
        #expect(ReviewAnswerKind.problem(with: "  \n ") == "Write something first.")
        #expect(ReviewAnswerKind.problem(with: String(repeating: "é", count: 1000)) == nil)
        #expect(ReviewAnswerKind.problem(with: " " + String(repeating: "a", count: 1000) + " ") == nil) // trimmed
        #expect(ReviewAnswerKind.problem(with: String(repeating: "a", count: 1001)) == "Use at most 1,000 characters.")
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct PublicProfileTests {
    private let server = FakeServer()

    private func model(_ session: SessionModel? = nil) -> PublicProfileModel {
        PublicProfileModel(session: session ?? server.session(), userID: "p1")
    }

    @Test func readsTheProfileAsTheWebsiteShowsIt() async throws {
        server[profilePath] = profile(reviews: [reviewJSON("a")], buyer: buyer)
        let model = model()
        await model.load()
        let person = try #require(model.profile)
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = .gmt
        #expect(person.name == "Sam Lee" && person.subtitle(calendar: calendar) == "Founder · member since 2024")
        #expect(person.track.rating(locale: Locale(identifier: "en_US")) == "4.8 (1 review)" && person.track.volume == "$100k–$500k total")
        #expect(person.track.responseTime == "about 2 hours (median, 90 days)")
        #expect(person.track.recentDeals.map(\.line) == ["Sold a SaaS business in analytics"])
        let buyer = try #require(person.buyer)
        #expect(buyer.kindLine == "Search fund · Acme Capital")
        #expect(buyer.budget(locale: Locale(identifier: "en_US")) == "Budget from $50,000")
        #expect(buyer.categoryLabels == ["Food & beverage", "Developer tools"])
        #expect(buyer.businessModelsText == "Subscription, Seat-based")
        #expect(buyer.proofText == "Proof of funds $250k–$1m")
        #expect(buyer.links.map(\.label) == ["LinkedIn"]) // not a script
        let review = try #require(model.reviews.first)
        #expect(review.context == "Buyer of a SaaS business in analytics")
        #expect(review.scores.map(\.label) == ["Listing accuracy", "Communication", "Handover"])
        #expect(!model.isMine && !model.hasMoreReviews)
    }

    @Test func aTieInTheRatingRoundsUpAndHasStars() async throws {
        server[profilePath] = profile(reviews: [reviewJSON("a"), reviewJSON("b")], average: "4.25")
        let model = model()
        await model.load()
        let track = try #require(model.profile?.track)
        #expect(track.rating(locale: Locale(identifier: "en_US")) == "4.3 (2 reviews)" && track.stars == 4 && track.starsLabel == "4.3 out of 5")
        server[profilePath] = profile(reviews: [reviewJSON("a")], average: "4.5")
        await model.load()
        #expect(model.profile?.track.stars == 5) // Math.round
    }

    @Test func noNameFallsBackToTheDisplayName() async throws {
        server[profilePath] = .json(String(decoding: profile(reviews: []).body, as: UTF8.self)
            .replacing(#""firstName":"Sam","lastName":"Lee""#, with: #""firstName":"","lastName":" ""#)
            .replacing(#""headline":"Founder""#, with: #""headline":"""#)
            .replacing(#""ratingAverage":4.75"#, with: #""ratingAverage":null"#))
        let model = model()
        await model.load()
        let person = try #require(model.profile)
        #expect(person.name == "sam" && person.subtitle().hasPrefix("member since ") && person.track.rating() == "No reviews yet")
    }

    /// The server leaves them out. One that slipped through is still not shown, nor one not yet published.
    @Test func aHiddenReviewNeverAppears() async {
        server[profilePath] = profile(reviews: [reviewJSON("a"), reviewJSON("h", hidden: true), reviewJSON("u", published: false)], ratingCount: 3)
        server[reviewsPath] = page([reviewJSON("a"), reviewJSON("h2", hidden: true), reviewJSON("b")], next: nil)
        let model = model()
        await model.load()
        #expect(model.reviews.map(\.id) == ["a"] && model.hasMoreReviews)
        await model.loadMoreReviews()
        #expect(model.reviews.map(\.id) == ["a", "b"] && !model.hasMoreReviews)
    }

    @Test func moreReviewsFollowTheCursor() async {
        server[profilePath] = profile(reviews: [reviewJSON("a")], ratingCount: 3)
        server[reviewsPath] = page([reviewJSON("a"), reviewJSON("b")], next: "c2")
        let model = model()
        await model.load()
        await model.loadMoreReviews()
        #expect(model.reviews.map(\.id) == ["a", "b"] && model.hasMoreReviews)
        server[reviewsPath] = page([reviewJSON("c")], next: nil)
        await model.loadMoreReviews()
        #expect(model.reviews.map(\.id) == ["a", "b", "c"] && !model.hasMoreReviews)
        let queries = server.requests(to: reviewsPath).map { $0.url?.query }
        #expect(queries == ["limit=50", "limit=50&cursor=c2"])
    }

    @Test func moreThatFailCanBeTriedAgain() async {
        server[profilePath] = profile(reviews: [reviewJSON("a")], ratingCount: 2)
        server[reviewsPath] = .error(500, "INTERNAL", "Down.")
        let model = model()
        await model.load()
        await model.loadMoreReviews()
        #expect(model.moreError == "Couldn't load more reviews. Down." && model.hasMoreReviews)
    }

    @Test func aMissingProfileSaysSo() async {
        server[profilePath] = .error(404, "NOT_FOUND", "Not found.")
        let model = model()
        await model.load()
        guard case .notFound = model.state else { Issue.record("\(model.state)"); return }
        server[profilePath] = .error(500, "INTERNAL", "Down.")
        await model.load()
        guard case .failed(message: "Down.") = model.state else { Issue.record("\(model.state)"); return }
    }

    @Test func knowsWhetherTheyBlockedThisPerson() async {
        server[profilePath] = profile(reviews: [])
        let signedOut = model()
        await signedOut.load()
        #expect(!signedOut.isBlockedByMe && server.requests(to: "/api/v1/me/blocks").isEmpty)

        server["/api/v1/me/blocks"] = .json(#"{"blocks":[{"userId":"p1","displayName":"Sam","avatarUrl":"","createdAt":"2026-12-19T11:24:48Z"}]}"#)
        let session = await server.signedIn("u9")
        let visitor = model(session)
        await visitor.load()
        #expect(visitor.isBlockedByMe)
        visitor.blockChanged(false)
        #expect(!visitor.isBlockedByMe)
        visitor.blockChanged(true)
        await session.signOut()
        await server.signIn("u8", to: session) // the next person hasn't
        #expect(session.user?.id == "u8")
        #expect(!visitor.isBlockedByMe)

        let own = model(await server.signedIn("p1"))
        let asked = server.requests(to: "/api/v1/me/blocks").count
        await own.load()
        #expect(!own.isBlockedByMe && server.requests(to: "/api/v1/me/blocks").count == asked)
    }

    @Test func blocksThatDontLoadSayWhyAndCanBeTriedAgain() async {
        server[profilePath] = profile(reviews: [])
        server["/api/v1/me/blocks"] = .error(500, "INTERNAL", "Down.")
        let model = model(await server.signedIn("u9"))
        await model.load()
        #expect(model.blocks == .failed(message: "We couldn't check whether you blocked this person. Down."))
        server["/api/v1/me/blocks"] = .json(#"{"blocks":[]}"#)
        await model.retryBlocks()
        #expect(model.blocks == .known && !model.isBlockedByMe)
        let signedOut = self.model()
        await signedOut.load()
        #expect(signedOut.blocks == .notNeeded)
    }

    // MARK: Answering

    @Test func onlyThePersonReviewedCanAnswer() async throws {
        server[profilePath] = profile(reviews: [reviewJSON("a")])
        let visitor = model(await server.signedIn("u9"))
        await visitor.load()
        let review = try #require(visitor.reviews.first)
        #expect(!visitor.canReply(review) && !visitor.canReport(review))
        #expect(await !visitor.reply(to: review, text: "Thanks"))
        #expect(server.requests(to: "/api/v1/reviews/a/reply").isEmpty)

        let owner = model(await server.signedIn("p1"))
        await owner.load()
        #expect(owner.isMine && owner.canReply(review) && owner.canReport(review))
    }

    @Test func aReplyIsPostedOnceAndShown() async throws {
        server[profilePath] = profile(reviews: [reviewJSON("a")])
        server["/api/v1/reviews/a/reply"] = .json(#"{"review":\#(reviewJSON("a", reply: "Thanks!"))}"#)
        let model = model(await server.signedIn("p1"))
        await model.load()
        let review = try #require(model.reviews.first)
        let key = PublicProfileModel.AnswerKey(reviewID: "a", kind: .reply)
        #expect(await !model.reply(to: review, text: "   "))
        #expect(model.answerProblems[key] == "Write something first." && server.requests(to: "/api/v1/reviews/a/reply").isEmpty)

        #expect(await model.reply(to: review, text: "  Thanks!  "))
        #expect(server.bodies(to: "/api/v1/reviews/a/reply").first as NSDictionary? == ["body": "Thanks!"])
        let shown = try #require(model.reviews.first)
        #expect(shown.reply?.body == "Thanks!" && !model.canReply(shown) && model.answerProblems[key] == nil)
    }

    /// A retry after a lost answer: the server has the reply, so the profile is read again to show it.
    @Test func anAnswerAlreadyGivenIsReadBack() async throws {
        server[profilePath] = profile(reviews: [reviewJSON("a")])
        let model = model(await server.signedIn("p1"))
        await model.load()
        let review = try #require(model.reviews.first)
        server["/api/v1/reviews/a/reply"] = .error(409, "CONFLICT", "You already replied to this review.")
        server[profilePath] = profile(reviews: [reviewJSON("a", reply: "Thanks!")])
        #expect(await !model.reply(to: review, text: "Thanks!"))
        #expect(model.answerProblems[.init(reviewID: "a", kind: .reply)] == "You already replied to this review.")
        #expect(model.reviews.first?.reply?.body == "Thanks!")
    }

    @Test func aReportIsSentOnce() async throws {
        server[profilePath] = profile(reviews: [reviewJSON("a")])
        server["/api/v1/reviews/a/report"] = HTTPResponse(status: 204)
        let model = model(await server.signedIn("p1"))
        await model.load()
        let review = try #require(model.reviews.first)
        #expect(await model.report(review, reason: " It names the wrong business. "))
        #expect(server.bodies(to: "/api/v1/reviews/a/report").first as NSDictionary? == ["reason": "It names the wrong business."])
        #expect(model.reported == ["a"])
        #expect(await !model.report(review, reason: "Again"))
        #expect(server.requests(to: "/api/v1/reviews/a/report").count == 1)
    }

    @Test func aRefusedReportSaysWhy() async throws {
        server[profilePath] = profile(reviews: [reviewJSON("a")])
        server["/api/v1/reviews/a/report"] = .error(400, "OBJECTIONABLE_CONTENT", "Remove the offensive language and try again.")
        let model = model(await server.signedIn("p1"))
        await model.load()
        let review = try #require(model.reviews.first)
        #expect(await !model.report(review, reason: "words"))
        #expect(model.answerProblems[.init(reviewID: "a", kind: .report)] == "Remove the offensive language and try again.")
        #expect(model.reported.isEmpty)
    }
}
