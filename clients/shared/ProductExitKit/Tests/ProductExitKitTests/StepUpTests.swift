import Foundation
import Testing
@testable import ProductExitKit

struct StepUpTests {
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
}

@MainActor
struct StepUpPromptTests {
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
}
