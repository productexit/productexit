import AdminCore
import Foundation
import ProductExitKit
import Testing

private let now = Date(timeIntervalSince1970: 1_797_000_000) // 2026-12-11

private struct Make {
    var status = "pending_approval", fulfilment = "manual", startsAt: String?, seller = true, staff = true, hash = "h", canAct = true
    var meta: (gaveUp: Bool, canRetry: Bool, canSync: Bool)?

    func detail() throws -> BoostDetail {
        func date(_ isSet: Bool) -> String { isSet ? #""2026-12-01T10:00:00Z""# : "null" }
        let meta = meta.map {
            """
            {"configured":true,"accountId":"a","campaignId":"c","adSetId":"","creativeId":"","adId":"","campaignUrl":"https://x.test","adSetUrl":"","adUrl":"","desiredStatus":"active",
             "appliedStatus":"","effectiveStatus":"","reviewFeedback":"","lastError":"","attempts":5,"nextAttemptAt":null,"gaveUpAt":\(date($0.gaveUp)),"statsFrozenAt":null,"retries":0,
             "canRetry":\($0.canRetry),"canForceSync":\($0.canSync)}
            """
        } ?? "null"
        return try decode("""
        {"id":"b1","productId":"p","listingId":"l","packageKey":"k","packageName":"Starter","status":"\(status)","pauseReason":"","priceCents":9900,"mediaBudgetCents":6000,"currency":"usd",
         "durationDays":7,"minReach":5000,"creative":{"version":3,"templateVersion":"1","contentHash":"\(hash)","shown":[],"inputs":{},"copy":{"headline":"H","primaryText":"P","description":"D"},
         "generated":{"headline":"H0","primaryText":"P","description":"D"},"editedBy":"seller","images":{},"logoKey":""},"previewUrls":{"square":"/api/v1/admin/boosts/b1/creatives/square-1.png"},
         "reviewNote":"","sellerApprovedAt":\(date(seller)),"staffApprovedAt":\(date(staff)),"canEdit":false,"canApprove":false,"canCancel":false,
         "startsAt":\(startsAt.map { "\"\($0)\"" } ?? "null"),"endsAt":null,"daysLeft":null,"pausedSeconds":0,"endedAt":null,"endReason":"","spendCents":0,"impressions":0,"reach":0,"clicks":0,
         "lastSyncedAt":null,"daily":[{"day":"2026-12-03","impressions":10,"reach":8,"clicks":2,"spendCents":150,"source":"manual"}],"during":null,"refundCents":0,"refundReason":"","refundFlaggedAt":null,
         "refundIssuedAt":null,"refundIssuedCents":0,"createdAt":"2026-12-01T10:00:00Z","sellerId":"s","sellerName":"Sam","listingName":"App","listingStatus":"published","listingPath":"/listings/x",
         "staffApprover":"","fulfilment":"\(fulfilment)","external":{"meta_campaign_id":"123","n":1},"boostAgain":"","tab":"to_review",
         "targeting":{"countries":["US"],"ageMin":25,"interests":[],"removedCountries":["IR"],"specialAdCategory":null,"landingUrl":"https://x.test/listings/x?src=boost","campaignName":"PE","lifetimeBudgetText":"$60"},
         "history":[{"action":"boost.approved","actorName":"","data":{"note":"ok"},"at":"2026-12-01T10:00:00Z"}],"tasks":[],"canAct":\(canAct),"meta":\(meta),"copyWarnings":[]}
        """)
    }

    var can: Set<BoostActionKind> { get throws { try detail().available(now: now) } }
}

struct BoostActionsTests {
    private let past = "2026-12-01T10:00:00Z", future = "2027-01-01T10:00:00Z"

