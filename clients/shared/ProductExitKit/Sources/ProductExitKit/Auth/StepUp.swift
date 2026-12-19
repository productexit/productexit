import Foundation

/// Asks the person for a fresh second factor when the server wants one, on behalf of every request at once.
///
/// A question is about one person. It closes without an answer when they sign out, when someone else signs in, or
/// when every request that waited for it was cancelled.
public actor StepUpGate {
    /// Returns true once the server has accepted a code. Its task is cancelled when the question closes: take the
    /// prompt off the screen then.
    public typealias Prompt = @Sendable () async -> Bool

    private struct Question {
        let id = UUID()
        let promptID: UUID
        let userID: String
        /// The session's version when it was asked.
        let version: Int
        var tasks: [Task<Void, Never>] = []
        var waiting: [UUID: CheckedContinuation<Bool, any Error>] = [:]
    }

    private var prompt: (id: UUID, ask: Prompt)?
    private var question: Question?

    /// - Parameter prompt: nil removes it, whoever set it, and a request the server refuses then throws
    ///   `MFA_STEP_UP_REQUIRED`. To remove only your own, use `usePrompt(_:)`.
    public func setPrompt(_ prompt: (@Sendable () async -> Bool)?) { self.prompt = prompt.map { (UUID(), $0) } }

    /// Sets the prompt until the calling task is cancelled, as a view's `.task` is when the view goes away. Then closes
    /// the question it had open, and removes it unless a newer prompt has taken its place.
    public func usePrompt(_ prompt: @escaping Prompt) async {
        guard !Task.isCancelled else { return }
        let id = UUID()
        self.prompt = (id, prompt)
        while !Task.isCancelled { try? await Task.sleep(for: .seconds(3600)) }
        if self.prompt?.id == id { self.prompt = nil }
        if let question, question.promptID == id { close(question.id, confirmed: false) }
    }

    /// Requests refused while the prompt is open wait for the same answer.
    /// - Parameter userID: whose request was refused.
    /// - Returns: false when nobody confirmed, or `userID` is no longer signed in.
    func confirm(_ userID: String, in session: AuthSession) async throws -> Bool {
        let now = await session.snapshot
        guard now.user?.id == userID else { return false }
        // Someone else's question is out of date, unless this caller is.
        if let question, question.userID != userID {
            guard now.version > question.version else { return false }
            close(question.id, confirmed: false)
        }
        let caller = UUID()
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { continuation in
                guard !Task.isCancelled else { return continuation.resume(throwing: CancellationError()) }
                if question == nil {
                    guard let prompt else { return continuation.resume(returning: false) }
                    open(Question(promptID: prompt.id, userID: userID, version: now.version), prompt.ask, session)
                }
                question?.waiting[caller] = continuation
            }
        } onCancel: {
            Task { await self.leave(caller) }
        }
    }

    private func open(_ new: Question, _ ask: @escaping Prompt, _ session: AuthSession) {
        question = new
        question?.tasks = [
            Task { close(new.id, confirmed: await ask()) },
            Task {
                for await snapshot in await session.snapshots() where snapshot.user?.id != new.userID {
                    return close(new.id, confirmed: false)
                }
            },
        ]
    }

    /// Answers everyone at once, even if the prompt ignores its cancellation.
    private func close(_ id: UUID, confirmed: Bool) {
        guard let question, question.id == id else { return }
        self.question = nil
        for task in question.tasks { task.cancel() }
        for caller in question.waiting.values { caller.resume(returning: confirmed) }
    }

    private func leave(_ caller: UUID) {
        guard let continuation = question?.waiting.removeValue(forKey: caller) else { return }
        continuation.resume(throwing: CancellationError())
        if let question, question.waiting.isEmpty { close(question.id, confirmed: false) }
    }
}

extension APIClient {
    static let stepUpPath = "/api/v1/me/mfa/step-up"

    /// Sends a fresh second factor. Good for ten minutes.
    public func confirmStepUp(_ factor: SecondFactor) async throws {
        try await send(.post, Self.stepUpPath, body: factor.fields)
    }
}

extension SecondFactor {
    /// The JSON body the server takes it in. Codes are often pasted or typed with spaces.
    public var fields: [String: String] {
        switch self {
        case .code(let code): ["code": code.filter { !$0.isWhitespace }]
        case .recoveryCode(let code): ["recoveryCode": code.filter { !$0.isWhitespace }]
        }
    }
}
