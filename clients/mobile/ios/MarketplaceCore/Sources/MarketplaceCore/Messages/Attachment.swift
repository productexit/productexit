import Foundation
import ImageIO
import ProductExitKit
import UniformTypeIdentifiers

/// A file sent with a message. The server decides its type from the bytes, not from its name.
public struct MessageAttachment: Decodable, Hashable, Identifiable, Sendable {
    public let id: String
    public let filename: String
    public let contentType: String
    public let sizeBytes: Int64
    /// An image or a PDF, safe to show.
    public let previewable: Bool

    /// What tapping it does.
    public enum Opening: Sendable { case preview, download }

    /// Images and PDFs open in Quick Look; anything else is saved to Files, as the website downloads it.
    public var opening: Opening { previewable && (isImage || contentType == "application/pdf") ? .preview : .download }

    /// Shown as a picture in the message.
    public var isImage: Bool { previewable && contentType.hasPrefix("image/") }

    /// "Preview report.pdf, 1.2 MB".
    public var accessibilityLabel: String {
        "\(opening == .preview ? "Preview" : "Save") \(filename), \(Self.size(sizeBytes))"
    }

    public static func size(_ bytes: Int64) -> String { ByteCountFormatter.string(fromByteCount: bytes, countStyle: .file) }
}

/// An attachment's bytes in a file of its own, for Quick Look or for moving to Files. Only this app can read it while the
/// phone is locked, and `remove` deletes it; whatever is left over goes with `removeAll` at the next thread.
public struct AttachmentFile: Hashable, Identifiable, Sendable {
    public let url: URL
    public var id: URL { url }

    /// Where every one is kept: inside the app's own temporary folder.
    nonisolated static var folder: URL { FileManager.default.temporaryDirectory.appending(path: "attachments", directoryHint: .isDirectory) }

    /// Writes `data` under the attachment's name, in a folder of its own so that two files with one name don't meet.
    public static func write(_ data: Data, for attachment: MessageAttachment) throws -> AttachmentFile {
        let folder = Self.folder.appending(path: UUID().uuidString, directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let url = folder.appending(path: safeName(
            attachment.filename, contentType: attachment.contentType, isPreview: attachment.opening == .preview
        ))
        try data.write(to: url, options: [.completeFileProtection, .withoutOverwriting])
        return AttachmentFile(url: url)
    }

    /// Deletes it and its folder. Nothing happens when it has already gone, such as after it was moved to Files.
    public func remove() { try? FileManager.default.removeItem(at: url.deletingLastPathComponent()) }

    /// Every one, for a fresh start.
    public static func removeAll() { try? FileManager.default.removeItem(at: folder) }

    /// A name that stays inside its folder. A file to save keeps the sender's name: the server's type comes from the bytes,
    /// which can't tell a spreadsheet from a zip, so an extension is added only when there is none. A preview gets the
    /// extension its type needs, since Quick Look goes by it.
    static func safeName(_ filename: String, contentType: String, isPreview: Bool) -> String {
        var name = String(String.UnicodeScalarView(filename.unicodeScalars.filter {
            $0 != "/" && $0 != "\\" && $0 != ":" && $0.properties.generalCategory != .control
        }))
        name = name.trimmingCharacters(in: .whitespaces)
        while name.hasPrefix(".") { name.removeFirst() }
        if name.isEmpty { name = "file" }
        if name.count > 120 { name = String(name.suffix(120)) }
        let mime = contentType.split(separator: ";").first.map { $0.trimmingCharacters(in: .whitespaces) } ?? contentType
        let current = (name as NSString).pathExtension
        if let wanted = UTType(mimeType: mime), let ext = wanted.preferredFilenameExtension {
            let fits = UTType(filenameExtension: current)?.conforms(to: wanted) == true
            if current.isEmpty || (isPreview && !fits) { name += ".\(ext)" }
        }
        return name
    }
}

/// A file chosen to send, read into memory.
public struct ComposerFile: Identifiable, Hashable, Sendable {
    public let id = UUID()
    public let name: String
    public let contentType: String
    public let data: Data

    public var size: String { MessageAttachment.size(Int64(data.count)) }
    public var isImage: Bool { contentType.hasPrefix("image/") }

    public init(name: String, contentType: String, data: Data) {
        self.name = name
        self.contentType = contentType
        self.data = data
    }

    public static func == (one: Self, other: Self) -> Bool { one.id == other.id }
    public func hash(into hasher: inout Hasher) { hasher.combine(id) }

    var upload: UploadFile { UploadFile(name: name, contentType: contentType, data: data) }

    /// The type a file's name says, for the form. The server checks the bytes anyway.
    static func contentType(of name: String) -> String {
        UTType(filenameExtension: (name as NSString).pathExtension)?.preferredMIMEType ?? "application/octet-stream"
    }

    /// A photo from the library or the camera, as a JPEG with nothing but the picture in it: where and when it was taken
    /// stays on the phone, and the server can show it, which it can't with HEIC. Nil when it isn't a picture.
    /// - Parameter number: which photo of this message, for its name.
    public static func photo(_ data: Data, number: Int) -> ComposerFile? {
        let options = [
            kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: 4096,
        ] as CFDictionary
        guard let source = CGImageSourceCreateWithData(data as CFData, nil),
              let image = CGImageSourceCreateThumbnailAtIndex(source, 0, options) else { return nil }
        let jpeg = NSMutableData()
        guard let destination = CGImageDestinationCreateWithData(jpeg, UTType.jpeg.identifier as CFString, 1, nil) else { return nil }
        CGImageDestinationAddImage(destination, image, [kCGImageDestinationLossyCompressionQuality: 0.85] as CFDictionary)
        guard CGImageDestinationFinalize(destination) else { return nil }
        return ComposerFile(name: "Photo \(number).jpg", contentType: "image/jpeg", data: jpeg as Data)
    }
}