    @Test func reviewing() throws {
        #expect(try Make(staff: false).can == [.approve, .requestChanges, .editCopy, .reject])
        #expect(try Make(staff: true).can == [.requestChanges, .editCopy, .reject])
        #expect(try Make(staff: false, hash: "").can == [.requestChanges, .editCopy, .reject]) // Nothing drawn to approve yet.
        #expect(try Make(status: "changes_requested", staff: false).can == [.editCopy, .reject])
    }

    @Test func approvedAndLaunching() throws {
        #expect(try Make(status: "approved").can == [.launch, .reject, .end])
        #expect(try Make(status: "approved", meta: (false, false, false)).can == [.reject, .end])
        #expect(try Make(status: "approved", meta: (true, true, false)).can == [.launch, .retry, .reject, .end])
        #expect(try Make(status: "scheduled", startsAt: future).can == [.enterStats, .pause, .reject, .end])
    }

    @Test func runningAndPaused() throws {
        #expect(try Make(status: "running", startsAt: past).can == [.enterStats, .pause, .end])
        #expect(try Make(status: "running", fulfilment: "meta_api", startsAt: past, meta: (false, false, true)).can == [.sync, .pause, .end])
        #expect(try Make(status: "paused", startsAt: past).can == [.enterStats, .resume, .end])
        // Paused because the NDA now hides something the ad showed: a new ad waits for both approvals.
        #expect(try Make(status: "paused", startsAt: past, staff: false).can == [.approve, .editCopy, .enterStats, .resume, .end])
        #expect(try Make(status: "paused", startsAt: past, seller: false).can == [.editCopy, .enterStats, .resume, .end])
    }

    @Test func finished() throws {
        #expect(try Make(status: "completed", startsAt: past).can == [.enterStats])
        #expect(try Make(status: "cancelled").can.isEmpty)
        #expect(try Make(status: "rejected", fulfilment: "meta_api", meta: (false, true, false)).can == [.editCopy, .retry])
        #expect(try Make(status: "brand_new").can.isEmpty)
    }

    @Test func supportOnlyReads() throws {
        #expect(try Make(staff: false, canAct: false).can.isEmpty)
    }

    @Test func requests() async throws {
        let detail = try Make().detail()
        let api = FakeAPI()
        let day = try #require(BoostStatsDraft.Day(day: now, impressions: "1,000", reach: "900", clicks: "12", spend: "$12.34").parsed)
        let actions: [BoostAction] = [
            .approve(version: detail.creative.version), .requestChanges(note: "n"), .editCopy(headline: "H", primaryText: "P"), .reject(reason: "r"),
            .launch(startsAt: nil, campaignID: "123"), .launch(startsAt: Date(timeIntervalSince1970: 1_797_033_600), campaignID: "123"),
            .stats([day], lifetimeReach: 900), .statsCSV("a,b", lifetimeReach: nil), .pause(reason: .staff, note: "n"), .resume, .end(note: "n"), .sync, .retry,
        ]
        for action in actions { try await BoostsAPI.perform(api.client, id: "b1", action) }
        let date = day.day
        #expect(api.sent.map { "\($0.method) \($0.path.dropFirst("/admin/boosts/b1/".count)) \($0.json)" } == [
            #"POST approve {"creativeVersion":3}"#, #"POST request-changes {"note":"n"}"#, #"PUT copy {"headline":"H","primaryText":"P"}"#, #"POST reject {"reason":"r"}"#,
            #"POST launch {"metaCampaignId":"123","startsAt":null}"#, #"POST launch {"metaCampaignId":"123","startsAt":"2026-12-12T00:00:00Z"}"#,
            #"POST stats {"days":[{"clicks":12,"day":"\#(date)","impressions":1000,"reach":900,"spendCents":1234}],"lifetimeReach":900}"#,
            #"POST stats/csv {"csv":"a,b","lifetimeReach":null}"#, #"POST pause {"note":"n","reason":"staff"}"#, "POST resume ", #"POST end {"note":"n"}"#, "POST sync ", "POST retry ",
        ])
    }

    /// The address the server gives has a version on the end.
    @Test func anAdImageKeepsItsVersion() async throws {
        let api = FakeAPI()
        _ = try await BoostsAPI.creative(api.client, path: "/api/v1/admin/boosts/b1/creatives/square.png?v=3")
        #expect(api.sent[0].path == "/admin/boosts/b1/creatives/square.png")
        #expect(api.sent[0].query == "v=3")
    }

    /// Today starts it now. Another day means that day's start, here.
    @Test func launchDay() {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "America/Denver")!
        #expect(BoostAction.launchTime(for: now.addingTimeInterval(60), now: now, calendar: calendar) == nil)
        #expect(BoostAction.launchTime(for: now.addingTimeInterval(86_400), now: now, calendar: calendar) == calendar.startOfDay(for: now.addingTimeInterval(86_400)))
    }

    @Test func detailDecodes() throws {
        let boost = try Make(meta: (false, false, false)).detail()
        #expect(boost.campaignID == "123")
        #expect(boost.publicURL?.absoluteString == "https://x.test/listings/x") // Not the ad's address, which counts a paid visit.
        #expect(boost.meta?.isBeingApplied == true)
        #expect(boost.history[0].note == "ok")
        #expect(boost.creative.changes == ["Headline"])
        #expect(boost.daily[0].date != nil)
    }
}

