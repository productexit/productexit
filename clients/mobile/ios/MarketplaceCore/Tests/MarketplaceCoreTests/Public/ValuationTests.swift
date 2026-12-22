import Foundation
@testable import ProductExitKit
import Testing
@testable import MarketplaceCore

private let estimatePath = "/api/v1/valuation"
private let reportPath = "/api/v1/valuation/report"
private let result = HTTPResponse.json(#"""
{"result":{"version":"v1","lowCents":25200000,"midCents":33600000,"highCents":42000050,"multipleRevenue":2.8,
"multipleProfit":11.2,"baseMultiple":2.8,"factors":[{"label":"Low churn","delta":0.4},{"label":"Some customer concentration","delta":-0.25}]}}
"""#)

/// Typed as on the website's form.
private func draft(
    mrr: String = "10,000", ttm: String = "", growth: String = "", churn: String = "3", margin: String = "25",
    age: String = "24", hours: String = "20", top: String = "15"
) -> ValuationDraft {
    var draft = ValuationDraft()
    (draft.mrr, draft.ttm, draft.growth, draft.churn, draft.margin) = (mrr, ttm, growth, churn, margin)
    (draft.ageMonths, draft.ownerHours, draft.topCustomer) = (age, hours, top)
    return draft
}

@Suite struct ValuationDraftTests {
    /// The same figures as `toInputs` in `pages/valuation-page.tsx` gives.
    @Test func readsFiguresAsTheWebsiteDoes() throws {
        var typed = draft(mrr: "$12,345.67", ttm: " 148,000 ", growth: "-12.5%", churn: "2.75", margin: "-5", age: "36", hours: "8", top: "9.5 %")
        typed.category = "developer_tools"
        typed.isRevenueVerified = true
        let inputs = try typed.check().get()
        #expect(inputs == ValuationInputs(
            ttmRevenueCents: 14_800_000, mrrCents: 1_234_567, growthBps: -1250, monthlyChurnBps: 275, profitMarginBps: -500,
            ageMonths: 36, ownerHoursPerWeek: 8, topCustomerShareBps: 950, category: "developer_tools", revenueVerified: true
        ))
    }

    @Test func blankRevenueAndGrowthAreZero() throws {
        let inputs = try draft(mrr: "", ttm: "120000", growth: "  ").check().get()
        #expect(inputs.mrrCents == 0 && inputs.ttmRevenueCents == 12_000_000 && inputs.growthBps == 0 && inputs.category.isEmpty)
    }

    /// `Math.round(Number("0.29") * 100)` is 29, and so is this, without a float anywhere.
    @Test(arguments: [("0.29", 29), ("1.15", 115), ("1,000.1", 100_010), ("007", 700), ("90071992547409.91", 9_007_199_254_740_991)])
    func moneyIsReadExactly(text: String, cents: Int64) {
        #expect(ValuationDraft.cents(fromMoney: text) == cents)
    }

    @Test(arguments: ["", "$", "1.234", ".5", "5.", "-3", "1e3", "12a", "1.2.3", "90071992547409.92", "99999999999999999999999", "250,50", "1,2345"])
    func moneyTheWebsiteRefusesIsRefused(text: String) {
        #expect(ValuationDraft.cents(fromMoney: text) == nil)
    }

    @Test(arguments: [("30%", 3000), ("-12.5", -1250), ("0.01", 1), ("100", 10_000), (" 4 ", 400)])
    func percentagesAreBasisPoints(text: String, bps: Int) {
        #expect(ValuationDraft.bps(fromSignedPercent: text) == bps)
    }

    @Test(arguments: ["", "-", "--5", "+5", "1.234", "five"])
    func percentagesTheWebsiteRefusesAreRefused(text: String) {
        #expect(ValuationDraft.bps(fromSignedPercent: text) == nil)
    }

    /// Each field says what is wrong with it, in the website's words.
    @Test func problemsAreOnTheirFields() throws {
        let checked = draft(mrr: "abc", ttm: "1.234", growth: "x", churn: "101", margin: "120", age: "", hours: "200", top: "-1").check()
        guard case .failure(let problems) = checked else { Issue.record("accepted"); return }
        #expect(problems.byField == [
            .mrr: "Monthly recurring revenue isn’t a valid amount.",
            .ttm: "Trailing 12-month revenue isn’t a valid amount.",
            .growth: "12-month growth isn’t a valid percentage.",
            .churn: "Monthly churn must be between 0% and 100%.",
            .margin: "Profit margin must be a percentage of at most 100%.",
            .ageMonths: "Business age must be a number of months.",
            .ownerHours: "Owner hours per week must be between 0 and 168.",
            .topCustomer: "Largest customer’s share must be between 0% and 100%.",
        ])
        let page = try String(contentsOf: repository.appending(path: "clients/web/src/pages/valuation-page.tsx"), encoding: .utf8)
        for message in problems.byField.values { #expect(page.contains(message), "\(message)") }
    }

    @Test func noRevenueAtAllIsOnTheFirstField() {
        guard case .failure(let problems) = draft(mrr: "0", ttm: "").check() else { Issue.record("accepted"); return }
        #expect(problems.byField == [.mrr: "Enter your monthly recurring revenue or your trailing 12-month revenue."])
    }

    @Test func limitsAreTheWebsites() throws {
        #expect(throws: Never.self) { try draft(churn: "0", margin: "-500", age: "1200", hours: "168", top: "100").check().get() }
        guard case .failure(let problems) = draft(age: "1201", hours: "1234567").check() else { Issue.record("accepted"); return }
        #expect(Set(problems.byField.keys) == [.ageMonths, .ownerHours])
    }

    /// As the website shows them.
    @Test func resultText() {
        let us = Locale(identifier: "en_US")
        #expect(ValuationText.dollars(33_600_000, locale: us) == "$336,000")
        #expect(ValuationText.dollars(42_000_050, locale: us) == "$420,001") // Math.round(420000.5)
        #expect(ValuationText.dollars(42_000_049, locale: us) == "$420,000")
        #expect(ValuationText.multiple(2.8) == "2.8×")
        #expect(ValuationText.delta(0.4) == "+0.4×")
        #expect(ValuationText.delta(-0.25) == "−0.25×")
        #expect(ValuationText.delta(1.2) == "+1.2×")
    }

    /// `toFixed` rounds a tie up, where `%.1f` rounds it to even.
    @Test func tiesRoundUpAsTheWebsiteRounds() {
        #expect(ValuationText.multiple(2.25) == "2.3×")
        #expect(ValuationText.multiple(3.25) == "3.3×")
        #expect(ValuationText.multiple(0.45) == "0.5×") // 0.45000000000000001 in binary
        #expect(ValuationText.multiple(0.15) == "0.1×") // 0.14999999999999999 in binary
        #expect(ValuationText.multiple(2.8) == "2.8×" && ValuationText.multiple(3) == "3.0×")
        #expect(ValuationText.delta(0.125) == "+0.13×")
        #expect(ValuationText.delta(-0.125) == "−0.13×")
        #expect(ValuationText.delta(0.45) == "+0.45×")
        #expect(ValuationText.delta(0.995) == "+0.99×") // 0.99499999999999999 in binary
        #expect(ValuationText.delta(9.995) == "+9.99×") // 9.9949999999999992 in binary
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ValuationTests {
    private let server = FakeServer()
    private let model: Valuation

    init() {
        server[estimatePath] = result
        server[reportPath] = result
        server["/api/v1/categories"] = .json(#"{"categories":[{"category":"analytics","label":"Analytics","intro":"","listings":3}]}"#)
        model = Valuation(client: server.session().client)
    }

    @Test func sendsCentsAndBasisPointsAsWholeNumbers() async throws {
        await model.load()
        #expect(model.categories.map(\.label) == ["Analytics"])
        model.draft = draft(mrr: "$1,234.56", growth: "50")
        model.draft.category = "analytics"
        await model.estimateValue()
        let request = try #require(server.requests(to: estimatePath).first)
        let text = String(decoding: request.httpBody ?? Data(), as: UTF8.self)
        #expect(text.contains(#""mrrCents":123456"#) && text.contains(#""growthBps":5000"#) && !text.contains("."))
        #expect(server.bodies(to: estimatePath).first?["turnstileToken"] == nil) // the server has no bot check
        #expect(Set(server.bodies(to: estimatePath).first?.keys.map { $0 } ?? []) == [
            "ttmRevenueCents", "mrrCents", "growthBps", "monthlyChurnBps", "profitMarginBps", "ageMonths", "ownerHoursPerWeek",
            "topCustomerShareBps", "category", "revenueVerified",
        ])
        let estimate = try #require(model.estimate)
        #expect(estimate.result.midCents == 33_600_000 && estimate.result.factors.count == 2)
        #expect(estimate.inputs.mrrCents == 123_456)
    }

    @Test func nothingIsSentWithAProblem() async {
        await model.load()
        model.draft = draft(churn: "")
        await model.estimateValue()
        #expect(server.requests(to: estimatePath).isEmpty)
        #expect(model.problems[.churn] != nil && model.announcement == model.problems[.churn])
        model.draft.churn = "3"
        #expect(model.problems.isEmpty)
    }

    @Test func eachTryCarriesTheBotCheckAndStartsItAgain() async {
        server["/api/v1/settings"] = .json(#"{"turnstileSiteKey":"0xKEY"}"#)
        await model.load()
        model.draft = draft()
        await model.estimateValue()
        #expect(server.requests(to: estimatePath).isEmpty && model.estimateCheck.problem != nil)

        model.estimateCheck.handle(.token("t1"))
        server[estimatePath] = .error(400, "TURNSTILE_FAILED", "The bot check failed. Try again.")
        await model.estimateValue()
        #expect(server.bodies(to: estimatePath).last?["turnstileToken"] as? String == "t1")
        #expect(model.notice == "The bot check failed. Try again." && model.estimateCheck.token == nil)

        model.estimateCheck.handle(.token("t2"))
        server[estimatePath] = result
        await model.estimateValue()
        #expect(server.bodies(to: estimatePath).last?["turnstileToken"] as? String == "t2")
        #expect(model.estimate != nil && model.estimateCheck.token == nil && model.notice == nil)
    }

    @Test func theReportIsAboutTheEstimateShownWithItsOwnBotCheck() async throws {
        server["/api/v1/settings"] = .json(#"{"turnstileSiteKey":"0xKEY"}"#)
        await model.load()
        model.draft = draft(mrr: "5000")
        model.estimateCheck.handle(.token("e1"))
        await model.estimateValue()
        model.draft.mrr = "9000" // changed, but not estimated again

        #expect(await !model.emailReport(email: "a@x.test", consent: true))
        #expect(server.requests(to: reportPath).isEmpty && model.reportCheck.problem != nil)

        model.reportCheck.handle(.token("r1"))
        server[reportPath] = .error(429, "RATE_LIMITED", "Too many tries.")
        #expect(await !model.emailReport(email: " a@x.test ", consent: true))
        #expect(model.reportNotice == "Too many tries." && model.reportCheck.token == nil && model.reportSentTo == nil)

        model.reportCheck.handle(.token("r2"))
        server[reportPath] = result
        #expect(await model.emailReport(email: "a@x.test", consent: false))
        let bodies = server.bodies(to: reportPath)
        #expect(bodies.map { $0["turnstileToken"] as? String } == ["r1", "r2"])
        let body = try #require(bodies.last)
        #expect(body["email"] as? String == "a@x.test" && body["consentMarketing"] as? Bool == false)
        #expect((body["inputs"] as? [String: Any])?["mrrCents"] as? Int == 500_000)
        #expect(model.reportSentTo == "a@x.test" && model.reportCheck.token == nil)
    }

    @Test func theReportNeedsAnEstimateAndAnAddress() async {
        await model.load()
        #expect(await !model.emailReport(email: "a@x.test", consent: false))
        model.draft = draft()
        await model.estimateValue()
        #expect(await !model.emailReport(email: "not an address", consent: false))
        #expect(model.emailProblem == "Enter a valid email address." && server.requests(to: reportPath).isEmpty)
        server[reportPath] = .error(400, "VALIDATION_FAILED", "Enter a valid email address.")
        #expect(await !model.emailReport(email: "a@b", consent: false))
        #expect(model.emailProblem == "Enter a valid email address." && model.reportNotice == nil)
    }

    @Test func aServerRefusalIsShown() async {
        server[estimatePath] = .error(400, "VALIDATION_FAILED", "Monthly churn must be between 0% and 100%.")
        await model.load()
        model.draft = draft()
        await model.estimateValue()
        #expect(model.notice == "Monthly churn must be between 0% and 100%." && model.estimate == nil)
    }

    @Test func categoriesThatDontLoadLeaveNotSure() async {
        server["/api/v1/categories"] = .error(500, "INTERNAL", "Down.")
        await model.load()
        #expect(model.categories.isEmpty)
    }
}
