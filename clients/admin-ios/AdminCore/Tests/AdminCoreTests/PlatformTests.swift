import AdminCore
import Foundation
import ProductExitKit
import Testing

struct PlatformTests {
    @Test func thresholds() async throws {
        #expect(IdentityThreshold.cents(from: "0") == 0)
        #expect(IdentityThreshold.cents(from: "25,000") == 2_500_000)
        #expect(IdentityThreshold.cents(from: "100000000") == 10_000_000_000)
        for bad in ["100000001", "2.50", "", "-1", "2,5"] { #expect(IdentityThreshold.cents(from: bad) == nil) }
        let api = FakeAPI(always: #"{"amountCents":0,"currency":"USD","label":"Off"}"#)
        #expect(try await SettingsAPI.identityThreshold(api.client).text == "Off")
        try await SettingsAPI.setIdentityThreshold(api.client, cents: 2_500_000)
        #expect(api.sent[1].line == "PUT /admin/settings/identity-threshold")
        #expect(api.sent[1].json == #"{"amountCents":2500000}"#)
    }

    @Test func channelListings() async throws {
        let api = FakeAPI(always: #"{"enabled":false}"#)
        #expect(try await !SettingsAPI.channelListings(api.client).enabled)
        try await SettingsAPI.setChannelListings(api.client, enabled: true)
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            "GET /admin/settings/channel-listings ", #"PUT /admin/settings/channel-listings {"enabled":true}"#,
        ])
    }

    private func group() throws -> IntegrationGroup {
        try decode("""
        {"id":"email","label":"Email","help":"H","settings":[
          {"key":"SMTP_HOST","label":"Host","help":"","secret":false,"source":"database","set":true,"value":"mail.test","hint":""},
          {"key":"SMTP_PASSWORD","label":"Password","help":"","secret":true,"source":"environment","set":true,"value":"","hint":"••••1234"}]}
        """)
    }

    @Test func sendsOnlyWhatChanged() async throws {
        let group = try group()
        var edits = IntegrationEdits(group)
        #expect(edits.isEmpty)
        #expect(edits["SMTP_HOST"] == "mail.test")
        #expect(edits["SMTP_PASSWORD"] == "") // Never pre-filled.
        edits["SMTP_HOST"] = "new.test"
        edits["SMTP_PASSWORD"] = "hunter2"
        #expect(edits.values == ["SMTP_HOST": "new.test", "SMTP_PASSWORD": "hunter2"])
        edits["SMTP_HOST"] = "mail.test" // Back to what it was.
        edits["SMTP_PASSWORD"] = ""
        #expect(edits.isEmpty)
    }

    @Test func clearingDropsTheEdit() async throws {
        var edits = IntegrationEdits(try group())
        edits["SMTP_HOST"] = "new.test"
        edits.toggleCleared("SMTP_HOST")
        #expect(edits.isCleared("SMTP_HOST"))
        #expect(edits.values == ["SMTP_HOST": ""])
        edits.toggleCleared("SMTP_HOST")
        #expect(edits.isEmpty && edits["SMTP_HOST"] == "mail.test")
        edits["SMTP_PASSWORD"] = "x"
        let api = FakeAPI()
        try await IntegrationsAPI.save(api.client, edits)
        #expect(api.sent[0].line == "PUT /admin/integrations")
        #expect(api.sent[0].json == #"{"values":{"SMTP_PASSWORD":"x"}}"#)
    }

    @Test func secretsAreNeverPrinted() throws {
        var edits = IntegrationEdits(try group())
        edits["SMTP_PASSWORD"] = "hunter2"
        let key: IssuedAPIKey = try decode(#"{"secret":"sk_hunter2","key":{"id":"1","name":"N","owner":"O","prefix":"sk_h","rateLimit":600,"createdAt":"2026-12-01T10:00:00Z","lastUsedAt":null,"revokedAt":null}}"#)
        for value in [edits, key] as [Any] {
            var dumped = ""
            dump(value, to: &dumped)
            #expect(!"\(value)\(String(reflecting: value))\(dumped)".contains("hunter2"))
        }
        #expect(key.secret == "sk_hunter2")
    }

    @Test func metaAdsConnection() throws {
        func connection(_ configured: Bool, ok: Bool, active: Bool) throws -> MetaAdsConnection {
            try decode(#"{"configured":\#(configured),"missing":["META_PAGE_ID"],"ok":\#(ok),"error":"","accountId":"a","accountStatus":"disabled","active":\#(active),"currency":"USD","amountSpentCents":100,"spendCapCents":1000,"remainingCents":900,"checkedAt":null,"throttledUntil":null}"#)
        }
        #expect(try connection(false, ok: false, active: false).headline == "Not connected: boosts are run by hand in Ads Manager.")
        #expect(try connection(true, ok: false, active: false).headline == "Connection failing: boosts are not launched or synced.")
        #expect(try connection(true, ok: true, active: false).headline == "Ad account disabled: boosts can't run.")
        #expect(try connection(true, ok: true, active: true).isHealthy)
        #expect(try connection(true, ok: true, active: true).limit == "Spending limit $10, $9 left")
    }

    @Test func apiKeys() async throws {
        let api = FakeAPI { sent in
            .ok(sent.method == "GET" ? #"{"keys":[]}"# : #"{"secret":"sk_1","key":{"id":"1","name":"N","owner":"O","prefix":"sk_","rateLimit":600,"createdAt":"2026-12-01T10:00:00Z","lastUsedAt":null,"revokedAt":null}}"#)
        }
        _ = try await APIKeysAPI.list(api.client)
        #expect(try await APIKeysAPI.issue(api.client, name: "N", owner: "O", rateLimit: 600).secret == "sk_1")
        try await APIKeysAPI.revoke(api.client, id: "1")
        #expect(api.sent.map { "\($0.line) \($0.json)" } == ["GET /admin/api-keys ", #"POST /admin/api-keys {"name":"N","owner":"O","rateLimit":600}"#, "POST /admin/api-keys/1/revoke "])
    }

    private func entry(_ entity: String, _ id: String, data: String = "{}") throws -> AuditEntry {
        try decode(#"{"id":9,"actorId":null,"actorName":"System","action":"a.b","entity":"\#(entity)","entityId":"\#(id)","data":\#(data),"createdAt":"2026-12-01T10:00:00Z"}"#)
    }

    @Test func auditEntriesLinkToWhatTheAppCanOpen() throws {
        let id = "3f2a8b1c-0000-4000-8000-0000000000bb"
        #expect(try entry("user", id).route == .user(id))
        #expect(try entry("listing", id).route == .listing(id))
        #expect(try entry("boost", id).route == .boost(id))
        #expect(try entry("dispute", id).route == .dispute(id))
        #expect(try entry("user", "not-an-id").route == nil)
        #expect(try entry("setting", id).route == nil)
        #expect(try entry("x", "y", data: #"{"b":1,"a":[true]}"#).dataText == "a: [true]\nb: 1")
    }

    @Test func auditPages() async throws {
        let api = FakeAPI(always: #"{"entries":[],"nextCursor":"n"}"#)
        let page = try await AuditAPI.page(api.client, filter: AuditFilter(entity: "user"), cursor: "c")
        #expect(page.next == "n")
        #expect(api.sent[0].query == "limit=50&entity=user&cursor=c")
    }
}
