import Foundation
import Observation
import ProductExitKit

/// Sends one change at a time, and says honestly what is known when it fails. It never sends anything twice.
@MainActor
@Observable
public final class ActionRunner {
    public private(set) var isRunning = false
    public private(set) var error: String?

    public init() {}

    public func clearError() { error = nil }

    /// - Parameter reload: brings the screen up to date. Called when the change was made, might have been, or lost to
    ///   somebody else's.
    /// - Returns: whether it was made. False too when one is already being sent.
    @discardableResult
    public func run(reload: @MainActor () async -> Void = {}, _ work: @MainActor () async throws -> Void) async -> Bool {
        guard !isRunning else { return false }
        isRunning = true
        defer { isRunning = false }
        error = nil
        do {
            try await work()
            await reload()
            return true
        } catch is CancellationError {
            return false
        } catch {
            if (error as? APIError)?.code == .mfaStepUpRequired { return false } // They closed the prompt.
            self.error = Self.message(for: error)
            if Self.mayHaveChanged(error) { await reload() }
            return false
        }
    }

    private static let sentNothing: Set<URLError.Code> = [.notConnectedToInternet, .cannotConnectToHost, .cannotFindHost, .dnsLookupFailed]

    private static func message(for error: any Error) -> String {
        switch error as? APIError {
        case .network(let reason) where sentNothing.contains(reason.code):
            "You're offline, so nothing was changed. Try again when you're connected."
        case .network: "The connection dropped, so this may have gone through. Check before trying again."
        case .decoding: "This went through, but the app couldn't read the answer. Don't send it again."
        case let refusal?: ([refusal.message] + refusal.missing).joined(separator: "\n")
        case nil: (error as? BoostStatsDraft.Problem)?.message ?? error.userMessage
        }
    }

    private static func mayHaveChanged(_ error: any Error) -> Bool {
        switch error as? APIError {
        case .network(let reason): !sentNothing.contains(reason.code)
        case .decoding: true
        case .response(let response): response.status == 404 || response.status == 409 || response.status >= 500
        default: false
        }
    }
}
