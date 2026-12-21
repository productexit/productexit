import Foundation
import Observation
import ProductExitKit
import UniformTypeIdentifiers

// The listing's data room, as the server shows it to this buyer. It checks access on every request: a folder the
// buyer can't see never arrives, and a room with nothing for them is a 404, which shows no section at all.

/// The API's `DataRoom`, buyer's view. Only the fields the screen uses.
public struct DataRoomContents: Decodable, Hashable, Sendable {
    /// Only the buyer of a deal in due diligence may ask.
    public let canAsk: Bool
    public let folders: [Folder]
    /// Their own questions only.
    public let questions: [Question]

    public struct Folder: Decodable, Hashable, Sendable, Identifiable {
        public let id: String
        public let name: String
        public let access: Access
        /// Files open to be read, never downloaded or shared.
        public let viewOnly: Bool
        public let files: [File]

        public enum Access: String, ServerEnum { case nda, loi, sellerOnly = "seller_only", unknown }

        /// Who the folder is for, as the website says it.
        public var accessLabel: String? {
            switch access {
            case .nda: "After an NDA"
            case .loi: "During diligence"
            case .sellerOnly: "Shared with you"
            case .unknown: nil
            }
        }
    }

    public struct File: Decodable, Hashable, Sendable, Identifiable {
        public let id: String
        public let name: String
        public let mime: String
        public let size: Int64
        public let createdAt: Date
        /// Added since their last visit.
        public let new: Bool
    }

    public struct Question: Decodable, Hashable, Sendable, Identifiable {
        public let id: String
        /// Empty when it is about the whole room.
        public let folderName: String
        public let question: String
        /// Empty until the seller answers.
        public let answer: String
        public let status: Status
        public let createdAt: Date
        /// Data-room files the seller attached to the answer.
        public let files: [AttachedFile]

        public enum Status: String, ServerEnum {
            case open, answered, closed, unknown

            public var label: String {
                switch self {
                case .open: "Open"
                case .answered: "Answered"
                case .closed: "Closed"
                case .unknown: ""
                }
            }
        }

        /// They can close it until it is closed.
        public var canClose: Bool { status == .open || status == .answered }
    }

    public struct AttachedFile: Decodable, Hashable, Sendable, Identifiable {
        public let id: String
        public let name: String
    }
}

/// One listing's data room for a signed-in buyer.
@MainActor
@Observable
public final class DataRoom {
    public enum State: Equatable, Sendable {
        case loading
        /// Nothing is shared with them, or the listing is gone: the page shows no data room.
        case absent
        case loaded(DataRoomContents)
        case failed(message: String)
    }

    public static let maxQuestion = 4000
    public static let viewOnlyText = "View only. Files in this folder can only be viewed here: they can't be downloaded or shared."

    public let listingID: String
    public private(set) var state = State.loading
    /// Why a reload failed while the room stays on screen.
    public private(set) var reloadError: String?
    /// What is wrong with the question.
    public private(set) var questionProblem: String?
    /// What went wrong with sending a question or closing one.
    public private(set) var notice: String?
    public private(set) var isWorking = false

    @ObservationIgnored private let client: APIClient
    @ObservationIgnored private var latest = 0

    public init(listingID: String, client: APIClient) {
        self.listingID = listingID
        self.client = client
    }

    public var room: DataRoomContents? {
        if case .loaded(let room) = state { room } else { nil }
    }

    public var folders: [DataRoomContents.Folder] { room?.folders ?? [] }

    public func files(in folderID: String) -> [DataRoomContents.File] {
        folders.first { $0.id == folderID }?.files ?? []
    }

    /// Whether a file may be shared or saved: never from a view-only folder, nor one this room doesn't list.
    public func canShare(fileID: String) -> Bool {
        folders.contains { folder in !folder.viewOnly && folder.files.contains { $0.id == fileID } }
    }

    private var path: String { "/api/v1/listings/\(ListingRoute(id: listingID).ref)/data-room" }

    /// For the first load, pull to refresh, and when the listing changed.
    public func load() async {
        latest += 1
        let mine = latest
        do {
            let path = path, client = client
            let envelope = try await Task { () async throws -> Envelope in try await client.get(path) }.value
            guard mine == latest else { return }
            reloadError = nil
            state = .loaded(envelope.room)
        } catch is CancellationError {
        } catch {
            guard mine == latest else { return }
            if Self.isAbsent(error) {
                state = .absent
                reloadError = nil
            } else if room != nil {
                reloadError = error.userMessage
            } else {
                state = .failed(message: error.userMessage)
            }
        }
    }

    /// Someone else signed in: nothing of the last person's room stays.
    public func personChanged() async {
        state = .loading
        reloadError = nil
        questionProblem = nil
        notice = nil
        await load()
    }

