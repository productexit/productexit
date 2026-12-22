import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Reads the listing again, after an action changed what the server allows. `ListingPage` provides it.
struct ReloadListing: Sendable {
    let run: @MainActor @Sendable () async -> Void

    @MainActor func callAsFunction() async { await run() }
}

extension EnvironmentValues {
    @Entry var reloadListing = ReloadListing {}
}

// MARK: On the NDA card

/// What the NDA card offers under its text: signing, signing in to sign, and their own signed copy.
struct NDAActions: View {
    @Environment(PushRegistration.self) private var push
    let nda: ListingSections.NDANotice
    @Environment(SessionModel.self) private var session
    @Environment(SignInPrompt.self) private var signInPrompt
    @Environment(\.reloadListing) private var reloadListing
    @State private var isSigning = false
    @State private var didSign = false
    @State private var coming: ComingPage?

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if let title = nda.action.title {
                Button(title) {
                    switch nda.action {
                    case .sign: isSigning = true
                    // Once signed in the page is read again, and says what they can do then.
                    case .signIn: signInPrompt.require {}
                    case .reviewSigned: coming = ComingPage(path: "/studio/ndas", message: "Signed NDAs are reviewed in Studio, on the website for now.")
                    case .none: break
                    }
                }
                .buttonStyle(nda.action == .reviewSigned ? .brand(.outline) : .brand)
                .accessibilityHint(hint)
            }
            if nda.showsSignedCopies, session.user != nil {
                SignedNDACopiesView(listingID: nda.listingID, nda: nda)
            }
        }
        // Read the listing again however the sheet closed: a refusal (already signed, gone) may have changed it too.
        .sheet(isPresented: $isSigning, onDismiss: {
            Task {
                await reloadListing()
                // The button went with the sheet: the card now says the request is with the seller.
                if didSign { announce("NDA signed. The seller is reviewing your request.") }
                let signed = didSign
                didSign = false
                if signed { await push.offerAfterAction() }
            }
        }) {
            NDASheet(flow: NDAFlow(listingID: nda.listingID, client: session.client)) { didSign = true }
        }
        .comingNotice($coming)
    }

    private var hint: String {
        switch nda.action {
        case .sign: "Opens the NDA to read and sign."
        case .signIn: "Opens sign-in."
        case .reviewSigned: "Says where to find them on the website."
        case .none: ""
        }
    }
}

/// Their copy of the NDA they signed, once its PDF is made.
private struct SignedNDACopiesView: View {
    let listingID: String
    let nda: ListingSections.NDANotice
    @Environment(SessionModel.self) private var session
    @Environment(\.scenePhase) private var scenePhase
    @State private var copies: SignedNDACopies?
    @State private var opening: String?
    @State private var opened: OpenedFile?
    @State private var problem: String?
    @State private var isOnScreen = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let copies, let documents = copies.state.value, !documents.isEmpty {
                ForEach(documents) { document in row(document, copies: copies) }
            }
            if let problem { ProblemText(problem) }
        }
        .task(id: nda) {
            let model = copies ?? SignedNDACopies(listingID: listingID, client: session.client)
            copies = model
            await model.load()
        }
        // A PDF on its way: look again while the screen is up and the app is in front.
        .task(id: (copies?.isPreparing ?? false) && scenePhase == .active) {
            guard let copies, copies.isPreparing, scenePhase == .active else { return }
            while !Task.isCancelled {
                try? await Task.sleep(for: SignedNDACopies.preparingInterval)
                if Task.isCancelled { return }
                await copies.load()
            }
        }
        .sheet(item: $opened) { FileViewer(file: $0) }
        .onAppear { isOnScreen = true }
        .onDisappear { isOnScreen = false }
    }

    private func row(_ document: SignedDocument, copies: SignedNDACopies) -> some View {
        AdaptiveRow {
            VStack(alignment: .leading, spacing: 2) {
                Text("Your signed copy").font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                Text(SignedNDACopies.detail(document)).font(.peSmall).foregroundStyle(Color.peTextMuted)
            }
            Spacer(minLength: 12)
            if document.status == .ready {
                Button {
                    open(document, copies: copies)
                } label: {
                    if opening == document.id { ProgressView() } else { Text("Open PDF") }
                }
                .buttonStyle(.brand(.outline))
                .fixedSize()
                .frame(minHeight: 44)
                .accessibilityLabel("Open your signed copy of the NDA")
            }
        }
        .padding(12)
        .background(Color.peInset, in: .rect(cornerRadius: 12))
    }

    private func open(_ document: SignedDocument, copies: SignedNDACopies) {
        guard opening == nil else { return }
        opening = document.id
        problem = nil
        Task {
            defer { opening = nil }
            do {
                let url = try await copies.file(document)
                // Gone while it downloaded: nothing will show it, so nothing will remove it either.
                guard isOnScreen else { return ProtectedFile.remove(url) }
                opened = OpenedFile(url: url, title: document.title, share: .thisFile)
            } catch is CancellationError {
            } catch {
                problem = error is APIError ? error.userMessage : "Couldn't open the PDF. Try again."
                announce(problem)
            }
        }
    }
}

