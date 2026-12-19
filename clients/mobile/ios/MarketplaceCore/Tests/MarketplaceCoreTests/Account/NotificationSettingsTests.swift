import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/settings"

private func settings(offers: Bool = true, digest: Bool = true, currency: String = "", zone: String = "UTC") -> HTTPResponse {
    .json(#"""
    {"notifyOffers":\#(offers),"notifyBids":true,"notifyDeals":true,"notifyMessages":true,"notifyMarketing":false,"notifyWatchlist":true,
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
        session = await server.signedIn()
        model = NotificationSettings(session: session)
        await model.sessionChanged()
    }

    private var saves: [[String: Any]] { server.bodies(to: path).filter { !$0.isEmpty } }

    @Test func readsThem() {
        #expect(model.summary == "7 of 8 on" && model.displayCurrency == "EUR" && model.currencies == ["USD", "EUR"])
    }

    @Test func savingSendsAllTenFields() async throws {
        server.answer("PUT \(path)", with: settings(offers: false, currency: "EUR", zone: "America/Denver"))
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
        server[path] = settings(offers: false, currency: "EUR", zone: "America/Denver")
        await model.set(\.notifyOffers, to: false)
        #expect(model.isSaved && model.notice == nil && model.state.value?.notifyOffers == false)
    }

    @Test func aSecondChangeDuringTheFirstIsSavedToo() async {
        server.hold(path)
        server.answer("PUT \(path)", with: settings(offers: false, currency: "EUR", zone: "America/Denver"))
        let first = Task { await model.set(\.notifyOffers, to: false) }
        while saves.isEmpty { await Task.yield() }
        await model.set(\.notifyDigest, to: false)
        #expect(model.isSaving && saves.count == 1)
        server.release(path)
        while saves.count < 2 { await Task.yield() }
        server.answer("PUT \(path)", with: settings(offers: false, digest: false, currency: "EUR", zone: "America/Denver"))
        await first.value
        #expect(saves.last?["notifyOffers"] as? Bool == false && saves.last?["notifyDigest"] as? Bool == false)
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
        let saving = Task { await model.set(\.notifyOffers, to: false) }
        while saves.isEmpty { await Task.yield() }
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
