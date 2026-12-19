import Observation
import SwiftUI

/// The open question "is it still you?", and its answer.
@MainActor
@Observable
final class StepUpModel {
    private(set) var isPresented = false
    private(set) var isWorking = false
    private(set) var error: String?
    @ObservationIgnored private var waiting: CheckedContinuation<Bool, Never>?
    @ObservationIgnored private let confirm: @Sendable (SecondFactor) async throws -> Void

    init(confirm: @escaping @Sendable (SecondFactor) async throws -> Void) { self.confirm = confirm }

    func ask() async -> Bool {
        answer(false)
        return await withCheckedContinuation {
            waiting = $0
            error = nil
            isPresented = true
        }
    }

    func submit(_ factor: SecondFactor) async {
        guard isPresented, !isWorking else { return }
        isWorking = true
        defer { isWorking = false }
        error = nil
        do {
            try await confirm(factor)
            answer(true)
        } catch is CancellationError {
        } catch {
            self.error = error.userMessage
        }
    }

    func cancel() { answer(false) }

    private func answer(_ confirmed: Bool) {
        isPresented = false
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
            .task { await client.stepUp.setPrompt { [model] in await model.ask() } }
            .onDisappear {
                model.cancel()
                Task { await client.stepUp.setPrompt(nil) }
            }
            // A window of its own: the request often comes from a sheet, and a view can't present over its child's.
            .onChange(of: model.isPresented) { _, isPresented in isPresented ? open() : close() }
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
    @State private var usesRecoveryCode = false
    @State private var code = ""
    @FocusState private var isFocused: Bool

    private var label: String { usesRecoveryCode ? "Recovery code" : "Authenticator code" }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    PageTitle("Confirm it's you")
                    Text(usesRecoveryCode
                        ? "Enter one of your recovery codes. Each one works once."
                        : "This action needs a fresh 6-digit code from your authenticator app.")
                        .font(.peBody).foregroundStyle(Color.peTextSecondary)
                    if let error = model.error {
                        Text(error).font(.peSmall).foregroundStyle(Color.peDanger)
                            .onAppear { AccessibilityNotification.Announcement(error).post() }
                    }
                    TextField(label, text: $code)
                        .focused($isFocused)
                        .textContentType(.oneTimeCode)
                        .keyboardType(usesRecoveryCode ? .asciiCapable : .numberPad)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .font(.peMono(18))
                        .submitLabel(.go)
                        .onSubmit(submit)
                        .padding(.horizontal, 12)
                        .frame(minHeight: 48)
                        .background(Color.peSurface, in: .rect(cornerRadius: 10))
                        .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peTextMuted) }
                    Button(model.isWorking ? "Checking…" : "Continue", action: submit).buttonStyle(.brand)
                    Button(usesRecoveryCode ? "Use an authenticator code" : "Use a recovery code") {
                        usesRecoveryCode.toggle()
                        code = ""
                        isFocused = true
                    }
                    .font(.pe(16, .semibold))
                    .frame(minHeight: 44)
                }
                .frame(maxWidth: 480)
                .padding(20)
                .frame(maxWidth: .infinity)
            }
            .background(Color.pePage.ignoresSafeArea())
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel") { model.cancel() } } }
        }
        .accessibilityAddTraits(.isModal)
        .onAppear { isFocused = true }
    }

    private func submit() {
        let code = code.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !code.isEmpty else { isFocused = true; return }
        Task { await model.submit(usesRecoveryCode ? .recoveryCode(code) : .code(code)) }
    }
}
#endif
