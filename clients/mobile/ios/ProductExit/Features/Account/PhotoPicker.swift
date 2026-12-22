import AVFoundation
import MarketplaceCore
import PhotosUI
import ProductExitKit
import SwiftUI
import UniformTypeIdentifiers

struct PhotoFailure: Error {
    let message: String

    static let unreadable = PhotoFailure(message: ProfilePhotoForm.unreadable)
    static let unloaded = PhotoFailure(message: "That photo couldn't be loaded. If it's in iCloud, check your connection and try again.")
}

extension View {
    /// Asks where the photo is: the library, the camera or a file. The library needs no permission, as iOS's own picker
    /// hands over only the photo they choose.
    func choosesPhoto(
        isPresented: Binding<Bool>, isOpening: Binding<Bool>, onChoose: @escaping (Result<ChosenPhoto, PhotoFailure>) -> Void
    ) -> some View {
        modifier(PhotoPicker(isPresented: isPresented, isOpening: isOpening, onChoose: onChoose))
    }
}

private struct PhotoPicker: ViewModifier {
    @Binding var isPresented: Bool
    @Binding var isOpening: Bool
    let onChoose: (Result<ChosenPhoto, PhotoFailure>) -> Void

    @State private var isInLibrary = false
    @State private var isInFiles = false
    @State private var isTaking = false
    @State private var isCameraRefused = false
    @State private var item: PhotosPickerItem?
    @State private var taken: Data?
    @Environment(\.openURL) private var openURL

