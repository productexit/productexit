import AdminCore
import Foundation
import ProductExitKit
import Testing

struct UserDetailTests {
    private func json(role: String = "user", suspended: Bool = false, activity: String = "[]") -> String {
        """
        {"id":"u1","email":"a@x.test","displayName":"Ann","platformRole":"\(role)","kycStatus":"verified","suspendedAt":\(suspended ? "\"2026-12-01T10:00:00Z\"" : "null"),
         "suspensionReason":"","createdAt":"2026-12-01T10:00:00Z","firstName":"Ann","lastName":"A","backgroundCheckStatus":"none","identityVerifiedAt":null,
         "lastSignInAt":null,"listingCount":1,"offersMade":2,"dealsAsBuyer":0,"dealsAsSeller":1,"activity":\(activity),"emailSuppressedAt":null,
         "emailSuppressedReason":null,"referralRewardBps":null,"referralDefaultBps":2000,"successFeeWaived":false,"successFeeBps":500}
        """
    }

    @Test func whoCanBeSuspended() throws {
        func state(_ json: String, me: String = "other") throws -> SuspendState { SuspendState(try decode(json, as: StaffUserDetail.self), currentUserID: me) }
        #expect(try state(json()) == .canSuspend)
        #expect(try state(json(), me: "u1") == .isYou)
        #expect(try state(json(role: "admin")) == .isAdmin)
        #expect(try state(json(suspended: true)) == .canReinstate)
    }

    @Test func requests() async throws {
        let detail = #"{"user":\#(json())}"#
        let result = #"{"user":\#(json(suspended: true)),"emailSent":false,"emailError":"Mailbox full."}"#
        let api = FakeAPI { .ok($0.path.hasSuffix("suspend") || $0.path.hasSuffix("reinstate") ? result : detail) }
        let client = api.client
        _ = try await StaffUsersAPI.detail(client, id: "u1")
        try await StaffUsersAPI.setRole(client, id: "u1", .support)
        let suspension = try await StaffUsersAPI.suspend(client, id: "u1", reason: "Scam")
        _ = try await StaffUsersAPI.reinstate(client, id: "u1")
        try await StaffUsersAPI.clearEmailSuppression(client, id: "u1")
        try await StaffUsersAPI.setReferralReward(client, id: "u1", basisPoints: nil)
        try await StaffUsersAPI.setReferralReward(client, id: "u1", basisPoints: 1250)
        try await StaffUsersAPI.setSuccessFeeWaiver(client, id: "u1", true)
        #expect(suspension.notice == "Done, but Ann was not emailed. Mailbox full.")
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            "GET /admin/users/u1 ", #"PATCH /admin/users/u1 {"platformRole":"support"}"#, #"POST /admin/users/u1/suspend {"reason":"Scam"}"#,
            "POST /admin/users/u1/reinstate ", "POST /admin/users/u1/email-suppression/clear ",
            #"PUT /admin/users/u1/referral-reward {"rewardBps":null}"#, #"PUT /admin/users/u1/referral-reward {"rewardBps":1250}"#,
            #"PUT /admin/users/u1/success-fee-waiver {"waived":true}"#,
        ])
    }

    @Test(arguments: [
        ("user.suspended", #"{"reason":"Scam"}"#, "Suspended", "Scam"),
        ("user.role_changed", #"{"from":"user","to":"admin"}"#, "Role changed", "user → admin"),
        ("email.suppressed", #"{"reason":"hard_bounce"}"#, "Email suppressed", "Hard bounce"),
        ("email.suppressed", #"{"reason":"complaint"}"#, "Email suppressed", "Spam complaint"),
        ("referral.reward_rate_set", #"{"fromBps":null,"toBps":1250}"#, "Referral share changed", "default → 12.5%"),
        ("billing.success_fee_waiver_set", #"{"waived":true}"#, "Success fee waiver changed", "Success fee waived"),
        ("user.suspension_email", #"{"sent":false,"error":"Down"}"#, "Suspension email", "Down"),
        ("user.reinstatement_email", #"{"sent":true}"#, "Reinstatement email", "Delivered to the mail server"),
        ("something.else", "{}", "something.else", ""),
    ]) func activity(action: String, data: String, label: String, detail: String) throws {
        let entry: AccountActivity = try decode(#"{"id":1,"action":"\#(action)","actorName":"Pri","data":\#(data),"createdAt":"2026-12-01T10:00:00Z"}"#)
        #expect(entry.label == label)
        #expect(entry.detail == detail)
    }

    @Test func listFilters() async throws {
        let api = FakeAPI(always: #"{"users":[],"total":0}"#)
        _ = try await StaffUsersAPI.page(api.client, filter: UserFilter(role: .admin, isSuspended: true), text: "ann", cursor: nil)
        _ = try await StaffUsersAPI.page(api.client, filter: UserFilter(isSuspended: false), text: "", cursor: nil)
        #expect(api.sent.map(\.query) == ["limit=50&offset=0&q=ann&role=admin&status=suspended", "limit=50&offset=0&status=active"])
    }
}

struct AdminSearchTests {
    private let users = #"{"users":[{"id":"u","email":"a@x.test","displayName":"Ann","platformRole":"user","kycStatus":"verified","suspendedAt":null,"suspensionReason":"","createdAt":"2026-12-01T10:00:00Z"}],"total":9}"#
    private let listings = #"{"listings":[],"nextCursor":""}"#

    @Test func asksForBoth() async throws {
        let api = FakeAPI { [users, listings] in .ok($0.path == "/admin/users" ? users : listings) }
        let found = try await AdminSearch.load(api.client, role: .admin, text: " ann ")
        #expect(found.users.map(\.id) == ["u"])
        #expect(found.userTotal == 9)
        #expect(found.isPartial == false)
        #expect(Set(api.sent.map(\.query)) == ["limit=50&offset=0&q=ann", "q=ann"])
    }

    @Test func supportAsksOnlyForListings() async throws {
        let api = FakeAPI(always: listings)
        _ = try await AdminSearch.load(api.client, role: .support, text: "ann")
        #expect(api.sent.map(\.path) == ["/admin/listings"])
    }

    @Test func halfAFailureKeepsTheOtherHalf() async throws {
        let api = FakeAPI { [users] in $0.path == "/admin/users" ? .ok(users) : .error(500, "INTERNAL") }
        let found = try await AdminSearch.load(api.client, role: .admin, text: "ann")
        #expect(found.users.count == 1)
        #expect(found.isPartial)
        let down = FakeAPI { _ in .error(500, "INTERNAL") }
        await #expect(throws: APIError.self) { try await AdminSearch.load(down.client, role: .admin, text: "ann") }
    }
}

@MainActor
struct RecentSearchesTests {
    @Test func keepsTheLastEightOncePerPerson() {
        let defaults = UserDefaults(suiteName: UUID().uuidString)!
        let recent = RecentSearches(userID: "a", defaults: defaults)
        for n in 1...9 { recent.add("q\(n)") }
        recent.add("Q5 ")
        #expect(recent.items == ["Q5", "q9", "q8", "q7", "q6", "q4", "q3", "q2"])
        recent.add("  ")
        #expect(recent.items.count == 8)
        #expect(RecentSearches(userID: "a", defaults: defaults).items == recent.items)
        #expect(RecentSearches(userID: "b", defaults: defaults).items.isEmpty)
        recent.clear()
        #expect(RecentSearches(userID: "a", defaults: defaults).items.isEmpty)
    }
}
