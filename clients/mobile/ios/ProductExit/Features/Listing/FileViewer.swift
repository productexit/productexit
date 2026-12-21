import MarketplaceCore
import PDFKit
import ProductExitKit
import QuickLook
import SwiftUI

/// A file to read: a protected temporary file, removed when the viewer closes.
struct OpenedFile: Identifiable {
    var id: URL { url }
    let url: URL
    let title: String
    let share: Share
    /// Said above the file, such as that it can only be viewed.
    var note: String?

    enum Share {
        /// It can only be viewed: no Share button at all.
        case none
        /// Their own copy: the file on screen is what they share.
        case thisFile
        /// The server counts sharing as a download, so a copy is fetched for it (and can be refused).
        case download(@MainActor () async throws -> URL)
    }
}

/// QuickLook, inside a sheet of ours. QuickLook's own share button lives on its navigation bar, which isn't shown
/// here, so the only way to share is the button this sheet adds when the file allows it.
struct FileViewer: View {
    let file: OpenedFile
    @Environment(\.dismiss) private var dismiss
    @State private var shared: SharedCopy?
    @State private var isFetching = false
    @State private var problem: String?

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                if let note = file.note {
                    Label(note, systemImage: "eye")
                        .font(.peSmall)
                        .foregroundStyle(Color.peInk)
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color.yellow.opacity(0.16))
                }
                if let problem {
                    NoticeView(text: problem).padding(12)
                }
                QuickLookPreview(url: file.url)
                    .ignoresSafeArea(edges: .bottom)
                    .accessibilityLabel(file.title)
            }
            .navigationTitle(file.title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
                ToolbarItem(placement: .primaryAction) { shareButton }
            }
        }
        .onDisappear { ProtectedFile.remove(file.url) }
        .sheet(item: $shared) { copy in
            ShareSheet(item: copy.url) { _ in
                ProtectedFile.remove(copy.url)
                shared = nil
            }
        }
    }

    @ViewBuilder
    private var shareButton: some View {
        switch file.share {
        case .none:
            EmptyView()
        case .thisFile:
            ShareLink(item: file.url) { Label("Share", systemImage: "square.and.arrow.up") }
        case .download(let fetch):
            Button {
                guard !isFetching else { return }
                isFetching = true
                problem = nil
                Task {
                    defer { isFetching = false }
                    do {
                        shared = SharedCopy(url: try await fetch())
                    } catch is CancellationError {
                    } catch {
                        problem = DataRoom.fileError(error)
                        announce(problem)
                    }
                }
            } label: {
                if isFetching {
                    ProgressView().accessibilityLabel("Preparing to share")
                } else {
                    Label("Share", systemImage: "square.and.arrow.up")
                }
            }
        }
    }
}

/// A copy fetched to share, for `.sheet(item:)`.
private struct SharedCopy: Identifiable {
    let url: URL
    var id: URL { url }
}

/// QuickLook's preview of one file, without its navigation bar, toolbar or markup.
private struct QuickLookPreview: UIViewControllerRepresentable {
    let url: URL

    func makeCoordinator() -> Coordinator { Coordinator(url: url) }

    func makeUIViewController(context: Context) -> QLPreviewController {
        let preview = QLPreviewController()
        preview.dataSource = context.coordinator
        preview.delegate = context.coordinator
        return preview
    }

    func updateUIViewController(_ preview: QLPreviewController, context: Context) {
        if context.coordinator.url != url {
            context.coordinator.url = url
            preview.reloadData()
        }
    }

    final class Coordinator: NSObject, QLPreviewControllerDataSource, @preconcurrency QLPreviewControllerDelegate {
        var url: URL

        init(url: URL) { self.url = url }

        func numberOfPreviewItems(in controller: QLPreviewController) -> Int { 1 }

        func previewController(_ controller: QLPreviewController, previewItemAt index: Int) -> any QLPreviewItem {
            url as NSURL
        }

        /// Marking up would save a copy.
        func previewController(_ controller: QLPreviewController, editingModeFor previewItem: any QLPreviewItem) -> QLPreviewItemEditingMode {
            .disabled
        }
    }
}

/// A PDF from memory, such as a seller's own NDA, read in place.
struct PDFDocumentView: UIViewRepresentable {
    let data: Data

    func makeUIView(context: Context) -> PDFView {
        let view = PDFView()
        view.autoScales = true
        view.displayMode = .singlePageContinuous
        view.document = PDFDocument(data: data)
        return view
    }

    /// Give it a new `.id` for another document.
    func updateUIView(_ view: PDFView, context: Context) {}
}
