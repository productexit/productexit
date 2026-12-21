import AVFoundation
import MarketplaceCore
import PhotosUI
import ProductExitKit
import SwiftUI
import UniformTypeIdentifiers

/// A bank or brokerage statement for an admin to review. Sellers then see the tier, never the amount.
struct ProofOfFundsView: View {
    @State private var form: ProofOfFundsForm
    @State private var isChoosing = false
    @State private var isInLibrary = false
    @State private var isInFiles = false
    @State private var isTaking = false
    @State private var isCameraRefused = false
    @State private var item: PhotosPickerItem?
    @State private var taken: Data?
    @AccessibilityFocusState private var isStatusFocused: Bool
    @Environment(\.openURL) private var openURL
    private let isSheet: Bool

    /// - Parameter isSheet: the first screen of a sheet, which then has a Done button that asks before a chosen
    ///   statement is lost. Otherwise it is pushed, and going back asks.
    init(session: SessionModel, proof: ProofState? = nil, isSheet: Bool = false) {
        _form = State(initialValue: ProofOfFundsForm(session: session, proof: proof))
        self.isSheet = isSheet
    }

    var body: some View {
        FormScreen {
            PageTitle(
                "Proof of funds",
                subtitle: "Upload a bank or brokerage statement. An admin sets a tier from it. Sellers see the tier, never the amount."
            )
            status.accessibilityFocused($isStatusFocused)
            Text("A verified tier lasts 90 days, and the statement is deleted 30 days after review.")
                .font(.peSmall)
                .foregroundStyle(Color.peTextSecondary)
            VStack(alignment: .leading, spacing: 12) {
                if let file = form.file { chosen(file) }
                if form.isOpening { ProgressView("Opening the file").font(.peSmall) }
                if let notice = form.notice { NoticeView(text: notice) }
                if form.isUploaded { SuccessLabel("Statement sent. You'll get an email when it has been reviewed.") }
                if form.file == nil {
                    Button("Choose a statement") { isChoosing = true }
                        .buttonStyle(.brand(form.isUploaded ? .outline : .primary))
                } else {
                    SubmitButton(title: "Upload statement", isWorking: form.isWorking, action: upload)
                    Button("Choose another") { isChoosing = true }.buttonStyle(.brand(.outline))
                }
                Text("A PDF or a picture, up to 10 MB. A photo is sent without where it was taken.")
                    .font(.peSmall)
                    .foregroundStyle(Color.peTextSecondary)
            }
        }
        .navigationTitle("Proof of funds")
        .refreshable { await form.load() }
        .task { await form.load() }
        .modifier(Closing(form: form, isSheet: isSheet))
        .confirmationDialog("Your statement", isPresented: $isChoosing) {
            if UIImagePickerController.isSourceTypeAvailable(.camera) { Button("Take a photo", action: openCamera) }
            Button("Choose from your photos") { isInLibrary = true }
            Button("Choose a file") { isInFiles = true }
        }
        .photosPicker(isPresented: $isInLibrary, selection: $item, matching: .images)
        .onChange(of: item) {
            guard let item else { return }
            self.item = nil // so that the same one can be chosen again
            Task {
                if let data = try? await item.loadTransferable(type: Data.self) {
                    await form.choose(data: data, name: "statement")
                } else {
                    form.couldNotOpen()
                }
                opened()
            }
        }
        .fileImporter(isPresented: $isInFiles, allowedContentTypes: [.pdf, .image]) { result in
            Task {
                if case .success(let file) = result { await form.choose(file: file) } else { form.couldNotOpen() }
                opened()
            }
        }
        .fullScreenCover(isPresented: $isTaking, onDismiss: openTaken) {
            Camera(front: false) { data in
                taken = data
                isTaking = false
            }
            .ignoresSafeArea()
        }
        .alert("The camera is turned off for Product Exit", isPresented: $isCameraRefused) {
            Button("Open Settings") { openURL(URL(string: UIApplication.openSettingsURLString)!) }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("Turn it on in Settings, or choose a statement you already have.")
        }
    }

    @ViewBuilder
    private var status: some View {
        if let proof = form.proof {
            let summary = proof.summary
            Label {
                Text(summary.text).fixedSize(horizontal: false, vertical: true)
            } icon: {
                Image(systemName: icon(summary.tone)).accessibilityHidden(true)
            }
            .foregroundStyle(summary.tone == .good ? Color.peSuccess : summary.tone == .problem ? Color.peDanger : Color.peInk)
            .padding(16)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.pePage, in: .rect(cornerRadius: 12))
            .accessibilityElement(children: .combine)
        } else if let error = form.loadError {
            MessageCard(title: "Couldn't load where it stands", message: error, systemImage: "exclamationmark.triangle") {
                await form.load()
            }
        } else {
            ProgressView("Loading").frame(maxWidth: .infinity)
        }
    }

    private func icon(_ tone: ProofState.Summary.Tone) -> String {
        switch tone {
        case .good: "checkmark.seal.fill"
        case .waiting: "hourglass"
        case .problem: "exclamationmark.triangle"
        case .plain: "banknote"
        }
    }

    private func chosen(_ file: StatementFile) -> some View {
        HStack(spacing: 12) {
            Image(systemName: file.contentType == "application/pdf" ? "doc.text" : "photo")
                .foregroundStyle(Color.brand)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(file.name).foregroundStyle(Color.peInk).lineLimit(2).truncationMode(.middle)
                Text(file.size).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.pePage, in: .rect(cornerRadius: 12))
        .accessibilityElement(children: .combine)
        .accessibilityLabel("Chosen: \(file.name), \(file.size)")
    }

    private func opened() {
        announce(form.notice ?? form.file.map { "Chosen: \($0.name), \($0.size)" })
    }

    private func upload() {
        Task {
            if await form.upload() {
                // The button has gone: VoiceOver goes to where it stands now.
                announce("Statement sent.")
                isStatusFocused = true
            } else {
                announce(form.notice)
            }
        }
    }

    private func openCamera() {
        Task {
            if await AVCaptureDevice.requestAccess(for: .video) { isTaking = true } else { isCameraRefused = true }
        }
    }

    private func openTaken() {
        guard let taken else { return }
        self.taken = nil
        Task {
            await form.choose(data: taken, name: "statement.jpg")
            opened()
        }
    }
}

/// Pushed, going back asks before a chosen statement is lost. As a sheet, Done does, and is gone while it uploads.
private struct Closing: ViewModifier {
    let form: ProofOfFundsForm
    let isSheet: Bool
    @State private var isAsking = false
    @Environment(\.dismiss) private var dismiss

    func body(content: Content) -> some View {
        if isSheet {
            content
                .interactiveDismissDisabled(form.closing != .close)
                .toolbar {
                    if form.closing != .wait {
                        ToolbarItem(placement: .confirmationAction) {
                            Button("Done") { if form.closing == .ask { isAsking = true } else { dismiss() } }
                                .confirmationDialog("Leave without uploading?", isPresented: $isAsking, titleVisibility: .visible) {
                                    Button("Discard the statement", role: .destructive) { dismiss() }
                                    Button("Keep it", role: .cancel) {}
                                }
                        }
                    }
                }
        } else {
            content
                .asksBeforeLeaving(form.closing == .ask)
                .staysWhile(form.closing == .wait)
        }
    }
}