// MARK: The sheet

/// The NDA to read, the consent to sign electronically, and the typed name.
struct NDASheet: View {
    @State private var flow: NDAFlow
    let signed: @MainActor () -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var isAskingToDiscard = false
    @FocusState private var isNameFocused: Bool
    @AccessibilityFocusState private var isChangeFocused: Bool

    init(flow: NDAFlow, signed: @escaping @MainActor () -> Void) {
        _flow = State(initialValue: flow)
        self.signed = signed
    }

    var body: some View {
        NavigationStack {
            content
                .navigationTitle("Non-disclosure agreement")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { flow.hasEntries ? (isAskingToDiscard = true) : dismiss() }
                            .confirmationDialog("Leave without signing?", isPresented: $isAskingToDiscard, titleVisibility: .visible) {
                                Button("Discard", role: .destructive) { dismiss() }
                                Button("Keep reading", role: .cancel) {}
                            }
                    }
                }
        }
        .interactiveDismissDisabled(flow.hasEntries || flow.isWorking)
        .task { await flow.load() }
    }

    @ViewBuilder
    private var content: some View {
        switch flow.state {
        case .loading:
            ProgressView("Loading the NDA").frame(maxWidth: .infinity, maxHeight: .infinity)
        case .failed(let message):
            MessageView(title: "Couldn't load the NDA", message: message, systemImage: "exclamationmark.triangle", retry: flow.load)
        case .loaded(let agreement):
            form(agreement)
        }
    }

    private func form(_ agreement: NDAAgreement) -> some View {
        FormScreen {
            if flow.documentChanged {
                Callout(text: NDAFlow.documentChangedText, systemImage: "arrow.triangle.2.circlepath", tone: .orange)
                    .accessibilityFocused($isChangeFocused)
            }
            document(agreement)
            Toggle(isOn: $flow.agreesToTerms) {
                Text("I've read this NDA and agree to its terms. Typing my name is my signature.")
                    .fixedSize(horizontal: false, vertical: true)
            }
            .toggleStyle(.switch)
            .frame(minHeight: 44)
            ConsentBox(signature: flow.signature)
            LabeledField("Type your full name to sign", problem: flow.signature.nameProblem) {
                TextField("", text: Bindable(flow.signature).name)
                    .textContentType(.name)
                    .textInputAutocapitalization(.words)
                    .autocorrectionDisabled()
                    .submitLabel(.done)
                    .focused($isNameFocused)
                    .accessibilityLabel(forField: "Type your full name to sign", problem: flow.signature.nameProblem)
            }
            Text("We'll email you a copy. \(agreement.sellerName) then reviews your profile and decides whether to share the confidential details.")
                .font(.peSmall)
                .foregroundStyle(Color.peTextSecondary)
                .fixedSize(horizontal: false, vertical: true)
            if let notice = flow.notice { NoticeView(text: notice) }
            if let requirements = flow.requirements { RequirementsFailure(requirements: requirements) }
            SubmitButton(title: "Sign NDA", isWorking: flow.isWorking, action: sign)
        }
    }

    @ViewBuilder
    private func document(_ agreement: NDAAgreement) -> some View {
        switch agreement.kind {
        case .custom:
            Text(agreement.text).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            CustomNDADocument(flow: flow, name: agreement.documentName)
        case .builtin, .unknown:
            ScrollingText(text: agreement.text, label: "The NDA", height: 360)
        }
    }

    private func sign() {
        Task {
            if await flow.sign(name: flow.signature.name) {
                signed()
                dismiss()
            } else if flow.documentChanged {
                isChangeFocused = true // the ticks went: say why
            } else if flow.signature.nameProblem != nil {
                isNameFocused = true
                announce(flow.signature.nameProblem)
            } else {
                announce(flow.notice ?? flow.requirements?.message)
            }
        }
    }
}

