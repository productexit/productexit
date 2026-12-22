import Foundation
import Observation
import ProductExitKit

/// Corrects the account's email address, for someone whose confirmation can't arrive. The server saves the whole profile
/// at once, so a new account, which has only a display name, gives its name here too.
@MainActor
@Observable
public final class EmailChangeForm {
    /// In the order they appear.
    public enum Field: CaseIterable, Sendable { case email, firstName, lastName, password }

    public var email = "" { didSet { if email != oldValue { problems[.email] = nil } } }
    public var firstName = "" { didSet { if firstName != oldValue { problems[.firstName] = nil } } }
    public var lastName = "" { didSet { if lastName != oldValue { problems[.lastName] = nil } } }
    public var password = "" { didSet { if password != oldValue { problems[.password] = nil } } }

    public private(set) var problems: [Field: String] = [:]
    public private(set) var notice: String?
    public private(set) var isWorking = false
    /// The account has no first and last name yet.
    public private(set) var needsName: Bool

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: AccountAPI
    /// Who opened the form, with the address they had then.
    @ObservationIgnored private let opener: User?

    public init(session: SessionModel) {
        self.session = session
        api = AccountAPI(client: session.client)
        opener = session.user
        needsName = session.user.map(Self.lacksName) ?? true
        firstName = session.user?.firstName ?? ""
        lastName = session.user?.lastName ?? ""
    }

    /// Worth asking about before it is lost.
    public var hasEntries: Bool { !email.trimmed.isEmpty || !password.isEmpty }

    public var firstProblem: Field? { Field.allCases.first { problems[$0] != nil } }
    /// What VoiceOver says when a try fails.
    public var announcement: String? {
        guard let first = firstProblem, let problem = problems[first] else { return notice }
        return problems.count == 1 ? problem : "\(problems.count) things to fix. \(problem)"
    }

    /// Picks up a name they have since given on the website. Call when the form appears.
    public func load() async {
        guard needsName, let user = try? await api.user(), user.id == opener?.id, !Self.lacksName(user), firstName.isEmpty, lastName.isEmpty else { return }
        (firstName, lastName) = (user.firstName, user.lastName)
        needsName = false
    }

    /// - Returns: whether the address changed, and an email is on its way to the new one.
    public func submit() async -> Bool {
        guard !isWorking, let current = session.user else { return false }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        guard let opener, current.id == opener.id else {
            notice = APIError.sessionChanged.message // what they typed is about someone else's account
            return false
        }
        let email = EmailAddress.cleaned(email)
        // An earlier try worked, and its answer was lost.
        if current.email != opener.email, email.lowercased() == current.email.lowercased() {
            problems = [:]
            password = ""
            return true
        }
        problems = check(email, current: current.email)
        guard problems.isEmpty else { return false }
        do {
            // Everything that isn't asked here goes back as it is now.
            let user = try await api.user()
            guard user.id == current.id else { throw APIError.sessionChanged }
            try await api.save(ProfileUpdate(
                user, firstName: needsName ? firstName : nil, lastName: needsName ? lastName : nil, email: email, password: password
            ))
            await session.refreshUser()
        } catch is CancellationError {
            return false
        } catch {
            // The server changes the address before the rest of the profile, and an answer can be lost.
            await session.refreshUser()
            guard session.user?.id == current.id, session.user?.email.lowercased() == email.lowercased() else {
                show(error)
                return false
            }
        }
        password = ""
        return true
    }

    // MARK: Plumbing

    private static func lacksName(_ user: User) -> Bool { user.firstName.isEmpty || user.lastName.isEmpty }

    private func check(_ email: String, current: String) -> [Field: String] {
        var problems: [Field: String] = [:]
        problems[.email] = EmailAddress.problem(with: email)
            ?? (email.lowercased() == current.lowercased() ? "This is already your address." : nil)
        if needsName {
            (problems[.firstName], problems[.lastName]) = ProfileUpdate.nameProblems(first: firstName, last: lastName)
        }
        if password.isEmpty { problems[.password] = "Enter your password." }
        return problems
    }

    private func show(_ error: any Error) {
        switch (error as? APIError)?.code {
        case "EMAIL_TAKEN": problems[.email] = error.userMessage
        case "OBJECTIONABLE_CONTENT" where needsName: problems[.firstName] = error.userMessage
        default: notice = error.userMessage
        }
    }
}
