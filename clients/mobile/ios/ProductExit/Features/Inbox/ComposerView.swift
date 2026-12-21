import AVFoundation
import MarketplaceCore
import PhotosUI
import ProductExitKit
import SwiftUI
import UniformTypeIdentifiers

/// The text with a formatting bar, its files, and Send. Nothing in it is lost when sending fails: the reason shows here.
struct ComposerView: View {
    @Bindable var composer: Composer
    let label: String
    let placeholder: String
    let submitTitle: String
    let send: () -> Void

    @State private var selection: TextSelection?
    @State private var isChoosing = false
    @State private var isInPhotos = false
    @State private var isInFiles = false
    @State private var isTaking = false
    @State private var isCameraRefused = false
    @State private var isReading = false
    @State private var photos: [PhotosPickerItem] = []
    @State private var photoCount = 0
    @FocusState private var isEditing: Bool
    @Environment(\.openURL) private var openURL

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            VStack(spacing: 0) {
                FormattingBar(apply: format)
                Hairline()
                editor
            }
            .background(Color.peSurface, in: .rect(cornerRadius: 12))
            .overlay {
                RoundedRectangle(cornerRadius: 12)
                    .strokeBorder(composer.bodyProblem == nil ? Color.peBorderStrong : Color.peDanger, lineWidth: isEditing ? 2 : 1)
            }
            if let problem = composer.bodyProblem {
                ProblemText(problem)
            } else if let remaining = composer.remaining {
                Text("\(remaining) characters left").font(.peCaption).foregroundStyle(Color.peTextMuted)
            }
            if !composer.files.isEmpty { chosenFiles }
            if let problem = composer.fileProblem { ProblemText(problem) }
            if let problem = composer.sendProblem { NoticeView(text: problem) }
            actions
        }
        .confirmationDialog("Attach", isPresented: $isChoosing) {
            if UIImagePickerController.isSourceTypeAvailable(.camera) { Button("Take a photo", action: openCamera) }
            Button("Choose from your photos") { isInPhotos = true }
            Button("Choose a file") { isInFiles = true }
        }
        .photosPicker(
            isPresented: $isInPhotos, selection: $photos, maxSelectionCount: max(1, Composer.maxFiles - composer.files.count),
            matching: .images
        )
        .onChange(of: photos) {
            let chosen = photos
            guard !chosen.isEmpty else { return }
            photos = []
            Task { await addPhotos(chosen) }
        }
        .fileImporter(isPresented: $isInFiles, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
            guard case .success(let files) = result else {
                return composer.couldNotAdd("That file couldn't be opened. Try another one.")
            }
            Task {
                isReading = true
                await composer.add(filesAt: files)
                isReading = false
            }
        }
        .fullScreenCover(isPresented: $isTaking) {
            MessageCamera { data in
                isTaking = false
                guard let data else { return }
                Task { await addPhotos(data: [data]) }
            }
            .ignoresSafeArea()
        }
        .alert("The camera is turned off for Product Exit", isPresented: $isCameraRefused) {
            Button("Open Settings") { openURL(URL(string: UIApplication.openSettingsURLString)!) }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("Turn it on in Settings, or choose a photo you already have.")
        }
    }

    private var editor: some View {
        TextEditor(text: $composer.body, selection: $selection)
            .focused($isEditing)
            .font(.peBody)
            .scrollContentBackground(.hidden)
            .frame(minHeight: 88, maxHeight: 220)
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .disabled(composer.isSending)
            .overlay(alignment: .topLeading) {
                if composer.body.isEmpty {
                    Text(placeholder)
                        .font(.peBody)
                        .foregroundStyle(Color.peTextMuted)
                        .padding(.horizontal, 13)
                        .padding(.vertical, 12)
                        .allowsHitTesting(false)
                        .accessibilityHidden(true)
                }
            }
            .accessibilityLabel(forField: label, problem: composer.bodyProblem)
    }

    private var chosenFiles: some View {
        VStack(alignment: .leading, spacing: 6) {
            ForEach(composer.files) { file in
                HStack(spacing: 8) {
                    Image(systemName: file.isImage ? "photo" : "doc").foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
                    Text(file.name).font(.pe(15, .medium)).lineLimit(1).truncationMode(.middle)
                    Text(file.size).font(.peCaption).foregroundStyle(Color.peTextMuted)
                    Spacer(minLength: 0)
                    Button { composer.remove(file) } label: {
                        Image(systemName: "xmark.circle.fill").frame(minWidth: 44, minHeight: 44).contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(Color.peTextMuted)
                    .accessibilityLabel("Remove \(file.name)")
                }
                .padding(.leading, 10)
                .background(Color.peInset, in: .rect(cornerRadius: 10))
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Attachments")
    }

    private var actions: some View {
        HStack {
            Button { if !composer.isSending { isChoosing = true } } label: {
                Label("Attach", systemImage: "paperclip")
                    .font(.pe(15, .semibold))
                    .opacity(isReading ? 0 : 1)
                    .overlay { if isReading { ProgressView() } }
                    .frame(minHeight: 44)
                    .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .foregroundStyle(Color.brand)
            .accessibilityHint("Up to 5 files of 10 MB each")
            Spacer()
            // Never disabled, which would drop VoiceOver's focus: the composer ignores a tap it can't send.
            SubmitButton(title: submitTitle, isWorking: composer.isSending) {
                isEditing = false
                send()
            }
            .fixedSize()
            .opacity(composer.canSend || composer.isSending ? 1 : 0.5)
            .accessibilityHint(composer.canSend || composer.isSending ? "" : "Write a message or attach a file first")
        }
    }

    private func format(_ format: MarkdownFormat) {
        let range: Range<String.Index>
        if case .selection(let selected) = selection?.indices, selected.upperBound <= composer.body.endIndex {
            range = selected
        } else {
            range = composer.body.endIndex..<composer.body.endIndex
        }
        selection = TextSelection(range: composer.format(format, selection: range))
        isEditing = true
    }

    private func openCamera() {
        Task {
            if await AVCaptureDevice.requestAccess(for: .video) { isTaking = true } else { isCameraRefused = true }
        }
    }

    private func addPhotos(_ items: [PhotosPickerItem]) async {
        isReading = true
        var data: [Data] = []
        for item in items {
            if let photo = try? await item.loadTransferable(type: Data.self) { data.append(photo) } else {
                composer.couldNotAdd("A photo couldn't be loaded. If it's in iCloud, check your connection and try again.")
            }
        }
        isReading = false
        await addPhotos(data: data)
    }

    /// Turned into JPEGs away from the main thread: a photo can be large.
    private func addPhotos(data: [Data]) async {
        isReading = true
        defer { isReading = false }
        let first = photoCount + 1
        photoCount += data.count
        let files = await Task.detached {
            data.enumerated().map { ComposerFile.photo($1, number: first + $0) }
        }.value
        composer.add(files.compactMap { $0 })
        if files.contains(where: { $0 == nil }) { composer.couldNotAdd("That isn't a photo this app can open. Choose another one.") }
    }
}

/// The buttons that put markdown around the selection.
private struct FormattingBar: View {
    let apply: (MarkdownFormat) -> Void

    var body: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 0) {
                ForEach(MarkdownFormat.allCases) { format in
                    Button { apply(format) } label: {
                        Image(systemName: format.systemImage).frame(minWidth: 44, minHeight: 44).contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(Color.peTextSecondary)
                    .accessibilityLabel(format.name)
                    .help(format.name)
                }
            }
            .padding(.horizontal, 4)
        }
        .scrollIndicators(.hidden)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Formatting")
    }
}

/// The system's camera, facing away.
private struct MessageCamera: UIViewControllerRepresentable {
    /// With nil when they cancel.
    let onFinish: (Data?) -> Void

    func makeUIViewController(context: Context) -> UIImagePickerController {
        let camera = UIImagePickerController()
        camera.sourceType = .camera
        camera.delegate = context.coordinator
        return camera
    }

    func updateUIViewController(_ camera: UIImagePickerController, context: Context) {}

    func makeCoordinator() -> Coordinator { Coordinator(onFinish: onFinish) }

    final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
        private let onFinish: (Data?) -> Void

        init(onFinish: @escaping (Data?) -> Void) { self.onFinish = onFinish }

        func imagePickerController(_ picker: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
            onFinish((info[.originalImage] as? UIImage)?.jpegData(compressionQuality: 0.95))
        }

        func imagePickerControllerDidCancel(_ picker: UIImagePickerController) { onFinish(nil) }
    }
}
