import Foundation
import Observation
import ProductExitKit

/// Blocking or unblocking someone, in the words that ask first and tell how it went.
public enum BlockChange: Sendable {
    case block, unblock

    /// On the button.
    public var verb: String {
        switch self {
        case .block: "Block"
        case .unblock: "Unblock"
        }
    }

    public func question(_ name: String) -> String { "\(verb) \(name)?" }

    /// What it does and doesn't do.
    public var explanation: String {
        switch self {
        case .block:
            "Neither of you will be able to message the other, or to make or counter an offer, bid, sign an NDA, ask questions or be "
                + "invited on the other's listings.\n\n"
                + "Open and completed deals between you go on, and pending offers can still be accepted, declined or withdrawn. "
                + "Old conversations stay readable.\n\n"
                + "We won't tell them. Blocking doesn't report them to us."
        case .unblock:
            "You'll be able to contact each other again, unless they have blocked you. We won't tell them."
        }
    }

    public func done(_ name: String) -> String {
        switch self {
        case .block: "\(name) is blocked."
        case .unblock: "\(name) is unblocked."
        }
    }

    /// Without a full stop, for a title.
    func failed(_ name: String, mayHaveWorked: Bool) -> String {
        switch self {
        case .block: mayHaveWorked ? "\(name) may not be blocked" : "\(name) isn't blocked"
        case .unblock: mayHaveWorked ? "\(name) may still be blocked" : "\(name) is still blocked"
        }
    }
}

/// Blocks or unblocks one person, from wherever they show up.
@MainActor
@Observable
public final class Blocking {
    /// What is asked, and of whom. Fixed when the question opens, since the screen may refresh under it.
    public struct Question: Equatable, Sendable {
        public let change: BlockChange
        let askedID: String?
    }

    public struct Problem: Equatable, Sendable {
        public let title: String
        public let message: String
    }

    public let name: String
    /// Whether the person signed in now has blocked them. Set it when the server says otherwise, such as in a conversation
    /// that was read again.
    public var isBlocked: Bool {
        get { blockedBy != nil && blockedBy == session.user?.id }
        set { blockedBy = newValue ? session.user?.id : nil }
    }
    public private(set) var isWorking = false
    /// Why the last try failed. Set it to nil once they have seen it.
    public var problem: Problem?

    /// Who blocked them, so that it never holds for the next person who signs in.
    private var blockedBy: String?
    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let userID: String

    /// - Parameter isBlocked: whether the person signed in now has already blocked them.
    public init(session: SessionModel, userID: String, name: String, isBlocked: Bool = false) {
        self.session = session
        self.userID = userID
        self.name = name
        blockedBy = isBlocked ? session.user?.id : nil
    }

    /// What there is to offer.
    public var next: BlockChange { isBlocked ? .unblock : .block }

    /// Call when they tap it, and ask them before `submit`.
    public func question() -> Question { Question(change: next, askedID: session.user?.id) }

    /// They said yes.
    /// - Returns: whether the server agreed, and the person asked is still the one signed in.
    public func submit(_ question: Question) async -> Bool {
        guard !isWorking else { return false }
        isWorking = true
        defer { isWorking = false }
        problem = nil
        var isSent = false
        do {
            guard let askedID = question.askedID, session.user?.id == askedID else { throw APIError.sessionChanged }
            isSent = true
            let api = BlocksAPI(client: session.client)
            switch question.change {
            case .block: try await api.block(userID)
            case .unblock: try await api.unblock(userID)
            }
            guard session.user?.id == askedID else { return false }
            isBlocked = question.change == .block
            return true
        } catch is CancellationError {
        } catch {
            if isSent, let now = session.user?.id, now != question.askedID { return false } // not the next person's problem
            let hasEnded = session.user == nil || error.code == .unauthorized
            problem = Problem(
                title: question.change.failed(name, mayHaveWorked: !hasEnded && error.mayHaveWorked),
                message: hasEnded ? "You've been signed out. Log in, then try again." : error.userMessage
            )
        }
        return false
    }
}

/// Everyone the person signed in has blocked, each with a way to unblock them. When someone else signs in, it is empty
/// until it has loaded again, as theirs.
@MainActor
@Observable
public final class BlockedPeople {
    private struct Contents {
        var state = Loadable<[BlockedPerson]>.loading
        var reloadError: String?
        var notice: String?
        var result: String?
        var working: Set<String> = []
    }

    public var state: Loadable<[BlockedPerson]> { shown.state }
    /// Why the list couldn't be read again, while an older one stays on screen.
    public var reloadError: String? { shown.reloadError }
    /// Why someone is still blocked.
    public var notice: String? { shown.notice }
    /// Who was just unblocked. Their row has gone, so this is where to look next.
    public var result: String? { shown.result }
    /// Who is being unblocked, by id.
    public var working: Set<String> { shown.working }

    private var contents = Contents()
    /// Whose `contents` these are.
    private var userID: String?
    private var shown: Contents { session.user?.id == userID ? contents : Contents() }

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: BlocksAPI
    /// Goes up with every load and every unblock.
    @ObservationIgnored private var latest = 0
    /// The newest load or unblock that is on screen. An answer to an older one is dropped; one to a newer one that was then
    /// cancelled is not missed.
    @ObservationIgnored private var settled = 0

    public init(session: SessionModel) {
        self.session = session
        api = BlocksAPI(client: session.client)
        userID = session.user?.id
    }

    public func load() async {
        if session.user?.id != userID {
            userID = session.user?.id
            contents = Contents()
            settle()
        }
        guard let id = userID else { return }
        latest += 1
        let mine = latest
        (contents.notice, contents.result) = (nil, nil)
        if case .failed = contents.state { contents.state = .loading }
        do {
            // Its own task: changing `state` can remove the view whose `.task` or refresh this is, as in `Loader`.
            let people = try await Task { [api] in try await api.list() }.value
            guard mine > settled, isStill(id) else { return }
            settled = mine
            contents.reloadError = nil
            contents.state = .loaded(people)
        } catch is CancellationError {
        } catch {
            guard mine > settled, isStill(id) else { return }
            if contents.state.value == nil {
                contents.state = .failed(message: error.userMessage)
            } else {
                contents.reloadError = error.userMessage
            }
        }
    }

    /// Their row stays until the server agrees.
    /// - Returns: whether it did, and the same person is still signed in.
    public func unblock(_ person: BlockedPerson) async -> Bool {
        // Only from the list of the person signed in now.
        guard let id = userID, state.value?.contains(person) == true, !working.contains(person.id) else { return false }
        contents.working.insert(person.id)
        defer { if userID == id { contents.working.remove(person.id) } }
        (contents.notice, contents.result) = (nil, nil)
        do {
            try await api.unblock(person.id)
            guard isStill(id) else { return false }
            settle() // a list on its way may be from before this
            contents.state = .loaded((contents.state.value ?? []).filter { $0.id != person.id })
            contents.result = BlockChange.unblock.done(person.displayName)
            return true
        } catch is CancellationError {
        } catch {
            guard isStill(id) else { return false }
            contents.notice = "\(BlockChange.unblock.failed(person.displayName, mayHaveWorked: error.mayHaveWorked)). \(error.userMessage)"
        }
        return false
    }

    // MARK: Plumbing

    /// Whether what `id` asked for is still theirs to see.
    private func isStill(_ id: String) -> Bool { userID == id && session.user?.id == id }

    /// Drops the answers of every load on its way.
    private func settle() {
        latest += 1
        settled = latest
    }
}
