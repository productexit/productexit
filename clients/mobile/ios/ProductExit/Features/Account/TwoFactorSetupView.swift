import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Turns two-factor on. The phone can't scan its own screen, so opening the authenticator app comes before the QR code.
struct TwoFactorSetupView: View {
    private let finish: (AccountPage?) -> Void
    @State private var setup: TwoFactorSetup
    @State private var notice: String?
    @State private var isCopied = false
    @State private var isShowingQR = false
    @FocusState private var isFocused: Bool
    @Environment(\.openURL) private var openURL

    /// - Parameter finish: they are done here. With a page when they need another one next.
    init(client: APIClient, finish: @escaping (AccountPage?) -> Void) {
        self.finish = finish
        _setup = State(initialValue: TwoFactorSetup(client: client))
    }

    var body: some View {
        Group {
            switch setup.step {
            case .start:
                FormScreen {
                    PageTitle("Turn on two-factor", subtitle: "Enter your password first.")
                    PasswordEntry(text: $setup.password, submit: start)
                    if let notice = setup.notice { NoticeView(text: notice) }
                    SubmitButton(title: "Continue", isWorking: setup.isWorking, action: start)
                }
            case .key(let key):
                FormScreen { self.key(key) }
                    .coveredInAppSwitcher()
                    .staysWhile(setup.isWorking) // or the recovery codes would come to nobody
            case .codes(let codes):
                RecoveryCodesView(codes: codes) { finish(nil) }
            case .codesLost:
                FormScreen {
                    PageTitle("Two-factor is on")
                    NoticeView(text: "Your recovery codes didn't reach this phone. Make new ones now, or you could be locked out if you lose your authenticator app.")
                    Button("Make recovery codes") { finish(.twoFactorChange(.replaceCodes)) }.buttonStyle(.brand)
                }
            }
        }
        .onChange(of: setup.step) { AccessibilityNotification.ScreenChanged().post() } // what had the focus has gone
    }

    private func start() {
        Task {
            await setup.start()
            announce(setup.notice)
        }
    }

    @ViewBuilder
    private func key(_ key: TwoFactorKey) -> some View {
        PageTitle("Turn on two-factor")
        VStack(alignment: .leading, spacing: 12) {
            Text("1. Add Product Exit to your authenticator app").headingStyle(18).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            if let link = key.link {
                Button("Open in authenticator") {
                    notice = nil
                    openURL(link) { isOpened in
                        guard !isOpened else { return }
                        notice = "No authenticator app opened. Copy the key instead, and paste it into your app."
                        announce(notice)
                    }
                }
                .buttonStyle(.brand(.ink))
            }
            if let notice { NoticeView(text: notice) }
            VStack(alignment: .leading, spacing: 4) {
                Text("Or enter this key in the app:").foregroundStyle(Color.peTextSecondary)
                Text(key.spacedSecret).font(.peMono(16)).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
                    .accessibilityLabel("Key")
                    .accessibilityValue(key.secret.map(String.init).joined(separator: " "))
            }
            Button(isCopied ? "Copied for \(SecretPasteboard.minutes) minutes" : "Copy key") {
                SecretPasteboard.copy(key.secret)
                isCopied = true
                announce("Copied")
            }
            .buttonStyle(.brand(.outline))
            if let code = key.qrCode.flatMap(UIImage.init(data:)) {
                DisclosureGroup("Use another device", isExpanded: $isShowingQR) {
                    VStack(alignment: .leading, spacing: 12) {
                        Text("Scan this with the authenticator app on the other device.").foregroundStyle(Color.peTextSecondary)
                        Image(uiImage: code).interpolation(.none).resizable().scaledToFit().frame(maxWidth: 220)
                            .accessibilityLabel("QR code for your authenticator app")
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.top, 8)
                }
                .frame(minHeight: 44)
                .tint(.brand)
            }
        }
        .card()
        VStack(alignment: .leading, spacing: 12) {
            Text("2. Enter the code it shows").headingStyle(18).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            LabeledField("6-digit code", problem: setup.problem) {
                TextField("", text: $setup.code)
                    .textContentType(.oneTimeCode)
                    .keyboardType(.numberPad)
                    .font(.peMono(18))
                    .focused($isFocused)
                    .accessibilityLabel(forField: "6-digit code", problem: setup.problem)
            }
            if let notice = setup.notice { NoticeView(text: notice) }
            SubmitButton(title: "Turn on two-factor", isWorking: setup.isWorking) {
                Task {
                    await setup.confirm()
                    if setup.problem != nil { isFocused = true }
                    announce(setup.problem ?? setup.notice)
                }
            }
            Text("Next you get recovery codes to keep somewhere safe.").font(.peSmall).foregroundStyle(Color.peTextSecondary)
        }
        .card()
    }
}

/// Shows recovery codes, once. There is no way back and no swipe: the way out asks whether they are kept.
struct RecoveryCodesView: View {
    let codes: RecoveryCodes
    let finish: () -> Void

    @State private var isKept = false
    @State private var isCopied = false
    @State private var isSharing = false
    @State private var isAsking = false

    var body: some View {
        FormScreen {
            PageTitle("Save your recovery codes", subtitle: "Each one logs you in once if you lose your authenticator app. We can't show them again.")
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), alignment: .leading)], alignment: .leading, spacing: 10) {
                ForEach(codes.codes, id: \.self) { code in
                    Text(code).font(.peMono(16)).foregroundStyle(Color.peInk)
                        .accessibilityLabel(code.map(String.init).joined(separator: " "))
                }
            }
            .card()
            VStack(spacing: 12) {
                Button("Save or share") { isSharing = true }.buttonStyle(.brand)
                Button(isCopied ? "Copied for \(SecretPasteboard.minutes) minutes" : "Copy") {
                    SecretPasteboard.copy(codes.text)
                    (isCopied, isKept) = (true, true)
                    announce("Copied. Paste them somewhere safe in the next \(SecretPasteboard.minutes) minutes.")
                }
                .buttonStyle(.brand(.outline))
            }
            Text("Keep them in your password manager or on paper, and not only on this phone.")
                .font(.peSmall)
                .foregroundStyle(Color.peTextSecondary)
            Button("I've saved them") { isAsking = true }
                .buttonStyle(.brand(.ink))
                .confirmationDialog(
                    isKept ? "Are the codes somewhere safe?" : "You haven't copied or shared the codes", isPresented: $isAsking, titleVisibility: .visible
                ) {
                    Button(isKept ? "Yes, I'm done" : "I wrote them down", action: finish)
                    Button("Not yet", role: .cancel) {}
                } message: {
                    Text("You won't see them again. Without them, losing your authenticator app can lock you out.")
                }
        }
        .coveredInAppSwitcher()
        .navigationBarBackButtonHidden()
        .interactiveDismissDisabled()
        .sheet(isPresented: $isSharing) {
            ShareSheet(item: codes.text, excluding: [.copyToPasteboard]) { isDone in
                if isDone { isKept = true }
                isSharing = false
            }
            .presentationDetents([.medium, .large])
        }
    }
}

/// Their password, for something a signed-in phone alone isn't enough for.
struct PasswordEntry: View {
    @Binding var text: String
    let submit: () -> Void

    var body: some View {
        LabeledField("Password", problem: nil) {
            SecureField("", text: $text)
                .textContentType(.password)
                .submitLabel(.done)
                .onSubmit(submit)
                .accessibilityLabel(forField: "Password", problem: nil)
        }
    }
}
