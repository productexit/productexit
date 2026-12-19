import Foundation
import Testing
@testable import ProductExitKit

@Suite(.timeLimit(.minutes(1))) struct StepUpTests {
    private static let refused = Reply.error(403, "MFA_STEP_UP_REQUIRED", "Confirm it's you.")

    /// Signed in as alice. `/x` is refused until `refusals` have been given.
    private func rig(refusals: Int = 1) async throws -> Rig {
        let asked = Counter()
        let rig = Rig { request in
            switch request.path {
            case "/api/v1/auth/login": Reply.session(user: request.json["email"] ?? "alice")
            case "/api/v1/auth/logout": Reply.noContent
            case APIClient.stepUpPath: Self.refused
            default: asked.next() <= refusals ? Self.refused : Reply.ok
            }
        }
        try await rig.signIn()
        return rig
    }

    @Test func aRefusedRequestIsSentAgainAfterStepUp() async throws {
        let rig = try await rig()
        await rig.client.stepUp.setPrompt { true }
        let answer: OK = try await rig.client.post("/x", body: ["a": "b"])
        #expect(answer.ok)
        #expect(rig.transport.requests(to: "/x").map(\.json) == [["a": "b"], ["a": "b"]])
    }

    @Test func cancellingStepUpThrowsTheRefusal() async throws {
        let rig = try await rig()
        await rig.client.stepUp.setPrompt { false }
        _ = await expectAPIError(.mfaStepUpRequired) { try await rig.client.send(.post, "/x") }
        #expect(rig.transport.requests(to: "/x").count == 1)
    }

    @Test func withoutAPromptTheRefusalIsThrown() async throws {
        let rig = try await rig()
        _ = await expectAPIError(.mfaStepUpRequired) { try await rig.client.send(.post, "/x") }
        #expect(rig.transport.requests(to: "/x").count == 1)
    }

    @Test func aSecondRefusalIsNotPromptedAgain() async throws {
        let rig = try await rig(refusals: .max)
        let prompts = Counter()
        await rig.client.stepUp.setPrompt { _ = prompts.next(); return true }
        _ = await expectAPIError(.mfaStepUpRequired) { try await rig.client.send(.post, "/x") }
        #expect(prompts.next() == 2)
        #expect(rig.transport.requests(to: "/x").count == 2)
    }

    @Test func requestsRefusedTogetherShareOnePrompt() async throws {
        let rig = try await rig(refusals: 2)
        let prompts = Counter(), gate = Gate()
        await rig.client.stepUp.setPrompt { _ = prompts.next(); await gate.wait(); return true }
        let client = rig.client
        async let first: Void = client.send(.post, "/x")
        async let second: Void = client.send(.post, "/x")
        await eventually("both refused") { rig.transport.requests(to: "/x").count == 2 }
        await settle()
        await gate.open()
        _ = try await (first, second)
        #expect(prompts.next() == 2)
        #expect(rig.transport.requests(to: "/x").count == 4)
    }

    @Test func confirmingSendsTheFactorAndNeverPrompts() async throws {
        let rig = try await rig()
        let prompts = Counter()
        await rig.client.stepUp.setPrompt { _ = prompts.next(); return true }
        _ = await expectAPIError(.mfaStepUpRequired) { try await rig.client.confirmStepUp(.code("123456")) }
        _ = await expectAPIError(.mfaStepUpRequired) { try await rig.client.confirmStepUp(.recoveryCode("abc")) }
        #expect(prompts.next() == 1)
        #expect(rig.transport.requests(to: APIClient.stepUpPath).map(\.json) == [["code": "123456"], ["recoveryCode": "abc"]])
    }

    @Test func codesAreCleanedAsSignInDoes() async throws {
        let rig = try await rig()
        for factor in [SecondFactor.code(" 123 456\n"), .recoveryCode(" ABCDE- FGHJK\n")] {
            try? await rig.client.confirmStepUp(factor)
            _ = try? await rig.session.signIn(MFAChallenge(token: "t", expiresAt: nil), with: factor)
        }
        #expect(rig.transport.requests(to: APIClient.stepUpPath).map(\.json) == [["code": "123456"], ["recoveryCode": "ABCDE-FGHJK"]])
        #expect(rig.transport.requests(to: AuthSession.mfaPath).map(\.json)
            == [["mfaToken": "t", "code": "123456"], ["mfaToken": "t", "recoveryCode": "ABCDE-FGHJK"]])
    }

    @Test func signingOutWhileThePromptIsOpenNeverResends() async throws {
        let rig = try await rig()
        await rig.client.stepUp.setPrompt { await rig.session.signOut(); return true }
        await #expect(throws: APIError.sessionChanged) { try await rig.client.send(.post, "/x") }
        #expect(rig.transport.requests(to: "/x").count == 1)
    }

    @Test func switchingAccountWhileThePromptIsOpenNeverResends() async throws {
        let rig = try await rig()
        await rig.client.stepUp.setPrompt {
            await rig.session.signOut()
            try? await rig.signIn("bob")
            return true
        }
        await #expect(throws: APIError.sessionChanged) { try await rig.client.send(.post, "/x") }
        #expect(rig.transport.requests(to: "/x").count == 1)
    }

    // MARK: A prompt nobody answers

    @Test(arguments: [nil, "bob"]) @MainActor
    func thePromptClosesWhenTheSessionEnds(next: String?) async throws {
        let rig = try await rig()
        let model = StepUpModel { _ in }
        await rig.client.stepUp.setPrompt { await model.ask() }
        let request = Task { try await rig.client.send(.post, "/x") }
        await eventually("asked") { model.isPresented }
        await rig.session.signOut()
        if let next { try await rig.signIn(next) }
        await eventually("closed") { !model.isPresented }
        model.cancel() // so a prompt that stayed open fails the test instead of hanging it
        await #expect(throws: APIError.sessionChanged) { try await request.value }
        #expect(rig.transport.requests(to: "/x").count == 1)
    }

    @Test func anOldScreensPromptGoesWithoutTakingTheNewOne() async throws {
        let rig = try await rig()
        let gate = rig.client.stepUp
        let old = Task { await gate.usePrompt { false } }
        await settle()
        let new = Task { await gate.usePrompt { true } }
        await settle()
        old.cancel()
        await old.value
        try await rig.client.send(.post, "/x")
        new.cancel()
        await new.value
        #expect(try await !gate.confirm("alice", in: rig.session))
    }

    @Test @MainActor func aPromptThatGoesAwayClosesItsQuestion() async throws {
        let rig = try await rig()
        let model = StepUpModel { _ in }
        let screen = Task { await rig.client.stepUp.usePrompt { await model.ask() } }
        await settle()
        let request = Task { try await rig.client.send(.post, "/x") }
        await eventually("asked") { model.isPresented }
        screen.cancel()
        let error = await #expect(throws: APIError.self) { try await request.value }
        #expect(error?.code == .mfaStepUpRequired) // still signed in, so it's the refusal
        await eventually("closed") { !model.isPresented }
    }

    /// An app's own prompt may not notice that its task was cancelled.
    @Test func theRequestDoesNotWaitForAPromptThatIgnoresTheSessionEnding() async throws {
        let rig = try await rig()
        let prompts = Counter(), gate = Gate(), finished = Counter()
        await rig.client.stepUp.setPrompt { _ = prompts.next(); await gate.wait(); return true }
        let request = Task {
            defer { _ = finished.next() }
            try await rig.client.send(.post, "/x")
        }
        await eventually("refused") { rig.transport.requests(to: "/x").count == 1 }
        await settle()
        await rig.session.signOut()
        await settle()
        #expect(finished.next() == 2)
        await gate.open()
        await #expect(throws: APIError.sessionChanged) { try await request.value }
        #expect(rig.transport.requests(to: "/x").count == 1)
    }

    @Test @MainActor func aRefreshLeavesThePromptOpen() async throws {
        let rig = Rig { request in
            switch request.path {
            case "/api/v1/auth/login": Reply.session()
            case "/api/v1/auth/refresh": Reply.session(access: "access-2", refresh: "refresh-2")
            case "/y": request.bearer == "Bearer access-2" ? Reply.ok : Reply.unauthorized
            default: request.bearer == "Bearer access-2" ? Reply.ok : Self.refused
            }
        }
        try await rig.signIn()
        let model = StepUpModel { _ in }
        await rig.client.stepUp.setPrompt { await model.ask() }
        let request = Task { try await rig.client.send(.post, "/x") }
        await eventually("asked") { model.isPresented }
        try await rig.client.send(.get, "/y")
        await settle()
        #expect(model.isPresented)
        await model.submit(.code("123456"))
        try await request.value
        #expect(rig.transport.requests(to: "/x").map(\.bearer) == ["Bearer access-1", "Bearer access-2"])
    }

    @Test @MainActor func aCancelledCallerLeavesAndTheLastOneClosesThePrompt() async throws {
        let rig = try await rig(refusals: .max)
        let model = StepUpModel { _ in }
        await rig.client.stepUp.setPrompt { await model.ask() }
        let finished = Counter()
        let callers = (0..<2).map { _ in
            Task {
                defer { _ = finished.next() }
                try await rig.client.send(.post, "/x")
            }
        }
        await eventually("both refused") { rig.transport.requests(to: "/x").count == 2 && model.isPresented }
        await settle()
        callers[0].cancel()
        await settle()
        #expect(finished.next() == 2)
        #expect(model.isPresented)
        callers[1].cancel()
        await eventually("closed") { !model.isPresented }
        model.cancel()
        for caller in callers { await #expect(throws: CancellationError.self) { try await caller.value } }
        #expect(rig.transport.requests(to: "/x").count == 2)
    }

}

