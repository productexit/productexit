import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/settings"

private func settings(offers: Bool = true, bids: Bool = true, digest: Bool = true, currency: String = "", zone: String = "UTC") -> HTTPResponse {
    .json(#"""
    {"notifyOffers":\#(offers),"notifyBids":\#(bids),"notifyDeals":true,"notifyMessages":true,"notifyMarketing":false,"notifyWatchlist":true,
     "notifyReports":true,"notifyDigest":\#(digest),"displayCurrency":"\#(currency)","timezone":"\#(zone)"}
    """#)
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct NotificationSettingsTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let model: NotificationSettings

    init() async {
        server[path] = settings(currency: "EUR", zone: "America/Denver")
        server["/api/v1/settings"] = .json(#"{"turnstileSiteKey":"","supportedCurrencies":["USD","EUR"]}"#)
        server.storesPuts(at: path)
        session = await server.signedIn()
        model = NotificationSettings(session: session)
        await model.sessionChanged()
    }

    private var saves: [[String: Any]] { server.bodies(to: path).filter { !$0.isEmpty } }

    @Test func readsThem() {
        #expect(model.summary == "7 of 8 on" && model.displayCurrency == "EUR" && model.currencies == ["USD", "EUR"])
    }

    @Test func savingSendsAllTenFields() async throws {
        await model.set(\.notifyOffers, to: false)
        #expect(saves as NSArray == [[
            "notifyOffers": false, "notifyBids": true, "notifyDeals": true, "notifyMessages": true, "notifyMarketing": false,
            "notifyWatchlist": true, "notifyReports": true, "notifyDigest": true, "displayCurrency": "EUR", "timezone": "America/Denver",
        ]])
        #expect(model.isSaved && !model.isSaving && model.state.value?.notifyOffers == false)
        await model.set(\.notifyOffers, to: false)
        #expect(saves.count == 1)
    }

    @Test func aChangeThatIsRefusedGoesBackAndSaysWhy() async {
        server.answer("PUT \(path)", with: .error(400, "VALIDATION_FAILED", "Choose a valid time zone."))
        await model.set(\.timezone, to: "Mars/Base")
        #expect(model.state.value?.timezone == "America/Denver" && !model.isSaved)
        #expect(model.notice == "That change wasn't saved. Choose a valid time zone.")
    }

    @Test func aLostAnswerThatSavedItCountsAsSaved() async {
        server.answer("PUT \(path)", with: .error(502, "BAD", "Bad gateway"))
        await model.set(\.notifyOffers, to: false)
        #expect(saves.count == 1 && model.isSaved && model.notice == nil && model.state.value?.notifyOffers == false)
    }

    /// Such as from the unsubscribe link in an email.
    @Test func whatWasTurnedOffElsewhereStaysOff() async {
        server[path] = settings(bids: false, currency: "EUR", zone: "America/Denver")
        await model.set(\.notifyOffers, to: false)
        #expect(saves.count == 1 && saves.last?["notifyBids"] as? Bool == false && saves.last?["notifyOffers"] as? Bool == false)
        #expect(model.state.value?.notifyBids == false && model.isSaved)
    }

    @Test func aSlowLoadNeverReplacesASavedChange() async {
        let supported = "/api/v1/settings"
        let before = server.requests(to: supported).count
        server.hold(supported)
        let loading = Task { await model.load() }
        while server.requests(to: supported).count == before { await Task.yield() }
        await model.set(\.notifyOffers, to: false)
        server.release(supported)
        await loading.value
        #expect(model.state.value?.notifyOffers == false && model.isSaved)
        await model.set(\.notifyDigest, to: false)
        #expect(saves.last?["notifyOffers"] as? Bool == false)
    }

    /// The load's own answer is the slow one, and tells of before the save.
    @Test func aLoadThatBeganBeforeASaveIsDropped() async {
        server.holdNextReply(to: path)
        let reads = server.requests(to: path).count
        let loading = Task { await model.load() }
        while server.requests(to: path).count == reads { await Task.yield() }
        await model.set(\.notifyOffers, to: false)
        server.releaseReply(to: path)
        await loading.value
        #expect(model.state.value?.notifyOffers == false)
    }

    @Test func aLoadThatEndsDuringASaveDoesNotShowTheOldValue() async {
        server.holdNextReply(to: path)
        let reads = server.requests(to: path).count
        let loading = Task { await model.load() }
        while server.requests(to: path).count == reads { await Task.yield() }
        server.hold(path)
        let saving = Task { await model.set(\.notifyOffers, to: false) }
        while server.requests(to: path).count == reads + 1 { await Task.yield() }
        server.releaseReply(to: path)
        await loading.value
        #expect(model.isSaving && model.state.value?.notifyOffers == false)
        server.release(path)
        await saving.value
        #expect(model.state.value?.notifyOffers == false && model.isSaved)
    }

    /// The app comes to the front while the first load is out, and that second load is cancelled.
    @Test func aCancelledLoadLeavesTheOneBeforeItToAnswer() async {
        let model = NotificationSettings(session: session)
        server.hold(path)
        let reads = server.requests(to: path).count
        let first = Task { await model.sessionChanged() }
        while server.requests(to: path).count == reads { await Task.yield() }
        let second = Task { await model.load() }
        while server.requests(to: path).count == reads + 1 { await Task.yield() }
        second.cancel()
        await second.value
        server.release(path)
        await first.value
        #expect(model.state.value?.notifyOffers == true)
    }

    /// Two loads at once, and the older answer comes last.
    @Test func anOlderAnswerNeverReplacesANewerOne() async {
        server.holdNextReply(to: path)
        let reads = server.requests(to: path).count
        let older = Task { await model.load() }
        while server.requests(to: path).count == reads { await Task.yield() }
        server[path] = settings(offers: false)
        await model.load()
        server.releaseReply(to: path)
        await older.value
        #expect(model.state.value?.notifyOffers == false)
    }

    @Test func twoQuickChangesBothStick() async {
        server.hold(path)
        let reads = server.requests(to: path).count
        let first = Task { await model.set(\.notifyOffers, to: false) }
        while server.requests(to: path).count == reads { await Task.yield() }
        await model.set(\.notifyDigest, to: false)
        #expect(model.isSaving && model.state.value?.notifyOffers == false && model.state.value?.notifyDigest == false)
        server.release(path)
        await first.value
        #expect(saves.last?["notifyOffers"] as? Bool == false && saves.last?["notifyDigest"] as? Bool == false)
        #expect(model.state.value?.notifyOffers == false && model.state.value?.notifyDigest == false && model.isSaved && !model.isSaving)
    }

    /// Off, and on again before the first is saved.
    @Test func changingItBackWhileItSavesChangesItBack() async {
        server.hold(path)
        let reads = server.requests(to: path).count
        let first = Task { await model.set(\.notifyOffers, to: false) }
        while server.requests(to: path).count == reads { await Task.yield() }
        await model.set(\.notifyOffers, to: true)
        server.release(path)
        await first.value
        #expect(model.state.value?.notifyOffers == true)
        await model.load()
        #expect(model.state.value?.notifyOffers == true)
    }

    @Test func aFailedReloadKeepsThemAndSaysSo() async {
        server[path] = .error(500, "INTERNAL", "Oops")
        await model.load()
        #expect(model.state.value != nil && model.reloadError == "Oops")
        server[path] = settings()
        await model.load()
        #expect(model.reloadError == nil)
    }

    @Test func theNextVisitStartsWithoutOldMessages() async {
        await model.set(\.notifyOffers, to: false)
        model.clearMessages()
        #expect(!model.isSaved)
        server.answer("PUT \(path)", with: .error(400, "VALIDATION_FAILED", "No."))
        await model.set(\.timezone, to: "Mars/Base")
        model.clearMessages()
        #expect(model.notice == nil)
    }

    @Test func aFailedLoadSaysSoAndTryingAgainWorks() async {
        server[path] = .error(500, "INTERNAL", "Oops")
        let model = NotificationSettings(session: session)
        await model.sessionChanged()
        guard case .failed(let message) = model.state else { Issue.record("not failed"); return }
        #expect(message == "Oops")
        server[path] = settings()
        server["/api/v1/settings"] = nil
        await model.load()
        #expect(model.state.value != nil && model.currencies.isEmpty && model.displayCurrency == nil)
    }

    /// The last person's change is still on its way when the next one signs in.
    @Test func theNextPersonGetsTheirOwn() async {
        server.hold(path)
        let reads = server.requests(to: path).count
        let saving = Task { await model.set(\.notifyOffers, to: false) }
        while server.requests(to: path).count == reads { await Task.yield() }
        await session.signOut()
        await model.sessionChanged()
        #expect(model.state.value == nil && model.displayCurrency == nil)
        await server.signIn("u2", to: session)
        server[path] = settings(currency: "USD")
        server.release(path)
        await model.sessionChanged()
        await saving.value
        #expect(model.displayCurrency == "USD" && model.state.value?.notifyOffers == true && !model.isSaving && !model.isSaved)
    }

    @Test func timeZones() {
        #expect(TimeZoneChoice.matching("denver").map(\.id) == ["America/Denver"])
        #expect(TimeZoneChoice.matching("new york").first?.name == "America, New York")
        #expect(TimeZoneChoice.matching("").first?.id == "UTC" && TimeZoneChoice.matching("atlantis").isEmpty)
        #expect(TimeZoneChoice.matching("São Paulo").map(\.id) == ["America/Sao_Paulo"])
    }
}
