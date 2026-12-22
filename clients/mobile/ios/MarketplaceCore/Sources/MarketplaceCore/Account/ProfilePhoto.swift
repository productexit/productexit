import CoreGraphics
import Foundation
import ImageIO
import Observation
import ProductExitKit
import UniformTypeIdentifiers

/// Which square of a photo to keep.
public struct PhotoCrop: Equatable, Sendable {
    public static let zooms = 1.0...4.0

    /// 1 shows the whole of the photo's shorter side.
    public var zoom = 1.0
    /// How far the photo is moved, in widths of the square.
    public var x = 0.0, y = 0.0

    public init() {}

    /// Kept so that the photo fills the square.
    public func clamped(width: Double, height: Double) -> PhotoCrop {
        var crop = self
        crop.zoom = min(max(zoom, Self.zooms.lowerBound), Self.zooms.upperBound)
        let shorter = min(width, height)
        let maxX = max(0, (width / shorter * crop.zoom - 1) / 2), maxY = max(0, (height / shorter * crop.zoom - 1) / 2)
        crop.x = min(max(x, -maxX), maxX)
        crop.y = min(max(y, -maxY), maxY)
        return crop
    }

    /// The square, in the photo's pixels from its top left.
    func square(width: Double, height: Double) -> CGRect {
        let crop = clamped(width: width, height: height)
        let side = min(width, height) / crop.zoom
        return CGRect(x: (width - side) / 2 - crop.x * side, y: (height - side) / 2 - crop.y * side, width: side, height: side)
    }
}

/// A photo to crop, the right way up and no larger than a profile photo needs.
public struct ChosenPhoto: Identifiable, Hashable, Sendable {
    public let id = UUID()
    public let image: CGImage

    public static func == (one: Self, other: Self) -> Bool { one.id == other.id }
    public func hash(into hasher: inout Hasher) { hasher.combine(id) }

    /// Anything the device can read. Nil for anything else.
    public init?(data: Data) { self.init(CGImageSourceCreateWithData(data as CFData, nil)) }
    public init?(file: URL) { self.init(CGImageSourceCreateWithURL(file as CFURL, nil)) }

    private init?(_ source: CGImageSource?) {
        // Never the full size, which may be more than the memory there is.
        let options = [
            kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: 3000,
        ] as CFDictionary
        guard let source, let image = CGImageSourceCreateThumbnailAtIndex(source, 0, options) else { return nil }
        self.image = image
    }

    /// The square as a JPEG with nothing in it but the picture: where and when it was taken stays on the phone.
    func jpeg(_ crop: PhotoCrop, side: Int = 1024, maxBytes: Int = ProfilePhotoForm.maxBytes) -> Data? {
        let square = crop.square(width: Double(image.width), height: Double(image.height))
        let side = min(side, max(1, Int(square.width)))
        guard let context = CGContext(
            data: nil, width: side, height: side, bitsPerComponent: 8, bytesPerRow: 0, space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue
        ) else { return nil }
        context.setFillColor(CGColor(red: 1, green: 1, blue: 1, alpha: 1)) // behind a transparent picture
        context.fill(CGRect(x: 0, y: 0, width: side, height: side))
        context.interpolationQuality = .high
        let scale = Double(side) / square.width
        let height = Double(image.height) * scale
        // Core Graphics counts from the bottom.
        context.draw(image, in: CGRect(
            x: -square.minX * scale, y: Double(side) - height + square.minY * scale, width: Double(image.width) * scale, height: height
        ))
        guard let drawn = context.makeImage() else { return nil }
        for quality in [0.9, 0.75, 0.6, 0.4, 0.2] {
            let data = NSMutableData()
            guard let destination = CGImageDestinationCreateWithData(data, UTType.jpeg.identifier as CFString, 1, nil) else { return nil }
            CGImageDestinationAddImage(destination, drawn, [kCGImageDestinationLossyCompressionQuality: quality] as CFDictionary)
            guard CGImageDestinationFinalize(destination) else { return nil }
            if data.length < maxBytes { return data as Data }
        }
        return nil
    }
}

/// Crops a photo and makes it the person's own.
@MainActor
@Observable
public final class ProfilePhotoForm {
    /// The server takes 2 MB, with what a form adds around the file.
    nonisolated static let maxBytes = 2 * 1024 * 1024 - 64 * 1024
    public nonisolated static let unreadable = "That file isn't a photo this app can open. Choose another one."

    public let photo: ChosenPhoto
    public private(set) var crop = PhotoCrop()
    public private(set) var isWorking = false
    public private(set) var notice: String?

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: AccountAPI
    /// Whose photo it is to be.
    @ObservationIgnored private let userID: String?

    public init(session: SessionModel, photo: ChosenPhoto) {
        self.session = session
        self.photo = photo
        userID = session.user?.id
        api = AccountAPI(client: session.client)
    }

    /// Moves or zooms, as far as the photo reaches.
    public func adjust(_ crop: PhotoCrop) {
        guard !isWorking else { return }
        self.crop = crop.clamped(width: Double(photo.image.width), height: Double(photo.image.height))
    }

    public func save() async -> Bool {
        guard !isWorking else { return false }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        let (photo, crop) = (photo, crop)
        guard let jpeg = await Task.detached(operation: { photo.jpeg(crop) }).value else {
            notice = Self.unreadable
            return false
        }
        do {
            guard let userID, session.user?.id == userID else { throw APIError.sessionChanged }
            try await api.savePhoto(jpeg)
            await session.refreshUser()
            return true
        } catch is CancellationError {
        } catch {
            notice = error.userMessage
        }
        return false
    }
}