    func body(content: Content) -> some View {
        content
            .confirmationDialog("Profile photo", isPresented: $isPresented) {
                if UIImagePickerController.isSourceTypeAvailable(.camera) {
                    Button("Take a photo", action: openCamera)
                }
                Button("Choose from your photos") { isInLibrary = true }
                Button("Choose a file") { isInFiles = true }
            }
            .photosPicker(isPresented: $isInLibrary, selection: $item, matching: .images)
            .onChange(of: item) {
                guard let item else { return }
                self.item = nil // so that the same one can be chosen again
                open {
                    guard let data = try? await item.loadTransferable(type: Data.self) else { throw PhotoFailure.unloaded }
                    return ChosenPhoto(data: data)
                }
            }
            .fileImporter(isPresented: $isInFiles, allowedContentTypes: [.image]) { result in
                guard case .success(let file) = result else { return onChoose(.failure(.unloaded)) }
                open {
                    let isScoped = file.startAccessingSecurityScopedResource()
                    defer { if isScoped { file.stopAccessingSecurityScopedResource() } }
                    return ChosenPhoto(file: file)
                }
            }
            .fullScreenCover(isPresented: $isTaking, onDismiss: openTaken) {
                Camera { data in
                    taken = data
                    isTaking = false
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

    private func openCamera() {
        Task {
            // Asks the first time, with the reason in Info.plist.
            if await AVCaptureDevice.requestAccess(for: .video) { isTaking = true } else { isCameraRefused = true }
        }
    }

    private func openTaken() {
        guard let taken else { return }
        self.taken = nil
        open { ChosenPhoto(data: taken) }
    }

    /// Reads it away from the main thread: a photo can be large.
    private func open(_ read: @escaping @Sendable () async throws -> ChosenPhoto?) {
        isOpening = true
        Task {
            let result: Result<ChosenPhoto, PhotoFailure>
            do {
                let photo = try await Task.detached(operation: read).value
                result = photo.map { .success($0) } ?? .failure(.unreadable)
            } catch {
                result = .failure(error as? PhotoFailure ?? .unloaded)
            }
            isOpening = false
            onChoose(result)
        }
    }
}

/// The system's camera.
struct Camera: UIViewControllerRepresentable {
    /// The selfie camera, for a profile photo. The other is for a document.
    var front = true
    /// With nil when they cancel.
    let onFinish: (Data?) -> Void

    func makeUIViewController(context: Context) -> UIImagePickerController {
        let camera = UIImagePickerController()
        camera.sourceType = .camera
        if front, UIImagePickerController.isCameraDeviceAvailable(.front) { camera.cameraDevice = .front }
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

/// Chooses the square to keep, by dragging and pinching or with the slider.
struct CropPhotoView: View {
    private let saved: () -> Void
    @State private var form: ProfilePhotoForm
    /// Where a drag or a pinch began.
    @State private var start: PhotoCrop?
    @Environment(\.dismiss) private var dismiss

    init(session: SessionModel, photo: ChosenPhoto, saved: @escaping () -> Void) {
        self.saved = saved
        _form = State(initialValue: ProfilePhotoForm(session: session, photo: photo))
    }

    var body: some View {
        FormScreen {
            PageTitle("Adjust your photo", subtitle: "Drag to move it, and pinch to zoom.")
            GeometryReader { frame in picture(side: frame.size.width) }
                .aspectRatio(1, contentMode: .fit)
                .frame(maxWidth: 400)
                .frame(maxWidth: .infinity)
            Slider(value: zoom, in: PhotoCrop.zooms) {
                Text("Zoom")
            } minimumValueLabel: {
                Image(systemName: "minus.magnifyingglass").accessibilityHidden(true)
            } maximumValueLabel: {
                Image(systemName: "plus.magnifyingglass").accessibilityHidden(true)
            }
            .frame(minHeight: 44)
            VStack(spacing: 12) {
                if let notice = form.notice { NoticeView(text: notice) }
                SubmitButton(title: "Use this photo", isWorking: form.isWorking) {
                    Task {
                        if await form.save() {
                            dismiss()
                            saved()
                        } else {
                            announce(form.notice)
                        }
                    }
                }
            }
        }
        .asksBeforeLeaving(true)
    }

    private var zoom: Binding<Double> {
        Binding(get: { form.crop.zoom }, set: { value in
            var crop = form.crop
            crop.zoom = value
            form.adjust(crop)
        })
    }

    private func picture(side: CGFloat) -> some View {
        Image(decorative: form.photo.image, scale: 1)
            .resizable()
            .scaledToFill()
            .frame(width: side, height: side)
            .scaleEffect(form.crop.zoom)
            .offset(x: form.crop.x * side, y: form.crop.y * side)
            .frame(width: side, height: side)
            .background(.white)
            .overlay { // how it will look, as photos are shown round
                Rectangle().fill(.black.opacity(0.5))
                    .overlay { Circle().blendMode(.destinationOut) }
                    .compositingGroup()
            }
            .clipShape(.rect(cornerRadius: 16))
            .contentShape(.rect)
            .highPriorityGesture(
                DragGesture(minimumDistance: 1)
                    .onChanged { drag in
                        let from = start ?? form.crop
                        start = from
                        var crop = form.crop
                        crop.x = from.x + drag.translation.width / side
                        crop.y = from.y + drag.translation.height / side
                        form.adjust(crop)
                    }
                    .onEnded { _ in start = nil }
                    .simultaneously(with: MagnifyGesture()
                        .onChanged { pinch in
                            let from = start ?? form.crop
                            start = from
                            var crop = form.crop
                            crop.zoom = from.zoom * pinch.magnification
                            form.adjust(crop)
                        }
                        .onEnded { _ in start = nil }
                    )
            )
            .accessibilityElement()
            .accessibilityAddTraits(.isImage)
            .accessibilityLabel("Your photo")
            .accessibilityHint("Use actions to move it")
            .accessibilityAction(named: "Show more of the left") { move(x: 0.1) }
            .accessibilityAction(named: "Show more of the right") { move(x: -0.1) }
            .accessibilityAction(named: "Show more of the top") { move(y: 0.1) }
            .accessibilityAction(named: "Show more of the bottom") { move(y: -0.1) }
    }

    private func move(x: Double = 0, y: Double = 0) {
        var crop = form.crop
        crop.x += x
        crop.y += y
        form.adjust(crop)
    }
}
