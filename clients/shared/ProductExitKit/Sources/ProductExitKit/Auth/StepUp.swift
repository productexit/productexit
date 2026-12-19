/// Asks the person for a fresh second factor when the server wants one, on behalf of every request at once.
public actor StepUpGate {
    private var prompt: (@Sendable () async -> Bool)?
    private var inFlight: Task<Bool, Never>?

    /// - Parameter prompt: asks, and returns true once the server has accepted a code. Nil removes it, and a request
    ///   the server refuses then throws `MFA_STEP_UP_REQUIRED`.
    public func setPrompt(_ prompt: (@Sendable () async -> Bool)?) { self.prompt = prompt }

    /// Requests refused while the prompt is open wait for the same answer.
    func confirm() async -> Bool {
        if let inFlight { return await inFlight.value }
        guard let prompt else { return false }
        let task = Task { await prompt() }
        inFlight = task
        defer { inFlight = nil }
        return await task.value
    }
}

extension APIClient {
    static let stepUpPath = "/api/v1/me/mfa/step-up"

    /// Sends a fresh second factor. Good for ten minutes.
    public func confirmStepUp(_ factor: SecondFactor) async throws {
        let body = switch factor {
        case .code(let code): ["code": code]
        case .recoveryCode(let code): ["recoveryCode": code]
        }
        try await send(.post, Self.stepUpPath, body: body)
    }
}
