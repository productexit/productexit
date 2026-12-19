import Observation
import SwiftUI

/// The open question "is it still you?", and its answer.
@MainActor
@Observable
final class StepUpModel {
    /// The open question. Each has its own number, so an answer to an older one can't land on it.
    private(set) var question: Int?
    private(set) var isWorking = false
    private(set) var error: String?
    @ObservationIgnored private var asked = 0
    @ObservationIgnored private var waiting: CheckedContinuation<Bool, Never>?
    @ObservationIgnored private let confirm: @Sendable (SecondFactor) async throws -> Void

    var isPresented: Bool { question != nil }

    init(confirm: @escaping @Sendable (SecondFactor) async throws -> Void) { self.confirm = confirm }

    /// Cancelling the caller closes the question.
    func ask() async -> Bool {
        guard !Task.isCancelled else { return false } // or it would close somebody else's question
        answer(false)
        asked += 1
        let mine = asked
        return await withTaskCancellationHandler {
            await withCheckedContinuation {
                guard !Task.isCancelled else { return $0.resume(returning: false) }
                waiting = $0
                question = mine
            }
        } onCancel: {
            Task { @MainActor in
                if question == mine { answer(false) }
            }
        }
    }

    func submit(_ factor: SecondFactor) async {
        guard let mine = question, !isWorking else { return }
        isWorking = true
        error = nil
        do {
            try await confirm(factor)
            if question == mine { answer(true) }
        } catch {
            guard question == mine else { return }
            isWorking = false
            if !(error is CancellationError) { self.error = error.userMessage }
        }
    }

    func cancel() { answer(false) }

    private func answer(_ confirmed: Bool) {
        question = nil
        isWorking = false
        error = nil
        waiting?.resume(returning: confirmed)
        waiting = nil
    }
}

#if os(iOS)
extension View {
    /// Asks for a fresh two-factor code whenever `client` needs one, above whatever sheet is open. Put it on the
    /// signed-in root, once.
    public func stepUpPrompt(client: APIClient) -> some View { modifier(StepUpPrompt(client: client)) }
}

private struct StepUpPrompt: ViewModifier {
    let client: APIClient
    @State private var model: StepUpModel
    @State private var window: UIWindow?

    init(client: APIClient) {
        self.client = client
        _model = State(initialValue: StepUpModel { try await client.confirmStepUp($0) })
    }

    func body(content: Content) -> some View {
        content
            .task { await client.stepUp.usePrompt { [model] in await model.ask() } }
            .onDisappear {
                model.cancel()
                close() // `onChange` may not fire on a view that is going away
            }
            // A window of its own: the request often comes from a sheet, and a view can't present over its child's.
            .onChange(of: model.question) { _, question in
                close()
                if question != nil { open() }
            }
    }

    private func open() {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        guard let scene = scenes.first(where: { $0.activationState == .foregroundActive }) ?? scenes.first else {
            return model.cancel()
        }
        let window = UIWindow(windowScene: scene)
        window.windowLevel = .normal + 1
        window.rootViewController = UIHostingController(rootView: StepUpView(model: model).tint(.brand))
        window.makeKeyAndVisible()
        self.window = window
    }

    private func close() {
        window?.isHidden = true
        window = nil
    }
}

private struct StepUpView: View {
    let model: StepUpModel

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    PageTitle("Confirm it's you")
                    SecondFactorForm(
                        instruction: "This action needs a fresh 6-digit code from your authenticator app.",
                        notice: model.error, isWorking: model.isWorking, submit: model.submit
                    )
                }
                .frame(maxWidth: 480)
                .padding(20)
                .frame(maxWidth: .infinity)
            }
            .background(Color.pePage.ignoresSafeArea())
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel") { model.cancel() } } }
        }
        .font(.peBody)
        .accessibilityAddTraits(.isModal)
        .onChange(of: model.error) { _, error in
            if let error { AccessibilityNotification.Announcement(error).post() }
        }
    }
}
#endif