struct BoostStatsDraftTests {
    @Test func everyColumnIsNeeded() {
        var draft = BoostStatsDraft(day: now, lifetimeReach: 0)
        #expect(throws: BoostStatsDraft.Problem.self) { try draft.parse() }
        draft.days[0] = .init(day: now, impressions: "10", reach: "8", clicks: "1", spend: "1,5")
        #expect(throws: BoostStatsDraft.Problem.self) { try draft.parse() }
        draft.days[0].spend = "1.50"
        #expect((try? draft.parse())?.days.map(\.spendCents) == [150])
        #expect((try? draft.parse())?.lifetimeReach == nil)
        draft.lifetimeReach = "x"
        #expect(throws: BoostStatsDraft.Problem.self) { try draft.parse() }
    }

    /// A form nobody has typed in has nothing to lose.
    @Test func anUntouchedFormIsUnchanged() {
        #expect(BoostStatsDraft(day: now, lifetimeReach: 9) == BoostStatsDraft(day: now.addingTimeInterval(5), lifetimeReach: 9))
        var typed = BoostStatsDraft(day: now, lifetimeReach: 9)
        typed.days[0].clicks = "1"
        #expect(typed != BoostStatsDraft(day: now, lifetimeReach: 9))
        typed = BoostStatsDraft(day: now.addingTimeInterval(-86_400), lifetimeReach: 9)
        #expect(typed != BoostStatsDraft(day: now, lifetimeReach: 9))
    }

    /// The server keeps one row for a day, so a second would silently win.
    @Test func aDayAppearsOnce() {
        var draft = BoostStatsDraft(day: now, lifetimeReach: 0)
        let row = BoostStatsDraft.Day(day: now, impressions: "1", reach: "1", clicks: "1", spend: "1")
        draft.days = [row, row]
        #expect(throws: BoostStatsDraft.Problem.self) { try draft.parse() }
    }

    /// As the server counts them: code points.
    @Test func copyLimits() {
        #expect(BoostCopy.isValid(headline: String(repeating: "a", count: 40), primaryText: String(repeating: "a", count: 125)))
        #expect(!BoostCopy.isValid(headline: String(repeating: "a", count: 41), primaryText: "a"))
        #expect(!BoostCopy.isValid(headline: "a", primaryText: String(repeating: "a", count: 126)))
        #expect(!BoostCopy.isValid(headline: "👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦", primaryText: "a")) // 6 characters, 42 code points.
        #expect(!BoostCopy.isValid(headline: " ", primaryText: "a"))
    }
}
