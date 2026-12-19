import Foundation
import Observation
import ProductExitKit

/// The body of `PATCH /api/v1/me`. The server saves the whole profile at once, so what isn't changed goes back as it is.
struct ProfileUpdate: Encodable, Equatable, Sendable {
    let firstName, lastName, email: String
    /// Sent only with a new address, which needs it.
    let currentPassword: String?
    let about: String
    let expertise: [String]

    /// - Parameter user: the account as the server has it now.
    init(
        _ user: User, firstName: String? = nil, lastName: String? = nil, about: String? = nil, expertise: [String]? = nil,
        email: String? = nil, password: String? = nil
    ) {
        self.firstName = firstName?.trimmed ?? user.firstName
        self.lastName = lastName?.trimmed ?? user.lastName
        self.about = about?.trimmed ?? user.about
        self.expertise = expertise ?? user.expertise
        self.email = email ?? user.email
        currentPassword = self.email.lowercased() == user.email.lowercased() ? nil : password
    }

    /// The server's rules for a name, which count Unicode scalars.
    static func nameProblems(first: String, last: String) -> (first: String?, last: String?) {
        let first = first.trimmed, last = last.trimmed
        let firstProblem = first.isEmpty ? "Enter your first name." : nil
        if last.isEmpty { return (firstProblem, "Enter your last name.") }
        let isTooLong = "\(first) \(last)".unicodeScalars.count > 80
        return (firstProblem, isTooLong ? "Use at most 80 characters for your first and last name together." : nil)
    }
}

extension String {
    var trimmed: String { trimmingCharacters(in: .whitespacesAndNewlines) }
}

/// What others see about the person: their name, a few words and their qualifications. The photo and the email address
/// are saved apart.
@MainActor
@Observable
public final class ProfileDraft {
    /// In the order they appear.
    public enum Field: CaseIterable, Sendable { case firstName, lastName, about, expertise }

    public static let maxExpertise = 12
    static let advisedAboutLength = 150

    public var firstName = "" { didSet { if firstName != oldValue { changed(.firstName) } } }
    public var lastName = "" { didSet { if lastName != oldValue { changed(.lastName) } } }
    public var about = "" { didSet { if about != oldValue { changed(.about) } } }
    public private(set) var expertise: [String] = [] { didSet { if expertise != oldValue { changed(.expertise) } } }
    /// What they are typing to add to `expertise`.
    public var qualification = "" { didSet { if qualification != oldValue { changed(.expertise) } } }

    public private(set) var problems: [Field: String] = [:]
    public private(set) var notice: String?
    public private(set) var isWorking = false
    /// What is on screen is what the server has, since the last save.
    public private(set) var isSaved = false

    private struct Values: Equatable {
        var firstName, lastName, about: String
        var expertise: [String]
    }

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: AccountAPI
    @ObservationIgnored private let userID: String
    /// What they started from: what the server has, as far as this knows.
    private var original: Values

    /// - Parameter user: who is signed in.
    public init(session: SessionModel, user: User) {
        self.session = session
        api = AccountAPI(client: session.client)
        userID = user.id
        original = Values(firstName: user.firstName, lastName: user.lastName, about: user.about, expertise: user.expertise)
        (firstName, lastName, about, expertise) = (user.firstName, user.lastName, user.about, user.expertise)
    }

    public var hasChanges: Bool { !edited.isEmpty || !qualification.trimmed.isEmpty }
    public var firstProblem: Field? { Field.allCases.first { problems[$0] != nil } }
    /// What VoiceOver says when a save fails.
    public var announcement: String? {
        guard let first = firstProblem, let problem = problems[first] else { return notice }
        return problems.count == 1 ? problem : "\(problems.count) things to fix. \(problem)"
    }
    /// How much they have written, and how much helps.
    public var aboutHint: String {
        let count = about.trimmed.count
        return count < Self.advisedAboutLength ? "\(count) of \(Self.advisedAboutLength) characters recommended." : "\(count) characters. The most is 2,000."
    }

    /// Picks up what they have since changed on the website. What they have begun to change here stays.
    public func load() async {
        await session.refreshUser()
        guard !isWorking, let user = session.user, user.id == userID else { return }
        rebase(onto: ProfileUpdate(user))
    }

    /// Adds `qualification` to the list, or says why not.
    public func addQualification() {
        let new = qualification.trimmed.split(whereSeparator: \.isNewline).joined(separator: " ")
        guard !new.isEmpty else { return qualification = "" }
        if expertise.contains(new) {
            problems[.expertise] = "That's already on your list."
        } else if expertise.count >= Self.maxExpertise {
            problems[.expertise] = "You can list \(Self.maxExpertise). Remove one to add another."
        } else if new.unicodeScalars.count > 80 {
            problems[.expertise] = "Use at most 80 characters for each one."
        } else {
            expertise.append(new)
            qualification = ""
        }
    }

    public func removeQualification(_ item: String) { expertise.removeAll { $0 == item } }

    /// - Returns: whether it was saved. If not, `problems` or `notice` says why.
    public func save() async -> Bool {
        guard !isWorking else { return false }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        isSaved = false
        problems = [:]
        (problems[.firstName], problems[.lastName]) = ProfileUpdate.nameProblems(first: firstName, last: lastName)
        if about.trimmed.unicodeScalars.count > 2000 { problems[.about] = "Use at most 2,000 characters." }
        addQualification() // typed, but not added yet
        guard problems.isEmpty else { return false }
        let edited = edited
        do {
            // What they didn't change goes back as the server has it, which may be newer than here.
            let latest = try await api.user()
            guard latest.id == userID else { throw APIError.sessionChanged }
            let update = ProfileUpdate(
                latest, firstName: edited.contains(.firstName) ? firstName : nil, lastName: edited.contains(.lastName) ? lastName : nil,
                about: edited.contains(.about) ? about : nil, expertise: edited.contains(.expertise) ? expertise : nil
            )
            do {
                try await api.save(update)
            } catch where error.mayHaveWorked {
                guard let user = try? await api.user(), user.id == userID, ProfileUpdate(user) == update else { throw error }
            }
            await session.refreshUser()
            rebase(onto: update)
            isSaved = !hasChanges // they may have typed on meanwhile
            return true
        } catch is CancellationError {
            return false
        } catch {
            // The server doesn't say which words it means.
            if error.code == "OBJECTIONABLE_CONTENT", edited.count == 1, let field = edited.first {
                problems[field] = error.userMessage
            } else {
                notice = error.userMessage
            }
            return false
        }
    }

    // MARK: Plumbing

    private var edited: Set<Field> {
        var edited: Set<Field> = []
        if firstName.trimmed != original.firstName { edited.insert(.firstName) }
        if lastName.trimmed != original.lastName { edited.insert(.lastName) }
        if about.trimmed != original.about { edited.insert(.about) }
        if expertise != original.expertise { edited.insert(.expertise) }
        return edited
    }

    /// Takes what the server has now as the start. Fields they haven't changed show it.
    private func rebase(onto profile: ProfileUpdate) {
        let edited = edited
        original = Values(firstName: profile.firstName, lastName: profile.lastName, about: profile.about, expertise: profile.expertise)
        if !edited.contains(.firstName) { firstName = original.firstName }
        if !edited.contains(.lastName) { lastName = original.lastName }
        if !edited.contains(.about) { about = original.about }
        if !edited.contains(.expertise) { expertise = original.expertise }
    }

    private func changed(_ field: Field) {
        problems[field] = nil
        isSaved = false
    }
}
