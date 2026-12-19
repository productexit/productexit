import AdminCore
import Foundation
import ProductExitKit
import Testing

@MainActor
struct ActionRunnerTests {
    private func run(_ error: (any Error)?) async -> (done: Bool, error: String?, reloads: Int) {
        let runner = ActionRunner()
        var reloads = 0
        let done = await runner.run(reload: { reloads += 1 }) { if let error { throw error } }
        return (done, runner.error, reloads)
    }

    @Test func success() async {
        let result = await run(nil)
        #expect(result.done)
        #expect(result.error == nil)
        #expect(result.reloads == 1)
    }

    /// Someone else got there first.
    @Test(arguments: [409, 404]) func aConflictKeepsTheMessageAndReloads(status: Int) async {
        let result = await run(response(status, .conflict, "Already approved."))
        #expect(!result.done)
        #expect(result.error == "Already approved.")
        #expect(result.reloads == 1)
    }

    @Test func aRefusalDoesNotReload() async {
        let result = await run(response(400, .validationFailed, "Too long."))
        #expect(result.error == "Too long.")
        #expect(result.reloads == 0)
    }

    @Test func aDroppedConnectionMayHaveGoneThrough() async {
        let result = await run(APIError.network(URLError(.networkConnectionLost)))
        #expect(result.error == "The connection dropped, so this may have gone through. Check before trying again.")
        #expect(result.reloads == 1)
    }

    @Test func offlineSentNothing() async {
        let result = await run(APIError.network(URLError(.notConnectedToInternet)))
        #expect(result.error == "You're offline, so nothing was changed. Try again when you're connected.")
        #expect(result.reloads == 0)
    }

    @Test func anUnreadableAnswerMeansItWentThrough() async {
        let result = await run(APIError.decoding("x"))
        #expect(result.error == "This went through, but the app couldn't read the answer. Don't send it again.")
        #expect(result.reloads == 1)
    }

    @Test func cancellingTheTwoFactorPromptIsNotAnError() async {
        let result = await run(response(403, .mfaStepUpRequired))
        #expect(!result.done)
        #expect(result.error == nil)
    }

    @Test func aDoubleTapSendsOnce() async {
        let runner = ActionRunner()
        var calls = 0
        let tap = { @MainActor in
            Task { @MainActor in await runner.run { calls += 1; try await Task.sleep(for: .milliseconds(30)) } }
        }
        let first = tap(), second = tap()
        let results = [await first.value, await second.value]
        #expect(calls == 1)
        #expect(results.filter { $0 }.count == 1)
        #expect(!runner.isRunning)
    }
}
