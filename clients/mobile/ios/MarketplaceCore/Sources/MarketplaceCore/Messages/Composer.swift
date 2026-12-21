import Foundation
import Observation
import ProductExitKit

/// A message being written: its markdown and its files, and sending them. Nothing is lost when sending fails, and the
/// reason is on the composer.
@MainActor
@Observable
public final class Composer {
    /// The server's limits, checked here so people hear of them before uploading.
    public nonisolated static let maxBodyCharacters = 4000
    public nonisolated static let maxFiles = 5
    public nonisolated static let maxFileBytes = 10 * 1024 * 1024

    public var body = ""
    public private(set) var files: [ComposerFile] = []
    /// Why a file wasn't added, naming it.
    public private(set) var fileProblem: String?
    /// Why the last send failed. Cleared by the next one.
    public private(set) var sendProblem: String?
    /// While true, the text and files can't change: what is on screen is what is being sent.
    public private(set) var isSending = false
    /// The last send failed without an answer: it may have arrived.
    public private(set) var mayHaveSent = false
    public nonisolated static let unconfirmed = "We couldn't confirm it was sent. Check the conversation before you send it again."

    public let destination: MessageDestination
    @ObservationIgnored private let session: SessionModel
    /// Whose message it is.
    @ObservationIgnored private let userID: String?

    public init(session: SessionModel, destination: MessageDestination) {
        self.session = session
        self.destination = destination
        userID = session.user?.id
    }

    /// Something would be lost by leaving.
    public var hasDraft: Bool { !body.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !files.isEmpty }

    /// On the text, while it is too long.
    public var bodyProblem: String? {
        Self.length(body) > Self.maxBodyCharacters ? "Messages can be up to 4,000 characters." : nil
    }

    /// Characters left, once they are getting close.
    public var remaining: Int? {
        let left = Self.maxBodyCharacters - Self.length(body)
        return left < 500 ? left : nil
    }

    public var canSend: Bool { hasDraft && bodyProblem == nil && !isSending }

    // MARK: Files

    /// Adds files someone chose, as many as fit. Those refused are named in `fileProblem`.
    public func add(_ chosen: [ComposerFile]) {
        guard !isSending else { return }
        accept(chosen.map { file in
            if file.data.count > Self.maxFileBytes { .refused(file.name, .tooLarge) }
            else if file.data.isEmpty { .refused(file.name, .empty) }
            else { .file(file) }
        })
    }

    /// Adds files from Files. Each is read away from the main actor and through a file coordinator, so one in iCloud is
    /// downloaded first, and only once it is known to fit.
    public func add(filesAt urls: [URL]) async {
        guard !isSending else { return }
        let room = Self.maxFiles - files.count
        let read = await Task.detached { urls.enumerated().map { $0 < room ? Self.read($1) : .refused($1.lastPathComponent, .overLimit) } }.value
        guard !isSending else { return }
        accept(read)
    }

    /// For a file that couldn't even be opened, such as a photo still in iCloud.
    public func couldNotAdd(_ problem: String) { fileProblem = problem }

    public func remove(_ file: ComposerFile) {
        guard !isSending else { return }
        files.removeAll { $0.id == file.id }
        fileProblem = nil
    }

    enum Refusal: Sendable { case tooLarge, empty, unreadable, overLimit }
    enum Candidate: Sendable {
        case file(ComposerFile)
        case refused(String, Refusal)
    }

    private func accept(_ candidates: [Candidate]) {
        var refused: [(String, Refusal)] = []
        for candidate in candidates {
            switch candidate {
            case .file(let file) where files.count < Self.maxFiles: files.append(file)
            case .file(let file): refused.append((file.name, .overLimit))
            case .refused(let name, let reason): refused.append((name, reason))
            }
        }
        fileProblem = Self.problem(refused)
    }

    /// One sentence per reason, naming every file. Nil when none was refused.
    static func problem(_ refused: [(String, Refusal)]) -> String? {
        guard !refused.isEmpty else { return nil }
        func names(_ reason: Refusal) -> [String] { refused.filter { $0.1 == reason }.map { "\"\($0.0)\"" } }
        func list(_ names: [String]) -> String {
            names.count < 2 ? names.joined() : names.dropLast().joined(separator: ", ") + " and " + names.last!
        }
        var sentences: [String] = []
        let large = names(.tooLarge), empty = names(.empty), unreadable = names(.unreadable), over = names(.overLimit)
        if !large.isEmpty { sentences.append("\(list(large)) \(large.count == 1 ? "is" : "are") larger than 10 MB.") }
        if !empty.isEmpty { sentences.append("\(list(empty)) \(empty.count == 1 ? "is" : "are") empty.") }
        if !unreadable.isEmpty {
            sentences.append("\(list(unreadable)) couldn't be read. If it's in iCloud, check your connection and try again.")
        }
        if !over.isEmpty {
            sentences.append("\(list(over)) \(over.count == 1 ? "wasn't" : "weren't") added: a message can have up to 5 files.")
        }
        return refused.count > 1 ? "\(refused.count) files weren't added. " + sentences.joined(separator: " ") : sentences.joined(separator: " ")
    }

