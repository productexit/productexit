import Foundation
import Observation
import ProductExitKit

/// What `POST /api/v1/valuation` is sent. Money in cents and shares in basis points, never fractions.
public struct ValuationInputs: Codable, Equatable, Sendable {
    public let ttmRevenueCents: Int64
    public let mrrCents: Int64
    public let growthBps: Int
    public let monthlyChurnBps: Int
    public let profitMarginBps: Int
    public let ageMonths: Int
    public let ownerHoursPerWeek: Int
    public let topCustomerShareBps: Int
    /// Empty for "Not sure".
    public let category: String
    public let revenueVerified: Bool
}

/// The server's estimate. The multiples are ratios, not money.
public struct ValuationResult: Decodable, Equatable, Sendable {
    public struct Factor: Decodable, Equatable, Sendable {
        public let label: String
        public let delta: Double
    }

    public let version: String
    public let lowCents: Int64
    public let midCents: Int64
    public let highCents: Int64
    public let multipleRevenue: Double
    /// Nil for a business that makes no profit.
    public let multipleProfit: Double?
    public let baseMultiple: Double
    /// The largest first.
    public let factors: [Factor]
}

/// What was typed into the calculator, read the way the website's `pages/valuation-page.tsx` reads it, so the same
/// figures get the same estimate.
public struct ValuationDraft: Equatable, Sendable {
    /// In the order they appear.
    public enum Field: CaseIterable, Sendable {
        case mrr, ttm, growth, churn, margin, ageMonths, ownerHours, topCustomer
    }

    public var mrr = ""
    public var ttm = ""
    public var growth = ""
    public var churn = ""
    public var margin = ""
    public var ageMonths = ""
    public var ownerHours = ""
    public var topCustomer = ""
    /// A category's API name, or empty for "Not sure".
    public var category = ""
    public var isRevenueVerified = false

    public init() {}

    public subscript(field: Field) -> String {
        get {
            switch field {
            case .mrr: mrr
            case .ttm: ttm
            case .growth: growth
            case .churn: churn
            case .margin: margin
            case .ageMonths: ageMonths
            case .ownerHours: ownerHours
            case .topCustomer: topCustomer
            }
        }
        set {
            switch field {
            case .mrr: mrr = newValue
            case .ttm: ttm = newValue
            case .growth: growth = newValue
            case .churn: churn = newValue
            case .margin: margin = newValue
            case .ageMonths: ageMonths = newValue
            case .ownerHours: ownerHours = newValue
            case .topCustomer: topCustomer = newValue
            }
        }
    }

    /// Anything typed or chosen.
    public var hasEntries: Bool { self != ValuationDraft() }

    /// The inputs, or what to fix next to each field, with the website's words.
    public func check() -> Result<ValuationInputs, Problems> {
        var problems: [Field: String] = [:]
        let mrr = Self.isBlank(mrr) ? 0 : Self.cents(fromMoney: mrr)
        let ttm = Self.isBlank(ttm) ? 0 : Self.cents(fromMoney: ttm)
        if mrr == nil { problems[.mrr] = "Monthly recurring revenue isn’t a valid amount." }
        if ttm == nil { problems[.ttm] = "Trailing 12-month revenue isn’t a valid amount." }
        if mrr == 0, ttm == 0 { problems[.mrr] = "Enter your monthly recurring revenue or your trailing 12-month revenue." }
        let growth = Self.isBlank(growth) ? 0 : Self.bps(fromSignedPercent: growth)
        let churn = Self.bps(fromSignedPercent: churn)
        let margin = Self.bps(fromSignedPercent: margin)
        let top = Self.bps(fromSignedPercent: topCustomer)
        let age = Self.wholeNumber(ageMonths)
        let hours = Self.wholeNumber(ownerHours)
        if growth == nil { problems[.growth] = "12-month growth isn’t a valid percentage." }
        if churn.map({ !(0...10_000).contains($0) }) ?? true { problems[.churn] = "Monthly churn must be between 0% and 100%." }
        if margin.map({ $0 > 10_000 }) ?? true { problems[.margin] = "Profit margin must be a percentage of at most 100%." }
        if top.map({ !(0...10_000).contains($0) }) ?? true {
            problems[.topCustomer] = "Largest customer’s share must be between 0% and 100%."
        }
        if age.map({ $0 > 1200 }) ?? true { problems[.ageMonths] = "Business age must be a number of months." }
        if hours.map({ $0 > 168 }) ?? true { problems[.ownerHours] = "Owner hours per week must be between 0 and 168." }
        guard problems.isEmpty, let mrr, let ttm, let growth, let churn, let margin, let top, let age, let hours else {
            return .failure(Problems(byField: problems))
        }
        return .success(ValuationInputs(
            ttmRevenueCents: ttm, mrrCents: mrr, growthBps: growth, monthlyChurnBps: churn, profitMarginBps: margin,
            ageMonths: age, ownerHoursPerWeek: hours, topCustomerShareBps: top, category: category,
            revenueVerified: isRevenueVerified
        ))
    }

