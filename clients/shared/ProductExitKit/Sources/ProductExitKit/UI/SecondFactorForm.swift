import SwiftUI

/// An authenticator or recovery code: for signing in, for confirming it's still you, and for what else needs one.
public struct SecondFactorForm: View {
    private let instruction: String
    private let notice: String?
    private let isWorking: Bool
    private let submitTitle: String
    private let submit: (SecondFactor) async -> Void
    @State private var usesRecoveryCode = false
    @State private var code = ""
    @FocusState private var isFocused: Bool

    /// - Parameters:
    ///   - instruction: what to do, while it asks for an authenticator code.
    ///   - notice: what went wrong with the last one.
    public init(
        instruction: String, notice: String?, isWorking: Bool, submitTitle: String = "Continue",
        submit: @escaping (SecondFactor) async -> Void
    ) {
        self.instruction = instruction
        self.notice = notice
        self.isWorking = isWorking
        self.submitTitle = submitTitle
        self.submit = submit
    }

    private var label: String { usesRecoveryCode ? "Recovery code" : "Authenticator code" }

    public var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(usesRecoveryCode ? "Enter one of your recovery codes. Each one works once." : instruction)
            if let notice { NoticeView(text: notice) }
            LabeledField(label) {
                TextField("", text: $code)
                    .focused($isFocused)
                    .textContentType(.oneTimeCode)
                    .autocorrectionDisabled()
                    .font(.peMono(18))
                    #if os(iOS)
                    .keyboardType(usesRecoveryCode ? .asciiCapable : .numberPad)
                    .textInputAutocapitalization(.never)
                    #endif
                    .submitLabel(.go)
                    .onSubmit(send)
                    .accessibilityLabel(label)
            }
            SubmitButton(title: submitTitle, isWorking: isWorking, action: send)
            LinkButton(usesRecoveryCode ? "Use an authenticator code" : "Use a recovery code") {
                usesRecoveryCode.toggle()
                code = ""
                isFocused = true
            }
        }
        .onAppear { isFocused = true }
    }

    private func send() {
        guard code.contains(where: { !$0.isWhitespace }) else { isFocused = true; return }
        let factor = usesRecoveryCode ? SecondFactor.recoveryCode(code) : .code(code)
        Task { await submit(factor) }
    }
}

/// A button that looks like a link. The height is on the label: outside the button it wouldn't take taps.
public struct LinkButton: View {
    private let title: String
    private let action: () -> Void

    public init(_ title: String, action: @escaping () -> Void) {
        self.title = title
        self.action = action
    }

    public var body: some View {
        Button(action: action) {
            Text(title)
                .font(.pe(16, .semibold))
                .foregroundStyle(Color.brand)
                .frame(minHeight: 44)
                .contentShape(.rect)
        }
        .buttonStyle(.plain)
    }
}
