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
    nonisolated static let unconfirmed = "We couldn't confirm it was sent. Check the conversation before you send it again."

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

    /// Adds files someone chose, as many as fit. Each one refused is named in `fileProblem`.
    public func add(_ chosen: [ComposerFile]) {
        guard !isSending else { return }
        fileProblem = nil
        for file in chosen {
            if let problem = refusal(name: file.name, bytes: file.data.count) {
                fileProblem = problem
            } else {
                files.append(file)
            }
        }
    }

    /// Adds a file from Files, reading it only once it is known to fit.
    public func add(fileAt url: URL) {
        guard !isSending else { return }
        let name = url.lastPathComponent
        let isScoped = url.startAccessingSecurityScopedResource()
        defer { if isScoped { url.stopAccessingSecurityScopedResource() } }
        guard let bytes = try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize else {
            fileProblem = "\"\(name)\" couldn't be read. If it's in iCloud, check your connection and try again."
            return
        }
        if let problem = refusal(name: name, bytes: bytes) {
            fileProblem = problem
            return
        }
        guard let data = try? Data(contentsOf: url) else {
            fileProblem = "\"\(name)\" couldn't be read. If it's in iCloud, check your connection and try again."
            return
        }
        add([ComposerFile(name: name, contentType: ComposerFile.contentType(of: name), data: data)])
    }

    /// For a file that couldn't even be opened, such as a photo still in iCloud.
    public func couldNotAdd(_ problem: String) { fileProblem = problem }

    public func remove(_ file: ComposerFile) {
        guard !isSending else { return }
        files.removeAll { $0.id == file.id }
        fileProblem = nil
    }

    private func refusal(name: String, bytes: Int) -> String? {
        if bytes > Self.maxFileBytes { return "\"\(name)\" is larger than 10 MB." }
        if bytes == 0 { return "\"\(name)\" is empty." }
        if files.count >= Self.maxFiles { return "\"\(name)\" wasn't added: a message can have up to 5 files." }
        return nil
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
        let (text, sent) = (body, files)
        do {
            let api = MessagesAPI(client: session.client)
            let answer = try await api.send(to: destination.path, body: text, files: sent.map(\.upload))
            guard session.user?.id == userID else { return nil }
            // Only what was sent goes: anything typed meanwhile stays.
            if body == text { body = "" }
            files.removeAll { file in sent.contains { $0.id == file.id } }
            fileProblem = nil
            return answer
        } catch {
            guard session.user?.id == userID else { return nil }
            sendProblem = error is CancellationError || error.mayHaveWorked
                ? Self.unconfirmed
                : error.userMessage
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

        func wrapped(_ open: String, _ close: String) -> (String, Range<String.Index>) {
            // Already marked: take the marks away.
            if before.hasSuffix(open), after.hasPrefix(close), !selected.isEmpty {
                let result = String(before.dropLast(open.count)) + selected + String(after.dropFirst(close.count))
                return (result, Self.range(in: result, lower - open.count, upper - open.count))
            }
            let result = before + open + selected + close + after
            return (result, Self.range(in: result, lower + open.count, upper + open.count))
        }

        switch self {
        case .bold: return wrapped("**", "**")
        case .italic: return wrapped("*", "*")
        case .code: return wrapped("`", "`")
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

    private static func range(in text: String, _ lower: Int, _ upper: Int) -> Range<String.Index> {
        let clamp = { (offset: Int) in min(max(offset, 0), text.count) }
        let start = text.index(text.startIndex, offsetBy: clamp(lower))
        return start..<text.index(text.startIndex, offsetBy: clamp(max(lower, upper)))
    }
}
