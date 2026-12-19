import Foundation
import ProductExitKit

public enum BoostActionKind: CaseIterable, Sendable {
    case approve, launch, retry, resume, requestChanges, editCopy, enterStats, sync, pause, end, reject
}

extension BoostDetail {
    /// What an admin may do now. The server checks again.
    public func available(now: Date = .now) -> Set<BoostActionKind> {
        guard canAct else { return [] }
        let status = summary.status
        let started = summary.startsAt.map { $0 <= now } ?? false
        let isReviewing = status == .pendingApproval || status == .changesRequested
        // Paused for a new ad, because the NDA now hides something the old one showed: it waits for both approvals.
        let awaitsNewAd = status == .paused && (summary.staffApprovedAt == nil || summary.sellerApprovedAt == nil)
        let canRetry = meta?.canRetry ?? false
        var can: Set<BoostActionKind> = []
        func allow(_ kind: BoostActionKind, _ condition: Bool) { if condition { can.insert(kind) } }
        allow(.approve, (status == .pendingApproval || awaitsNewAd) && summary.staffApprovedAt == nil && !creative.contentHash.isEmpty)
        allow(.requestChanges, status == .pendingApproval)
        allow(.editCopy, isReviewing || awaitsNewAd || (status == .rejected && canRetry))
        // Only before it runs. One that has started is ended early instead.
        allow(.reject, isReviewing || status == .approved || ((status == .scheduled || status == .paused) && !started))
        // The Marketing API launches by itself. Staff do it by hand only once it gave up.
        allow(.launch, status == .approved && (meta == nil || meta?.gaveUpAt != nil))
        allow(.enterStats, summary.startsAt != nil && fulfilment == .manual)
        allow(.sync, meta?.canForceSync ?? false)
        allow(.retry, canRetry)
        allow(.pause, status == .running || status == .scheduled)
        allow(.resume, status == .paused)
        allow(.end, [.approved, .scheduled, .running, .paused].contains(status))
        return can
    }
}

public struct BoostStatsDay: Encodable, Equatable, Sendable {
    public let day: String
    public let impressions: Int
    public let reach: Int
    public let clicks: Int
    public let spendCents: Int64
}

public enum BoostAction: Sendable {
    public enum PauseReason: String, Sendable { case staff, platformRejected = "platform_rejected" }

    case approve(version: Int)
    case requestChanges(note: String)
    case editCopy(headline: String, primaryText: String)
    case reject(reason: String)
    /// A nil start is now.
    case launch(startsAt: Date?, campaignID: String)
    case stats([BoostStatsDay], lifetimeReach: Int?)
    case statsCSV(String, lifetimeReach: Int?)
    case pause(reason: PauseReason, note: String)
    case resume
    case end(note: String)
    case sync
    case retry

    /// Today starts it now. A later day schedules it for that day's start, in this time zone.
    public static func launchTime(for day: Date, now: Date = .now, calendar: Calendar = .current) -> Date? {
        calendar.isDate(day, inSameDayAs: now) ? nil : calendar.startOfDay(for: day)
    }

    var request: (method: HTTPMethod, path: String, body: [String: JSONValue]?) {
        func count(_ value: Int?) -> JSONValue { value.map { .int(Int64($0)) } ?? .null }
        return switch self {
        case .approve(let version): (.post, "approve", ["creativeVersion": count(version)])
        case .requestChanges(let note): (.post, "request-changes", ["note": .string(note)])
        case .editCopy(let headline, let primaryText): (.put, "copy", ["headline": .string(headline), "primaryText": .string(primaryText)])
        case .reject(let reason): (.post, "reject", ["reason": .string(reason)])
        case .launch(let start, let id): (.post, "launch", ["startsAt": start.map { .string($0.ISO8601Format()) } ?? .null, "metaCampaignId": .string(id)])
        case .stats(let days, let reach):
            (.post, "stats", ["lifetimeReach": count(reach), "days": .array(days.map {
                .object(["day": .string($0.day), "impressions": count($0.impressions), "reach": count($0.reach), "clicks": count($0.clicks), "spendCents": .int($0.spendCents)])
            })])
        case .statsCSV(let csv, let reach): (.post, "stats/csv", ["csv": .string(csv), "lifetimeReach": count(reach)])
        case .pause(let reason, let note): (.post, "pause", ["reason": .string(reason.rawValue), "note": .string(note)])
        case .resume: (.post, "resume", nil)
        case .end(let note): (.post, "end", ["note": .string(note)])
        case .sync: (.post, "sync", nil)
        case .retry: (.post, "retry", nil)
        }
    }
}

extension BoostsAPI {
    public static func detail(_ client: APIClient, id: String) async throws -> BoostDetail { try await client.get("/api/v1/admin/boosts/\(id)") }

    public static func perform(_ client: APIClient, id: String, _ action: BoostAction) async throws {
        let request = action.request
        try await client.send(request.method, "/api/v1/admin/boosts/\(id)/\(request.path)", body: request.body)
    }

    /// An ad image, by the address the boost gives.
    public static func creative(_ client: APIClient, path: String) async throws -> Data {
        let parts = URLComponents(string: path)
        return try await client.data(.get, parts?.path ?? path, query: parts?.queryItems ?? [])
    }
}

/// Daily figures typed in from Ads Manager. Entering a day again replaces it.
public struct BoostStatsDraft: Equatable, Sendable {
    public struct Problem: Error, Equatable { public let message: String }

    public struct Day: Equatable, Identifiable, Sendable {
        public let id = UUID()
        public var day: Date
        public var impressions: String
        public var reach: String
        public var clicks: String
        public var spend: String

        public init(day: Date, impressions: String = "", reach: String = "", clicks: String = "", spend: String = "") {
            self.day = day
            self.impressions = impressions
            self.reach = reach
            self.clicks = clicks
            self.spend = spend
        }

        /// By what is in it, to the day.
        public static func == (a: Day, b: Day) -> Bool {
            (a.day.calendarDay, a.impressions, a.reach, a.clicks, a.spend) == (b.day.calendarDay, b.impressions, b.reach, b.clicks, b.spend)
        }

        public var parsed: BoostStatsDay? {
            guard let impressions = FormParsing.wholeNumber(impressions), let reach = FormParsing.wholeNumber(reach),
                  let clicks = FormParsing.wholeNumber(clicks), let spend = FormParsing.cents(spend, currency: "USD") else { return nil }
            return BoostStatsDay(day: day.calendarDay, impressions: impressions, reach: reach, clicks: clicks, spendCents: spend)
        }
    }

    public var days: [Day]
    public var lifetimeReach: String

    public init(day: Date = .now, lifetimeReach: Int) {
        days = [Day(day: day)]
        self.lifetimeReach = lifetimeReach > 0 ? String(lifetimeReach) : ""
    }

    public func parse() throws -> (days: [BoostStatsDay], lifetimeReach: Int?) {
        var rows: [BoostStatsDay] = []
        for day in days {
            guard let row = day.parsed else {
                throw Problem(message: "Fill in every figure for \(day.day.calendarDay): whole numbers, and the spend such as 12.34.")
            }
            guard !rows.contains(where: { $0.day == row.day }) else { throw Problem(message: "\(row.day) is there twice.") }
            rows.append(row)
        }
        return (rows, try parseReach())
    }

    public func parseReach() throws -> Int? {
        if lifetimeReach.trimmingSpaces.isEmpty { return nil }
        guard let reach = FormParsing.wholeNumber(lifetimeReach) else { throw Problem(message: "Lifetime reach must be a whole number.") }
        return reach
    }
}