/// The consent to electronic records and signatures: its wording in a scrolling box, and the tick that agrees to it.
struct ConsentBox: View {
    let signature: SignatureForm

    var body: some View {
        switch signature.consent {
        case .loading:
            ProgressView("Loading the consent").frame(maxWidth: .infinity, alignment: .leading)
        case .failed(let message):
            VStack(alignment: .leading, spacing: 8) {
                NoticeView(text: "Couldn't load the electronic signature consent, so you can't sign yet. \(message)")
                Button("Try again") { Task { await signature.loadConsent() } }
                    .buttonStyle(.brand(.outline))
            }
        case .loaded(let consent):
            VStack(alignment: .leading, spacing: 10) {
                ScrollingText(text: consent.text, label: "Consent to electronic records and signatures", height: 200)
                Toggle(isOn: Bindable(signature).agreesToConsent) {
                    Text("I have read the consent to electronic records and signatures above, and I agree to sign electronically.")
                        .fixedSize(horizontal: false, vertical: true)
                }
                .toggleStyle(.switch)
                .frame(minHeight: 44)
            }
        }
    }
}

/// Long text in a box of its own height, so the form around it stays in reach.
private struct ScrollingText: View {
    let text: String
    let label: String
    let height: CGFloat
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        ScrollView {
            Text(text)
                .font(.peSmall)
                .foregroundStyle(Color.peTextSecondary)
                .frame(maxWidth: .infinity, alignment: .leading)
                .fixedSize(horizontal: false, vertical: true)
                .padding(12)
                .textSelection(.enabled)
        }
        // Taller at the largest sizes, where fewer words fit.
        .frame(height: typeSize.isAccessibilitySize ? height * 1.6 : height)
        .background(Color.peInset, in: .rect(cornerRadius: 10))
        .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorder) }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(label)
    }
}

/// The seller's own NDA, a PDF, read in place once it is the version the agreement names. It can be saved or shared
/// before signing, as on the website.
private struct CustomNDADocument: View {
    let flow: NDAFlow
    let name: String
    @State private var shared: SharedPDF?

    var body: some View {
        switch flow.document {
        case .notNeeded, .loading:
            ProgressView("Loading the NDA").frame(maxWidth: .infinity, minHeight: 120)
        case .failed(let message):
            VStack(alignment: .leading, spacing: 8) {
                NoticeView(text: "Couldn't load the NDA, so it can't be signed yet. \(message)")
                Button("Try again") { Task { await flow.loadDocument() } }.buttonStyle(.brand(.outline))
            }
        case .loaded(let data):
            VStack(alignment: .leading, spacing: 8) {
                PDFDocumentView(data: data)
                    .id(data)
                    .frame(height: 440)
                    .clipShape(.rect(cornerRadius: 10))
                    .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorder) }
                    .accessibilityLabel(fileName)
                Button {
                    if let url = try? ProtectedFile.write(data, named: fileName, mime: "application/pdf") { shared = SharedPDF(url: url) }
                } label: {
                    Label("Save or share the PDF", systemImage: "square.and.arrow.up")
                }
                .buttonStyle(.brand(.outline))
            }
            .sheet(item: $shared) { pdf in
                ShareSheet(item: pdf.url) { _ in
                    ProtectedFile.remove(pdf.url)
                    shared = nil
                }
            }
        }
    }

    private var fileName: String { name.isEmpty ? "NDA.pdf" : name }

    private struct SharedPDF: Identifiable {
        let url: URL
        var id: URL { url }
    }
}
