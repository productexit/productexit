import ProductExitKit
import QuickLook
import SwiftUI

/// Downloads a private file and shows it. The copy on this device is encrypted and goes away when it is closed.
struct DocumentButton: View {
    let title: String
    let filename: String
    let load: @MainActor () async throws -> Data
    @State private var file: URL?
    @State private var isLoading = false
    @State private var error: String?
    @State private var hasLeft = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Button(isLoading ? "Opening…" : title, systemImage: "doc.text") { open() }
                .font(.pe(15, .semibold))
                .frame(minHeight: 44)
                .contentShape(.rect)
            if let error { ErrorText(error) }
        }
        .quickLookPreview($file)
        .onChange(of: file) { old, new in if let old, new == nil { Self.discard(old) } }
        .onAppear { hasLeft = false }
        .onDisappear {
            hasLeft = true
            if let file { Self.discard(file) }
        }
    }

    private func open() {
        guard !isLoading else { return }
        isLoading = true
        error = nil
        Task {
            defer { isLoading = false }
            do {
                let data = try await load()
                if !hasLeft { file = try Self.store(data, as: filename) }
            } catch is CancellationError {
            } catch {
                self.error = error.userMessage
            }
        }
    }

    /// Its own folder, so the name shown is the file's own.
    static func store(_ data: Data, as name: String) throws -> URL {
        let folder = folder.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let safe = (name as NSString).lastPathComponent.trimmingCharacters(in: CharacterSet(charactersIn: "./"))
        var url = folder.appending(path: safe.isEmpty ? "document" : safe)
        // The preview goes by the extension, so make it say what the file is.
        if let type = fileExtension(of: data), url.pathExtension.lowercased() != type { url.appendPathExtension(type) }
        try data.write(to: url, options: .completeFileProtection)
        return url
    }

    private static let folder = FileManager.default.temporaryDirectory.appending(path: "documents")

    /// For anything left behind when the app was closed with a file open. Call at launch and at sign-out.
    static func discardAll() { try? FileManager.default.removeItem(at: folder) }

    private static func fileExtension(of data: Data) -> String? {
        if data.starts(with: Array("%PDF-".utf8)) { return "pdf" }
        if data.starts(with: [0x89, 0x50, 0x4E, 0x47]) { return "png" }
        if data.starts(with: [0xFF, 0xD8, 0xFF]) { return "jpeg" }
        return nil
    }

    static func discard(_ file: URL) { try? FileManager.default.removeItem(at: file.deletingLastPathComponent()) }
}
