import Foundation
import Observation
import ProductExitKit

/// Deletes the account: at once for the person, who is signed out everywhere, and for good after 14 days.
@MainActor
@Observable
public final class AccountDeletion {
    /// In the order they appear.
    public enum Field: CaseIterable, Sendable { case password, confirmation }

    /// What they type to show they mean it. The server asks for the same.
    public static let confirmationWord = "DELETE"

    public var password = "" { didSet { if password != oldValue { problems[.password] = nil } } }
    public var confirmation = "" { didSet { if confirmation != oldValue { problems[.confirmation] = nil } } }

    public private(set) var problems: [Field: String] = [:]
    public private(set) var notice: String?
    /// What they must finish first, in the server's words.
    public private(set) var blockers: String?
    public private(set) var isWorking = false

    /// An earlier try got no answer, so the account may be set to be deleted.
    @ObservationIgnored private var isUnconfirmed = false
    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: AccountAPI

    public init(session: SessionModel) {
        self.session = session
        api = AccountAPI(client: session.client)
    }

    public var firstProblem: Field? { Field.allCases.first { problems[$0] != nil } }
    /// What VoiceOver says when a try fails.
    public var announcement: String? {
        guard let first = firstProblem, let problem = problems[first] else { return blockers ?? notice }
        return problems.count == 1 ? problem : "\(problems.count) things to fix. \(problem)"
    }

    static let unconfirmed = "We didn't get an answer, so your account may already be set to be deleted. "
        + "Check your email: we send you the date when it is. If you've been signed out, logging in cancels the deletion."

    /// Schedules it and signs out, with a message that says when and how to change their mind.
    /// - Returns: whether it was scheduled.
    public func submit() async -> Bool {
        guard !isWorking, let user = session.user else { return false }
        isWorking = true
        defer { isWorking = false }
        (notice, blockers) = (nil, nil)
        problems = [:]
        if password.isEmpty { problems[.password] = "Enter your password." }
        let typed = confirmation.trimmed
        if typed != Self.confirmationWord { problems[.confirmation] = "Type \(Self.confirmationWord) in capital letters." }
        guard problems.isEmpty else { return false }
        do {
            let date = try await api.delete(password: password, confirmation: typed)
            password = ""
            if session.user?.id == user.id { await session.reject(message: Self.scheduledMessage(for: date)) }
            return true
        } catch is CancellationError {
        } catch {
            if error.mayHaveWorked { isUnconfirmed = true }
            if session.user == nil, isUnconfirmed {
                // This screen has gone. Where they log in is where they need to know it.
                await session.reject(message: Self.unconfirmed)
                return false
            }
            switch error.code {
            case "ACCOUNT_DELETE_BLOCKED": blockers = error.userMessage
            case .validationFailed: problems[.password] = error.userMessage // the word is right
            default:
                notice = error.mayHaveWorked ? Self.unconfirmed : error.userMessage
            }
        }
        return false
    }

    static func scheduledMessage(for date: Date, locale: Locale = .current, timeZone: TimeZone = .current) -> String {
        var style = Date.FormatStyle(date: .long, time: .shortened, locale: locale)
        style.timeZone = timeZone
        return "Your account will be deleted on \(date.formatted(style)). We've signed you out. Log in before then to keep it."
    }
}
