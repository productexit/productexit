import Foundation
import Observation
import ProductExitKit

/// New Terms or a new Privacy Policy that the person must agree to before they can deal with others.
@MainActor
@Observable
public final class UpdatedTerms {
    public struct Document: Decodable, Identifiable, Hashable, Sendable {
        public let id: String
        public let kind: LegalKind
        public let title: String
        public let version: Int
        public let effectiveAt: Date
    }

    public private(set) var isPresented = false
    /// What they agree to. Empty while presented only when it couldn't load: `notice` says why, and `load()` tries again.
    public private(set) var documents: [Document] = []
    /// Why the last try failed.
    public private(set) var notice: String?
    public private(set) var isWorking = false

    @ObservationIgnored private let session: SessionModel

    init(session: SessionModel) { self.session = session }

    /// Finds out what is pending, and shows it when something is. A failure shows only if this is already on screen.
    public func load() async {
        guard let userID = session.user?.id else { return }
        struct Answer: Decodable { let pending: [Document] }
        isWorking = true
        defer { isWorking = false }
        do {
            let answer: Answer = try await session.client.get("/api/v1/me/legal/pending")
            guard session.user?.id == userID else { return }
            notice = nil
            documents = answer.pending
            isPresented = !documents.isEmpty
        } catch {
            guard session.user?.id == userID else { return }
            notice = error.userMessage
        }
    }

    /// Agrees to `documents`, and to no version that came out since.
    public func accept() async {
        guard !isWorking, !documents.isEmpty, let userID = session.user?.id else { return }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        do {
            let ids = documents.map(\.id)
            try await session.client.send(.post, "/api/v1/me/legal/accept", body: ["documentIds": ids])
            guard session.user?.id == userID else { return }
            reset()
            await load() // a newer version may have started meanwhile
        } catch {
            guard session.user?.id == userID else { return }
            notice = error.userMessage
        }
    }

    /// The server refused a request because something is pending.
    func refused() async {
        guard !isPresented, let userID = session.user?.id else { return }
        await load()
        if notice != nil, session.user?.id == userID { isPresented = true }
    }

    func reset() {
        isPresented = false
        documents = []
        notice = nil
    }
}
