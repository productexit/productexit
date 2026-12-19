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
            "Neither of you will be able to message the other, or make offers, bid, sign an NDA or ask questions on the other's listings. "
                + "Open and completed deals between you go on, and offers already made can still be accepted, declined or withdrawn.\n\n"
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
    /// Set it when the server says otherwise, such as in a conversation that was read again.
    public var isBlocked: Bool
    public private(set) var isWorking = false
    /// Why the last try failed. Set it to nil once they have seen it.
    public var problem: Problem?

    @ObservationIgnored private let userID: String

    public init(userID: String, name: String, isBlocked: Bool = false) {
        self.userID = userID
        self.name = name
        self.isBlocked = isBlocked
    }

    /// What there is to offer.
    public var next: BlockChange { isBlocked ? .unblock : .block }

    /// Call when they tap it, and ask them before `submit`.
    public func question(in session: SessionModel) -> Question { Question(change: next, askedID: session.user?.id) }

    /// They said yes.
    /// - Returns: whether the server agreed.
    public func submit(_ question: Question, in session: SessionModel) async -> Bool {
        guard !isWorking else { return false }
        isWorking = true
        defer { isWorking = false }
        problem = nil
        do {
            guard let askedID = question.askedID, session.user?.id == askedID else { throw APIError.sessionChanged }
            let api = BlocksAPI(client: session.client)
            switch question.change {
            case .block: try await api.block(userID)
            case .unblock: try await api.unblock(userID)
            }
            isBlocked = question.change == .block
            return true
        } catch is CancellationError {
        } catch {
            let hasEnded = session.user == nil || error.code == .unauthorized
            problem = Problem(
                title: question.change.failed(name, mayHaveWorked: !hasEnded && error.mayHaveWorked),
                message: hasEnded ? "You've been signed out. Log in, then try again." : error.userMessage
            )
        }
        return false
    }
}

/// Everyone the person signed in has blocked, each with a way to unblock them.
@MainActor
@Observable
public final class BlockedPeople {
    public private(set) var state = Loadable<[BlockedPerson]>.loading
    /// Why the list couldn't be read again, while an older one stays on screen.
    public private(set) var reloadError: String?
    /// Why someone is still blocked.
    public private(set) var notice: String?
    /// Who was just unblocked. Their row has gone, so this is where to look next.
    public private(set) var result: String?
    /// Who is being unblocked, by id.
    public private(set) var working: Set<String> = []

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: BlocksAPI
    /// Whose list this is.
    @ObservationIgnored private let userID: String?
    /// Goes up with every load and every unblock, so that a list from before a newer one is dropped.
    @ObservationIgnored private var latest = 0

    /// Make one per visit.
    public init(session: SessionModel) {
        self.session = session
        api = BlocksAPI(client: session.client)
        userID = session.user?.id
    }

    public func load() async {
        latest += 1
        let mine = latest
        (notice, result) = (nil, nil)
        if state.value == nil { state = .loading }
        do {
            // Its own task: changing `state` can remove the view whose `.task` or refresh this is, as in `Loader`.
            let people = try await Task { [api] in try await api.list() }.value
            guard mine == latest else { return }
            reloadError = nil
            state = .loaded(people)
        } catch is CancellationError {
        } catch {
            guard mine == latest else { return }
            if state.value == nil { state = .failed(message: error.userMessage) } else { reloadError = error.userMessage }
        }
    }

    /// Their row stays until the server agrees.
    /// - Returns: whether it did.
    public func unblock(_ person: BlockedPerson) async -> Bool {
        guard !working.contains(person.id) else { return false }
        working.insert(person.id)
        defer { working.remove(person.id) }
        (notice, result) = (nil, nil)
        do {
            guard let userID, session.user?.id == userID else { throw APIError.sessionChanged }
            try await api.unblock(person.id)
            latest += 1 // a list on its way may be from before this
            state = .loaded((state.value ?? []).filter { $0.id != person.id })
            result = BlockChange.unblock.done(person.displayName)
            return true
        } catch is CancellationError {
        } catch {
            notice = "\(BlockChange.unblock.failed(person.displayName, mayHaveWorked: error.mayHaveWorked)). \(error.userMessage)"
        }
        return false
    }
}