    public struct Problems: Error, Equatable, Sendable {
        public let byField: [Field: String]
    }

    // MARK: Reading what was typed, as `lib/format.ts` does

    /// "$1,234.56" is 123456. Digits with at most two after the point; `$`, commas and spaces are ignored.
    public static func cents(fromMoney text: String) -> Int64? {
        var kept = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if kept.hasPrefix("$") { kept.removeFirst() }
        guard !kept.hasSuffix("."),
              let cents = AmountText.cents(kept, currency: "USD", locale: Locale(identifier: "en_US")),
              cents <= maxSafeInteger
        else { return nil }
        return cents
    }

    /// "-12.5" and "30%" are -1250 and 3000 basis points. At most two digits after the point.
    public static func bps(fromSignedPercent text: String) -> Int? {
        var kept = String(text.filter { $0 != "%" && !$0.isWhitespace })
        let isNegative = kept.hasPrefix("-")
        if isNegative { kept.removeFirst() }
        guard let (whole, fraction) = decimal(kept), let value = scaled(whole, fraction), value <= maxSafeInteger else {
            return nil
        }
        return Int(isNegative ? -value : value)
    }

    /// One to six digits.
    public static func wholeNumber(_ text: String) -> Int? {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard (1...6).contains(trimmed.count), trimmed.allSatisfy(\.isASCIIDigit) else { return nil }
        return Int(trimmed)
    }

    /// The JavaScript website treats amounts beyond this as invalid.
    static let maxSafeInteger: Int64 = 9_007_199_254_740_991

    private static func isBlank(_ text: String) -> Bool { text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    /// `\d+(\.\d{1,2})?`, as its two parts.
    private static func decimal(_ text: String) -> (Substring, Substring)? {
        let parts = text.split(separator: ".", maxSplits: 1, omittingEmptySubsequences: false)
        guard let whole = parts.first, !whole.isEmpty, whole.allSatisfy(\.isASCIIDigit) else { return nil }
        guard parts.count == 2 else { return (whole, "") }
        let fraction = parts[1]
        guard (1...2).contains(fraction.count), fraction.allSatisfy(\.isASCIIDigit) else { return nil }
        return (whole, fraction)
    }

    /// Hundredths, or nil when too large.
    private static func scaled(_ whole: Substring, _ fraction: Substring) -> Int64? {
        let digits = String(whole) + fraction.padding(toLength: 2, withPad: "0", startingAt: 0)
        let significant = digits.drop { $0 == "0" }
        guard significant.count <= 18 else { return nil }
        return Int64(significant.isEmpty ? "0" : String(significant))
    }
}

extension Character {
    fileprivate var isASCIIDigit: Bool { isASCII && isNumber }
}

/// How the result reads, as on the website.
public enum ValuationText {
    /// Whole US dollars, rounded as the website rounds: "$336,000".
    public static func dollars(_ cents: Int64, locale: Locale = .current) -> String {
        let rounded = cents >= 0 ? (cents + 50) / 100 : -((-cents + 49) / 100)
        return Money(cents: rounded * 100, currency: "USD").formatted(trimZeroFraction: true, locale: locale)
    }

    /// "2.8×", rounded as `toFixed(1)`.
    public static func multiple(_ value: Double) -> String { "\(JSNumber.fixed(value, digits: 1))×" }

    /// "+0.4×", "−0.25×": two decimals, rounded as `toFixed(2)`, without a final zero.
    public static func delta(_ value: Double) -> String {
        var digits = JSNumber.fixed(abs(value), digits: 2)
        if digits.hasSuffix("0") { digits.removeLast() }
        return "\(value >= 0 ? "+" : "−")\(digits)×"
    }
}

/// The free calculator, and the report emailed on request. Nothing is stored unless they ask for the report. Works
/// signed out. Make one per screen and `load` it when the screen appears.
@MainActor
@Observable
public final class Valuation {
    /// A category to choose, with the server's name for it.
    public struct Category: Decodable, Hashable, Identifiable, Sendable {
        public let category: String
        public let label: String
        public var id: String { category }
    }

    /// What was estimated, and from what. The report is about these inputs, even once the form has changed.
    public struct Estimate: Equatable, Sendable {
        public let inputs: ValuationInputs
        public let result: ValuationResult
    }