@MainActor
@Suite(.timeLimit(.minutes(1))) struct StepUpPromptTests {
    private func model(_ confirm: @escaping @Sendable (SecondFactor) async throws -> Void) -> StepUpModel { StepUpModel(confirm: confirm) }

    @Test func aRightCodeConfirms() async {
        let model = model { _ in }
        async let answer = model.ask()
        await eventually("asked") { model.isPresented }
        await model.submit(.code("123456"))
        #expect(await answer)
        #expect(!model.isPresented)
    }

    @Test func aWrongCodeStaysOpen() async {
        let model = model { _ in throw APIError(Reply.error(400, "MFA_INVALID_CODE", "That code isn't right.")) }
        async let answer = model.ask()
        await eventually("asked") { model.isPresented }
        await model.submit(.code("1"))
        #expect(model.isPresented)
        #expect(model.error == "That code isn't right.")
        model.cancel()
        #expect(await !answer)
    }

    @Test func cancelTwiceIsHarmless() async {
        let model = model { _ in }
        async let answer = model.ask()
        await eventually("asked") { model.isPresented }
        model.cancel()
        model.cancel()
        #expect(await !answer)
    }

    @Test func aCallerCancelledBeforeAskingLeavesTheOpenQuestionAlone() async {
        let model = model { _ in }
        async let open = model.ask()
        await eventually("asked") { model.isPresented }
        let question = model.question
        let late = Task {
            while !Task.isCancelled { await Task.yield() }
            return await model.ask()
        }
        late.cancel()
        #expect(await !late.value)
        #expect(model.question == question)
        await model.submit(.code("123456"))
        model.cancel()
        #expect(await open)
    }

    /// The second question's code may still be wrong when the first one's answer arrives.
    @Test(arguments: [true, false]) func aLateAnswerNeverReachesANewerQuestion(accepted: Bool) async {
        let calls = Counter(), gate = Gate()
        let model = model { _ in
            guard calls.next() == 1 else { return }
            await gate.wait()
            if !accepted { throw APIError(Reply.error(400, "MFA_INVALID_CODE", "That code isn't right.")) }
        }
        async let first = model.ask()
        await eventually("asked") { model.isPresented }
        async let late: Void = model.submit(.code("111111"))
        await eventually("sent") { model.isWorking }
        model.cancel()
        #expect(await !first)

        async let second = model.ask()
        await eventually("asked again") { model.isPresented }
        #expect(!model.isWorking)
        await gate.open()
        await late
        #expect(model.isPresented)
        #expect(model.error == nil)
        await model.submit(.code("222222"))
        model.cancel()
        #expect(await second)
    }
}