    private nonisolated static func read(_ url: URL) -> Candidate {
        let name = url.lastPathComponent
        let isScoped = url.startAccessingSecurityScopedResource()
        defer { if isScoped { url.stopAccessingSecurityScopedResource() } }
        var result = Candidate.refused(name, .unreadable)
        var failure: NSError?
        NSFileCoordinator().coordinate(readingItemAt: url, options: [], error: &failure) { readable in
            guard let bytes = try? readable.resourceValues(forKeys: [.fileSizeKey]).fileSize else { return }
            if bytes > maxFileBytes { return result = .refused(name, .tooLarge) }
            if bytes == 0 { return result = .refused(name, .empty) }
            guard let data = try? Data(contentsOf: readable) else { return }
            result = .file(ComposerFile(name: name, contentType: ComposerFile.contentType(of: name), data: data))
        }
        return result
    }

    func explain(_ problem: String) { sendProblem = problem }

    /// Takes over another composer's text, files and problem, such as a question to the seller that may not have arrived.
    public func adopt(_ other: Composer) {
        guard !isSending else { return }
        body = other.body
        files = other.files
        sendProblem = other.sendProblem
    }

    // MARK: Formatting

    /// Wraps or marks the selection. Returns the selection to show afterwards.
    public func format(_ format: MarkdownFormat, selection: Range<String.Index>) -> Range<String.Index> {
        guard !isSending else { return selection }
        let (text, selected) = format.apply(to: body, selection: selection)
        body = text
        return selected
    }

    // MARK: Sending

    /// Sends the text and files once, however often it is tapped. On success the composer is empty again.
    /// - Returns: what the server answered, or nil when it failed and `sendProblem` says why.
    public func send() async -> SentMessage? {
        guard canSend, let userID, session.user?.id == userID else { return nil }
        isSending = true
        defer { isSending = false }
        sendProblem = nil
        mayHaveSent = false
        let (text, sent) = (body, files)
        do {
            let api = MessagesAPI(client: session.client)
            let answer = try await api.send(to: destination.path, body: text, files: sent.map(\.upload))
            guard session.user?.id == userID else { return nil }
            // Nothing could change while it went.
            body = ""
            files = []
            fileProblem = nil
            return answer
        } catch {
            guard session.user?.id == userID else { return nil }
            mayHaveSent = error is CancellationError || error.mayHaveWorked
            sendProblem = mayHaveSent ? Self.unconfirmed : error.userMessage
        }
        return nil
    }

    /// As the server counts: without the space around it, in Unicode scalars.
    static func length(_ text: String) -> Int { text.trimmingCharacters(in: .whitespacesAndNewlines).unicodeScalars.count }
}

/// A button of the formatting bar: markdown put around the selection, or before its lines.
public enum MarkdownFormat: String, CaseIterable, Identifiable, Sendable {
    case bold, italic, link, bulletedList, numberedList, quote, code

    public var id: Self { self }

    /// For VoiceOver and the button's help.
    public var name: String {
        switch self {
        case .bold: "Bold"
        case .italic: "Italic"
        case .link: "Link"
        case .bulletedList: "Bulleted list"
        case .numberedList: "Numbered list"
        case .quote: "Quote"
        case .code: "Code"
        }
    }

    public var systemImage: String {
        switch self {
        case .bold: "bold"
        case .italic: "italic"
        case .link: "link"
        case .bulletedList: "list.bullet"
        case .numberedList: "list.number"
        case .quote: "text.quote"
        case .code: "chevron.left.forwardslash.chevron.right"
        }
    }

