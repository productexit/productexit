import CoreGraphics
import Foundation
import ImageIO
import ProductExitKit
import Testing
import UniformTypeIdentifiers
@testable import MarketplaceCore

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ProfilePhotoTests {
    /// Left half red, right half blue, with where it was taken.
    private func picture(width: Int, height: Int, noise: Bool = false, orientation: Int = 1) throws -> Data {
        let context = try #require(CGContext(
            data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: width * 4, space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue
        ))
        context.setFillColor(CGColor(red: 1, green: 0, blue: 0, alpha: 1))
        context.fill(CGRect(x: 0, y: 0, width: width / 2, height: height))
        context.setFillColor(CGColor(red: 0, green: 0, blue: 1, alpha: 1))
        context.fill(CGRect(x: width / 2, y: 0, width: width - width / 2, height: height))
        if noise {
            var random = SystemRandomNumberGenerator()
            let bytes = try #require(context.data).assumingMemoryBound(to: UInt8.self)
            for index in 0..<(width * height * 4) { bytes[index] = UInt8.random(in: 0...255, using: &random) }
        }
        let data = NSMutableData()
        let destination = try #require(CGImageDestinationCreateWithData(data, UTType.jpeg.identifier as CFString, 1, nil))
        CGImageDestinationAddImage(destination, try #require(context.makeImage()), [
            kCGImagePropertyGPSDictionary: [kCGImagePropertyGPSLatitude: 39.7, kCGImagePropertyGPSLatitudeRef: "N"],
            kCGImagePropertyExifDictionary: [kCGImagePropertyExifDateTimeOriginal: "2026:12:19 10:00:00"],
            kCGImagePropertyOrientation: orientation,
        ] as CFDictionary)
        #expect(CGImageDestinationFinalize(destination))
        return data as Data
    }

    private func jpeg(_ photo: ChosenPhoto, _ crop: PhotoCrop = PhotoCrop()) throws -> Data { try #require(photo.jpeg(crop)) }

    private func properties(_ jpeg: Data) throws -> [CFString: Any] {
        let source = try #require(CGImageSourceCreateWithData(jpeg as CFData, nil))
        #expect(CGImageSourceGetType(source) as String? == UTType.jpeg.identifier)
        return try #require(CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any])
    }

    /// Red and blue at a point, from 0 to 1 across and down.
    private func color(_ jpeg: Data, x: Double, y: Double) throws -> (red: UInt8, blue: UInt8) {
        let source = try #require(CGImageSourceCreateWithData(jpeg as CFData, nil))
        let image = try #require(CGImageSourceCreateImageAtIndex(source, 0, nil))
        var pixel: [UInt8] = [0, 0, 0, 0]
        let context = try #require(CGContext(
            data: &pixel, width: 1, height: 1, bitsPerComponent: 8, bytesPerRow: 4, space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue
        ))
        let width = Double(image.width), height = Double(image.height)
        context.draw(image, in: CGRect(x: -x * (width - 1), y: -(1 - y) * (height - 1), width: width, height: height))
        return (pixel[0], pixel[2])
    }

    @Test func aSquareJPEGWithNoTraceOfWhereItWasTaken() throws {
        let original = try picture(width: 2400, height: 1600)
        #expect(try properties(original)[kCGImagePropertyGPSDictionary] != nil)
        let jpeg = try jpeg(try #require(ChosenPhoto(data: original)))
        let found = try properties(jpeg)
        #expect(found[kCGImagePropertyPixelWidth] as? Int == 1024 && found[kCGImagePropertyPixelHeight] as? Int == 1024)
        #expect(found[kCGImagePropertyGPSDictionary] == nil)
        #expect((found[kCGImagePropertyExifDictionary] as? [CFString: Any])?[kCGImagePropertyExifDateTimeOriginal] == nil)
        #expect(jpeg.count < 2 * 1024 * 1024)
    }

    @Test func theWorstPictureStillFits() throws {
        let photo = try #require(ChosenPhoto(data: try picture(width: 1500, height: 1500, noise: true)))
        let best = try #require(photo.jpeg(PhotoCrop(), maxBytes: .max))
        #expect(best.count < 2 * 1024 * 1024)
        let smaller = try #require(photo.jpeg(PhotoCrop(), maxBytes: best.count - 1))
        #expect(smaller.count < best.count)
        #expect(photo.jpeg(PhotoCrop(), maxBytes: 10) == nil)
    }

    @Test func cropsWhatTheyChose() throws {
        let photo = try #require(ChosenPhoto(data: try picture(width: 800, height: 400)))
        var crop = PhotoCrop()
        crop.x = 9 // dragged right, so the left side shows: red
        let left = try #require(photo.jpeg(crop))
        #expect(try color(left, x: 0.5, y: 0.5).red > 200 && color(left, x: 0.5, y: 0.5).blue < 60)
        crop.x = -9
        let right = try #require(photo.jpeg(crop))
        #expect(try color(right, x: 0.5, y: 0.5).blue > 200)
        #expect(try properties(left)[kCGImagePropertyPixelWidth] as? Int == 400) // never blown up
    }

    /// Turned by the camera: red is then at the top.
    @Test func standsTheRightWayUpAndCropsDownwards() throws {
        let photo = try #require(ChosenPhoto(data: try picture(width: 800, height: 400, orientation: 6)))
        #expect(photo.image.width == 400 && photo.image.height == 800)
        var crop = PhotoCrop()
        crop.y = 9 // dragged down, so the top shows
        #expect(try color(jpeg(photo, crop), x: 0.5, y: 0.5).red > 200)
        crop.y = -9
        #expect(try color(jpeg(photo, crop), x: 0.5, y: 0.5).blue > 200)
    }

    @Test func thePhotoAlwaysFillsTheSquare() {
        var crop = PhotoCrop()
        (crop.zoom, crop.x, crop.y) = (0.2, 5, 5)
        crop = crop.clamped(width: 300, height: 100)
        #expect(crop.zoom == 1 && crop.x == 1 && crop.y == 0)
        #expect(crop.square(width: 300, height: 100) == CGRect(x: 0, y: 0, width: 100, height: 100))
        crop.zoom = 99
        #expect(crop.clamped(width: 300, height: 100).zoom == 4)
    }

    @Test func notAPhoto() { #expect(ChosenPhoto(data: Data("hello".utf8)) == nil) }

    @Test func savesItAndKeepsTheCropWhenThatFails() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        let form = ProfilePhotoForm(session: session, photo: try #require(ChosenPhoto(data: try picture(width: 300, height: 200))))
        var crop = PhotoCrop()
        crop.zoom = 2
        form.adjust(crop)
        server["/api/v1/me/avatar"] = .error(503, "UNAVAILABLE", "File storage isn't configured.")
        #expect(await !form.save())
        #expect(form.notice == "File storage isn't configured." && form.crop.zoom == 2)
        server["/api/v1/me/avatar"] = .json("{}")
        server["/api/v1/me"] = .me(profile: #","avatarUrl":"/api/v1/avatars/u1?v=1""#)
        #expect(await form.save())
        #expect(session.user?.avatarUrl == "/api/v1/avatars/u1?v=1")
    }

    @Test func itIsNeverSavedToSomeoneElse() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        let form = ProfilePhotoForm(session: session, photo: try #require(ChosenPhoto(data: try picture(width: 300, height: 200))))
        server["/api/v1/me/avatar"] = .json("{}")
        await session.signOut()
        await server.signIn("u2", to: session)
        #expect(await !form.save())
        #expect(form.notice != nil && server.requests(to: "/api/v1/me/avatar").isEmpty)
    }
}
