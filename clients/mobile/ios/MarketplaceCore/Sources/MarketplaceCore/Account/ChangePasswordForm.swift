import Foundation
import Observation
import ProductExitKit

/// Changes the password of whoever is signed in.
@MainActor
@Observable
public final class ChangePasswordForm {
    /// In the order they appear.
    public enum Field: CaseIterable, Sendable { case current, new, repeated }

    public var current = "" { didSet { if current != oldValue { changed(.current) } } }
    public var new = "" { didSet { if new != oldValue { changed(.new) } } }
    public var repeated = "" { didSet { if repeated != oldValue { changed(.repeated) } } }

    public private(set) var problems: [Field: String] = [:]
    public private(set) var notice: String?
    public private(set) var isWorking = false
    public private(set) var isSaved = false

    @ObservationIgnored private let session: SessionModel
    /// A new password that was sent without a clear answer, so it may be the password now.
    @ObservationIgnored private var unconfirmed: String?

    public init(session: SessionModel) { self.session = session }

    public var hasEntries: Bool { !current.isEmpty || !new.isEmpty || !repeated.isEmpty }
    public var firstProblem: Field? { Field.allCases.first { problems[$0] != nil } }
    /// What VoiceOver says when a try fails.
    public var announcement: String? {
        guard let first = firstProblem, let problem = problems[first] else { return notice }
        return problems.count == 1 ? problem : "\(problems.count) things to fix. \(problem)"
    }

    /// - Returns: whether the password changed. If not, `problems` or `notice` says why, and whether it may have.
    public func submit() async -> Bool {
        guard !isWorking else { return false }
        isWorking = true
        defer { isWorking = false }
        (notice, isSaved) = (nil, false)
        problems = check()
        guard problems.isEmpty else { return false }
        let sent = new
        do {
            try await session.changePassword(current: current, new: sent)
            unconfirmed = nil
            (current, new, repeated) = ("", "", "")
            isSaved = true
            return true
        } catch is CancellationError {
        } catch let error as PasswordChangeUnconfirmed {
            unconfirmed = sent
            notice = error.message
        } catch {
            show(error, sent: sent)
        }
        return false
    }

    // MARK: Plumbing

    /// The server's own rules, which count Unicode scalars.
    private func check() -> [Field: String] {
        var problems: [Field: String] = [:]
        if current.isEmpty { problems[.current] = "Enter your current password." }
        if new.unicodeScalars.count < 12 {
            problems[.new] = "Use at least 12 characters."
        } else if new.unicodeScalars.count > 256 {
            problems[.new] = "Use at most 256 characters."
        } else if new == current {
            problems[.new] = "Choose a password that's different from your current one."
        } else if repeated != new {
            problems[.repeated] = "The new passwords don't match."
        }
        return problems
    }

    private func show(_ error: any Error, sent: String) {
        switch error.code {
        case .validationFailed:
            // The rest of the server's rules are checked here, before sending.
            problems[.current] = unconfirmed == sent
                ? "\(error.userMessage) If you typed your old one, your earlier try worked, and the new password is already in use."
                : error.userMessage
        case "PASSWORD_BREACHED":
            problems[.new] = error.userMessage
        case .conflict, .mfaStepUpRequired:
            notice = error.userMessage
        default:
            notice = unconfirmed == nil
                ? "Your password hasn't changed. \(error.userMessage)"
                : "\(error.userMessage) Your earlier try may still have changed your password."
        }
    }

    private func changed(_ field: Field) {
        problems[field] = nil
        isSaved = isSaved && !hasEntries
    }
}
