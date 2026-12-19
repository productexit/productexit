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
    /// The address when the form opened.
    @ObservationIgnored private let oldEmail: String?

    public init(session: SessionModel) {
        self.session = session
        oldEmail = session.user?.email
        needsName = session.user.map(Self.lacksName) ?? true
        firstName = session.user?.firstName ?? ""
        lastName = session.user?.lastName ?? ""
    }

    public var firstProblem: Field? { Field.allCases.first { problems[$0] != nil } }
    /// What VoiceOver says when a try fails.
    public var announcement: String? {
        guard let first = firstProblem, let problem = problems[first] else { return notice }
        return problems.count == 1 ? problem : "\(problems.count) things to fix. \(problem)"
    }

    /// Picks up a name they have since given on the website. Call when the form appears.
    public func load() async {
        guard needsName, let user = try? await latestUser(), !Self.lacksName(user), firstName.isEmpty, lastName.isEmpty else { return }
        (firstName, lastName) = (user.firstName, user.lastName)
        needsName = false
    }

    /// - Returns: whether the address changed, and an email is on its way to the new one.
    public func submit() async -> Bool {
        guard !isWorking, let current = session.user else { return false }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        let email = EmailAddress.cleaned(email)
        // An earlier try worked, and its answer was lost.
        if let oldEmail, current.email != oldEmail, email.lowercased() == current.email.lowercased() {
            problems = [:]
            password = ""
            return true
        }
        problems = check(email, current: current.email)
        guard problems.isEmpty else { return false }
        struct Body: Encodable {
            let firstName, lastName, email, currentPassword, about: String
            let expertise: [String]
        }
        do {
            // Everything that isn't asked here goes back as it is now.
            let user = try await latestUser()
            guard user.id == current.id else { throw APIError.sessionChanged }
            try await session.client.send(.patch, "/api/v1/me", body: Body(
                firstName: needsName ? trimmed(firstName) : user.firstName, lastName: needsName ? trimmed(lastName) : user.lastName,
                email: email, currentPassword: password, about: user.about, expertise: user.expertise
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
    private func trimmed(_ text: String) -> String { text.trimmingCharacters(in: .whitespacesAndNewlines) }

    private func latestUser() async throws -> User {
        struct Answer: Decodable { let user: User }
        let answer: Answer = try await session.client.get("/api/v1/me")
        return answer.user
    }

    private func check(_ email: String, current: String) -> [Field: String] {
        var problems: [Field: String] = [:]
        problems[.email] = EmailAddress.problem(with: email)
            ?? (email.lowercased() == current.lowercased() ? "This is already your address." : nil)
        if needsName {
            if trimmed(firstName).isEmpty { problems[.firstName] = "Enter your first name." }
            if trimmed(lastName).isEmpty {
                problems[.lastName] = "Enter your last name."
            } else if "\(trimmed(firstName)) \(trimmed(lastName))".unicodeScalars.count > 80 {
                problems[.lastName] = "Use at most 80 characters for your first and last name together."
            }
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
