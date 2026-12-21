import Foundation

/// How long an auction has left, for the bidding panel: on screen as the website's `timeLeft` writes it, and in
/// words for VoiceOver.
public struct AuctionClock: Hashable, Sendable {
    /// "2d 3h", "4h 12m", "9m 5s" or "Ended", as on the website.
    public let text: String
    /// "2 days 3 hours left", "9 minutes left", "Less than a minute left" or "Ended". It changes at most once a
    /// minute, so VoiceOver never reads a number that is already out of date.
    public let spoken: String
    public let hasEnded: Bool
    /// How often `text` changes: every second in the last hour, every minute before.
    public let refreshInterval: TimeInterval

    public init(endsAt: Date, now: Date) {
        // Whole seconds, rounded down, as the website.
        let total = Int(endsAt.timeIntervalSince(now).rounded(.down))
        hasEnded = total <= 0
        guard total > 0 else {
            text = "Ended"
            spoken = "Ended"
            refreshInterval = 60
            return
        }
        let days = total / 86_400, hours = total % 86_400 / 3600, minutes = total % 3600 / 60, seconds = total % 60
        if days > 0 {
            text = "\(days)d \(hours)h"
            spoken = Self.words([(days, "day"), (hours, "hour")])
        } else if hours > 0 {
            text = "\(hours)h \(minutes)m"
            spoken = Self.words([(hours, "hour"), (minutes, "minute")])
        } else {
            text = "\(minutes)m \(seconds)s"
            spoken = minutes == 0 ? "Less than a minute left" : Self.words([(minutes, "minute")])
        }
        refreshInterval = total < 3600 ? 1 : 60
    }

    /// "1 day 3 hours left", leaving out a zero after the first.
    private static func words(_ parts: [(Int, String)]) -> String {
        let shown = parts.enumerated().filter { $0.offset == 0 || $0.element.0 > 0 }.map(\.element)
        return shown.map { count, unit in "\(count) \(unit)\(count == 1 ? "" : "s")" }.joined(separator: " ") + " left"
    }
}