    /// - Parameter folderID: nil for the whole room.
    /// - Returns: whether it was sent.
    public func ask(question: String, folderID: String?) async -> Bool {
        guard !isWorking else { return false }
        notice = nil
        questionProblem = nil
        let text = question.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else {
            questionProblem = "Type your question."
            return false
        }
        // The server counts Unicode scalars.
        guard text.unicodeScalars.count <= Self.maxQuestion else {
            questionProblem = "Use at most \(Self.maxQuestion.formatted()) characters."
            return false
        }
        return await act {
            try await self.client.post(self.path + "/questions", body: QuestionBody(question: text, folderId: folderID?.lowercased()))
        } fieldError: { self.questionProblem = $0 }
    }

    /// Closes one of their questions.
    public func close(questionID: String) async -> Bool {
        guard !isWorking else { return false }
        notice = nil
        return await act {
            try await self.client.post(self.path + "/questions/\(questionID.lowercased())/close")
        } fieldError: { self.notice = $0 }
    }

    /// Opens a file for reading: a protected temporary file, which the viewer removes with `ProtectedFile.remove`
    /// when it closes.
    /// - Parameter download: to share or save it. The server refuses that from a view-only folder (`VIEW_ONLY`).
    public func file(id: String, download: Bool = false) async throws -> URL {
        let listed = folders.lazy.flatMap(\.files).first { $0.id == id }
        var name = listed?.name ?? room?.questions.lazy.flatMap(\.files).first { $0.id == id }?.name ?? "file"
        // QuickLook goes by the extension.
        if URL(filePath: name).pathExtension.isEmpty, let mime = listed?.mime,
           let ext = UTType(mimeType: mime)?.preferredFilenameExtension {
            name += ".\(ext)"
        }
        do {
            let data = try await client.data(
                .get, "/api/v1/data-room/files/\(id.lowercased())", query: download ? [URLQueryItem(name: "download", value: "1")] : []
            )
            return try ProtectedFile.write(data, named: name)
        } catch let error where error.code == .viewOnly || error.code == .notFound {
            // The seller changed the folder, or took the file away, since the room was read.
            await load()
            throw error
        }
    }

    /// What to say when a file couldn't be opened or shared.
    public static func fileError(_ error: any Error) -> String {
        if error.code == .viewOnly { return "This folder is view only, so its files can't be downloaded or shared." }
        return error is APIError ? error.userMessage : "Couldn't open the file. Try again."
    }

    private func act(
        _ send: @escaping @MainActor () async throws -> Envelope, fieldError: @escaping @MainActor (String) -> Void
    ) async -> Bool {
        isWorking = true
        defer { isWorking = false }
        do {
            let envelope = try await Task { try await send() }.value
            latest += 1 // an older load must not replace this answer
            state = .loaded(envelope.room)
            reloadError = nil
            return true
        } catch is CancellationError {
            return false
        } catch {
            if Self.isAbsent(error) {
                state = .absent
            } else if error.code == .validationFailed || error.code == .objectionableContent {
                fieldError(error.userMessage)
            } else {
                notice = error.userMessage
            }
            return false
        }
    }

    private static func isAbsent(_ error: any Error) -> Bool {
        error.code == .notFound || (error as? APIError)?.status == 404
    }

    private struct Envelope: Decodable { let room: DataRoomContents }

    private struct QuestionBody: Encodable, Sendable {
        let question: String
        let folderId: String?
    }
}

extension APIErrorCode {
    /// A file from a view-only folder was asked for as a download.
    public static let viewOnly: Self = "VIEW_ONLY"
    public static let objectionableContent: Self = "OBJECTIONABLE_CONTENT"
}

// MARK: Protected files

/// A file kept only while it is open: written with complete file protection, in a folder of its own under the
/// temporary directory, and removed with that folder.
public enum ProtectedFile {
    public static func write(_ data: Data, named name: String) throws -> URL {
        let folder = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString, directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let url = folder.appending(path: safeName(name))
        do {
            try data.write(to: url, options: [.atomic, .completeFileProtection])
        } catch {
            try? FileManager.default.removeItem(at: folder)
            throw error
        }
        return url
    }

    public static func remove(_ url: URL?) {
        guard let url else { return }
        try? FileManager.default.removeItem(at: url.deletingLastPathComponent())
    }

    /// The server's name, without anything that would make it a path.
    static func safeName(_ name: String) -> String {
        let cleaned = name.map { $0 == "/" || $0 == "\\" || $0 == ":" || $0.isNewline ? "_" : $0 }
        let trimmed = String(cleaned).trimmingCharacters(in: .whitespaces.union(CharacterSet(charactersIn: ".")))
        return trimmed.isEmpty ? "file" : String(trimmed.prefix(200))
    }
}
