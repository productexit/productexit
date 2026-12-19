import AdminCore
import Foundation
import ProductExitKit
import Testing

struct ContentTests {
    private func post(_ status: String, deleteRequested: Bool = false, url: String = "", inDoubt: Bool = false) throws -> SocialPost {
        func date(_ isSet: Bool) -> String { isSet ? #""2026-12-01T10:00:00Z""# : "null" }
        return try decode("""
        {"id":"1","listingId":null,"listingName":"","listingStatus":"","network":"facebook_page","status":"\(status)","url":"\(url)","attempts":1,"lastError":"","nextAttemptAt":"2026-12-01T10:00:00Z",
         "postedAt":null,"deleteRequestedAt":\(date(deleteRequested)),"deleteReason":"","deletedAt":null,"createdAt":"2026-12-01T10:00:00Z","inDoubtAt":\(date(inDoubt))}
        """)
    }

    @Test func whatCanBeDoneToAPost() throws {
        func can(_ post: SocialPost) -> String { (post.canRetry ? "retry " : "") + (post.canDelete ? "delete" : "") }
        #expect(can(try post("posted", url: "https://x.test")) == "delete")
        #expect(can(try post("posted", deleteRequested: true, url: "https://x.test")) == "")
        #expect(can(try post("pending")) == "delete")
        #expect(can(try post("failed")) == "retry delete")
        #expect(can(try post("failed", url: "https://x.test")) == "retry ")
        #expect(can(try post("failed", deleteRequested: true)) == "retry ")
        #expect(can(try post("deleted")) == "")
        #expect(can(try post("skipped")) == "")
    }

    @Test func postLabels() throws {
        #expect(try post("posted", deleteRequested: true).statusLabel == "Being taken down")
        #expect(try post("failed", deleteRequested: true).statusLabel == "Take-down failed")
        #expect(try post("failed", inDoubt: true).mayBeLive)
        #expect(try !post("failed", url: "https://x.test", inDoubt: true).mayBeLive)
        #expect(try post("pending").name == "Deleted listing")
    }

    @Test func socialRequests() async throws {
        let api = FakeAPI(always: #"{"settings":{"enabled":true,"networks":["x"],"plans":["plus","premium"]},"networks":[{"network":"x","enabled":true,"configured":false}],"posts":[]}"#)
        let view = try await SocialAPI.list(api.client, status: .failed)
        _ = try await SocialAPI.list(api.client, status: nil)
        try await SocialAPI.retry(api.client, id: "1")
        try await SocialAPI.delete(api.client, id: "1")
        #expect(view.summary == "Auto-posting is on for listings on plus and premium.")
        #expect(view.networks[0].state == "Credentials not set (skipped)")
        #expect(api.sent.map { "\($0.line) \($0.query ?? "")" } == ["GET /admin/social status=failed", "GET /admin/social ", "POST /admin/social/1/retry ", "POST /admin/social/1/delete "])
    }

    @Test func categoryIntros() async throws {
        #expect(CategoryPage.isValid(intro: String(repeating: "a", count: 1200)))
        #expect(!CategoryPage.isValid(intro: String(repeating: "a", count: 1201)))
        #expect(!CategoryPage.isValid(intro: "  \n"))
        let api = FakeAPI()
        try await CategoriesAPI.save(api.client, category: "saas", intro: " Hi \n")
        #expect(api.sent[0].line == "PUT /admin/categories/saas")
        #expect(api.sent[0].json == #"{"intro":"Hi"}"#)
    }

    private func story(published: Bool, seller: Bool, buyer: Bool) throws -> SuccessStory {
        try decode("""
        {"id":"1","dealId":"d","dealRef":"1001","headline":"H","summary":"S","quotes":[],"timeline":[],"multipleX100":320,"publishedAt":\(published ? #""2026-12-01T10:00:00Z""# : "null"),
         "sale":{"visibility":"anonymous"},"sellerConsent":\(seller),"buyerConsent":\(buyer)}
        """)
    }

    @Test func publishingNeedsBothConsents() throws {
        #expect(try story(published: false, seller: true, buyer: true).canChange)
        #expect(try !story(published: false, seller: true, buyer: false).canChange)
        #expect(try story(published: true, seller: false, buyer: false).canChange) // Taking one down is always allowed.
        #expect(try story(published: true, seller: false, buyer: true).status == "Consent withdrawn")
        #expect(try story(published: true, seller: true, buyer: true).status == "Published")
        #expect(try story(published: false, seller: true, buyer: true).status == "Draft")
    }

    private static let deal = "3f2a8b1c-0000-4000-8000-0000000000bb"

    @Test(arguments: [deal, " \(deal)\n", "https://productexit.com/deals/\(deal)", "/deals/\(deal.uppercased())?x=1"]) func findsTheDealID(text: String) {
        var draft = StoryDraft()
        draft.deal = text
        #expect(draft.dealID == Self.deal)
    }

    @Test func draftingAStory() async throws {
        var draft = StoryDraft()
        #expect(!draft.isValid)
        draft.deal = Self.deal
        draft.headline = " Sold "
        draft.quotes = [.init(text: " ", author: "X", role: ""), .init(text: "Great", author: "Ann", role: "Buyer")]
        #expect(draft.isValid)
        let api = FakeAPI()
        try await StoriesAPI.create(api.client, draft)
        try await StoriesAPI.setPublished(api.client, id: "1", true)
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            #"POST /admin/case-studies {"dealId":"\#(Self.deal)","headline":"Sold","quotes":[{"author":"Ann","role":"Buyer","text":"Great"}],"summary":""}"#,
            #"PATCH /admin/case-studies/1 {"published":true}"#,
        ])
        draft.deal = "1001"
        #expect(!draft.isValid)
    }
}