    public var draft = ValuationDraft() {
        didSet {
            for field in ValuationDraft.Field.allCases where draft[field] != oldValue[field] { problems[field] = nil }
        }
    }
    /// What to fix, next to each field.
    public private(set) var problems: [ValuationDraft.Field: String] = [:]
    /// Why the server gave no estimate.
    public private(set) var notice: String?
    public private(set) var isEstimating = false
    public private(set) var estimate: Estimate?
    /// Empty until loaded, and when they couldn't be: "Not sure" is always there.
    public private(set) var categories: [Category] = []

    /// What is wrong with the address for the report.
    public private(set) var emailProblem: String?
    /// Why the report wasn't sent.
    public private(set) var reportNotice: String?
    public private(set) var isSendingReport = false
    /// Where the report went, once it has.
    public private(set) var reportSentTo: String?

    public let estimateCheck = BotCheck()
    public let reportCheck = BotCheck()

    @ObservationIgnored private let client: APIClient
    @ObservationIgnored private var hasLoaded = false

    public init(client: APIClient) { self.client = client }

    /// What VoiceOver says when an estimate isn't made.
    public var announcement: String? {
        let shown = ValuationDraft.Field.allCases.compactMap { problems[$0] }
        guard let first = shown.first else { return notice ?? estimateCheck.problem }
        return shown.count == 1 ? first : "\(shown.count) things to fix. \(first)"
    }

    /// Worth asking about before leaving.
    public var hasEntries: Bool { draft.hasEntries }

    public func load() async {
        guard !hasLoaded else { return }
        hasLoaded = true
        // Their own tasks: opening another screen cancels the view's, and a check would stay at "loading".
        await Task { [client, estimateCheck, reportCheck] in
            async let estimate: Void = estimateCheck.load(from: client)
            async let report: Void = reportCheck.load(from: client)
            _ = await (estimate, report)
        }.value
        struct Answer: Decodable { let categories: [Category] }
        if let answer: Answer = try? await Task(operation: { [client] in try await client.get("/api/v1/categories") }).value {
            categories = answer.categories
        }
    }

    /// Asks the server for an estimate, or says why not in `problems`, `notice` or the bot check.
    public func estimateValue() async {
        guard !isEstimating else { return }
        notice = nil
        let inputs: ValuationInputs
        switch draft.check() {
        case .failure(let found):
            problems = found.byField
            return
        case .success(let checked):
            problems = [:]
            inputs = checked
        }
        guard estimateCheck.allowsSubmit() else { return }
        isEstimating = true
        defer {
            isEstimating = false
            estimateCheck.reset() // a token works once
        }
        struct Body: Encodable, Sendable {
            let inputs: ValuationInputs
            let turnstileToken: String?

            func encode(to encoder: any Encoder) throws {
                try inputs.encode(to: encoder)
                var container = encoder.container(keyedBy: Key.self)
                try container.encodeIfPresent(turnstileToken, forKey: .turnstileToken)
            }

            enum Key: CodingKey { case turnstileToken }
        }
        struct Answer: Decodable { let result: ValuationResult }
        do {
            let answer: Answer = try await client.post(
                "/api/v1/valuation", body: Body(inputs: inputs, turnstileToken: estimateCheck.token)
            )
            if estimate?.inputs != inputs { (reportSentTo, reportNotice, emailProblem) = (nil, nil, nil) }
            estimate = Estimate(inputs: inputs, result: answer.result)
        } catch is CancellationError {
        } catch {
            notice = error.userMessage
        }
    }

    /// Emails the report on the last estimate. This is the only call that stores their figures.
    /// - Returns: whether it was sent.
    @discardableResult
    public func emailReport(email: String, consent: Bool) async -> Bool {
        guard !isSendingReport, let estimate else { return false }
        reportNotice = nil
        let address = EmailAddress.cleaned(email)
        emailProblem = EmailAddress.problem(with: address)
        guard emailProblem == nil, reportCheck.allowsSubmit() else { return false }
        isSendingReport = true
        defer {
            isSendingReport = false
            reportCheck.reset()
        }
        struct Body: Encodable, Sendable {
            let email: String
            let consentMarketing: Bool
            let inputs: ValuationInputs
            let turnstileToken: String?
        }
        do {
            try await client.send(.post, "/api/v1/valuation/report", body: Body(
                email: address, consentMarketing: consent, inputs: estimate.inputs, turnstileToken: reportCheck.token
            ))
            reportSentTo = address
            return true
        } catch is CancellationError {
        } catch {
            if error.code == .validationFailed || error.code == .badRequest {
                emailProblem = error.userMessage
            } else {
                reportNotice = error.userMessage
            }
        }
        return false
    }
}