    /// What it does with nothing selected is put the marks at the cursor, with the cursor between them.
    func apply(to text: String, selection: Range<String.Index>) -> (String, Range<String.Index>) {
        let lower = text.distance(from: text.startIndex, to: selection.lowerBound)
        let upper = text.distance(from: text.startIndex, to: selection.upperBound)
        let selected = String(text[selection])
        let before = String(text[..<selection.lowerBound]), after = String(text[selection.upperBound...])

        func wrapped(_ mark: String) -> (String, Range<String.Index>) {
            // Already marked: take the marks away. With stars, bold is two and italic one, so "***" is both.
            let around = selected.isEmpty ? 0 : min(Self.run(of: mark, endOf: before), Self.run(of: mark, startOf: after))
            let isMarked = mark == "*" ? around == 1 || around >= 3 : mark == "**" ? around >= 2 : around >= 1
            let width = mark.count
            if isMarked {
                let result = String(before.dropLast(width)) + selected + String(after.dropFirst(width))
                return (result, Self.range(in: result, lower - width, upper - width))
            }
            let result = before + mark + selected + mark + after
            return (result, Self.range(in: result, lower + width, upper + width))
        }

        switch self {
        case .bold: return wrapped("**")
        case .italic: return wrapped("*")
        case .code: return wrapped("`")
        case .link:
            // The words stay; the address is selected to be typed over.
            let words = selected.isEmpty ? "link" : selected
            let result = before + "[\(words)](https://)" + after
            let start = lower + words.count + 3
            return (result, Self.range(in: result, start, start + "https://".count))
        case .bulletedList, .numberedList, .quote:
            return lines(text, lower: lower, upper: upper)
        }
    }

    /// Marks every line the selection touches, each on its own.
    private func lines(_ text: String, lower: Int, upper: Int) -> (String, Range<String.Index>) {
        let characters = Array(text)
        var start = lower
        while start > 0, characters[start - 1] != "\n" { start -= 1 }
        var end = upper
        while end < characters.count, characters[end] != "\n" { end += 1 }
        let lines = String(characters[start..<end]).split(separator: "\n", omittingEmptySubsequences: false)
        let marked = lines.enumerated().map { index, line in
            switch self {
            case .numberedList: "\(index + 1). \(line)"
            case .quote: "> \(line)"
            default: "- \(line)"
            }
        }.joined(separator: "\n")
        // A list wants a blank line before it, or it joins the paragraph above.
        let gap = start > 0 && !(start >= 2 && characters[start - 2] == "\n") ? "\n" : ""
        let result = String(characters[..<start]) + gap + marked + String(characters[end...])
        let markedStart = start + gap.count
        return (result, Self.range(in: result, markedStart + marked.count, markedStart + marked.count))
    }

    /// How many of the mark's character end `text`, or start it. Stars for bold and italic, backticks for code.
    private static func run(of mark: String, endOf text: String) -> Int { text.reversed().prefix { $0 == mark.first }.count }
    private static func run(of mark: String, startOf text: String) -> Int { text.prefix { $0 == mark.first }.count }

    private static func range(in text: String, _ lower: Int, _ upper: Int) -> Range<String.Index> {
        let clamp = { (offset: Int) in min(max(offset, 0), text.count) }
        let start = text.index(text.startIndex, offsetBy: clamp(lower))
        return start..<text.index(text.startIndex, offsetBy: clamp(max(lower, upper)))
    }
}


/// A question to a listing's seller. When its answer is lost, the buyer's conversation about the listing is looked up, so
/// they can see whether it arrived before sending it again.
@MainActor
@Observable
public final class SellerQuestion {
    public enum Outcome: Equatable, Sendable {
        case sent(conversationID: String)
        /// It may have arrived in this conversation. The draft stays, with `Composer.unconfirmed`.
        case unconfirmed(conversationID: String)
        /// The composer says why.
        case notSent
    }

    public nonisolated static let lookInInbox = "We couldn't confirm it was sent. Look in your Inbox before you send it again."

    public let composer: Composer
    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let listingID: String

    public init(session: SessionModel, listingID: String) {
        self.session = session
        self.listingID = listingID
        composer = Composer(session: session, destination: .listing(listingID))
    }

    public func send() async -> Outcome {
        if let sent = await composer.send() { return .sent(conversationID: sent.conversationId) }
        guard composer.mayHaveSent else { return .notSent }
        let user = session.user?.id
        let mine = try? await MessagesAPI(client: session.client).conversations()
            .first { $0.listingId == listingID && $0.role == .buyer }
        guard session.user?.id == user else { return .notSent }
        if let mine { return .unconfirmed(conversationID: mine.id) }
        composer.explain(Self.lookInInbox)
        return .notSent
    }
}
