import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The listing's data room for a signed-in buyer: what the seller shares with them, and their diligence questions.
/// Shows nothing at all when nothing is shared with them (the server's 404).
extension EnvironmentValues {
    /// Counts the listing page's refreshes (pull to refresh, back to the foreground), so a section can refresh with it.
    @Entry var listingRefreshes = 0
}

struct ListingDataRoomSection: View {
    let listingID: String
    /// The listing as last read: when it changes (an NDA approved, a deal opened), so may the room.
    let listing: ListingDetail
    @Environment(SessionModel.self) private var session
    @Environment(\.listingRefreshes) private var refreshes
    @State private var room: DataRoom?
    @State private var roomUserID: String?

    var body: some View {
        Group {
            if let room {
                switch room.state {
                case .loading, .absent:
                    EmptyView()
                case .failed(let message):
                    VStack(alignment: .leading, spacing: 10) {
                        SectionTitle("Data room")
                        Text("Couldn't load the data room. \(message)").foregroundStyle(Color.peTextSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                        Button("Try again") { Task { await room.load() } }.buttonStyle(.brand(.outline))
                    }
                    .card()
                case .loaded(let contents):
                    DataRoomCard(room: room, contents: contents)
                }
            }
        }
        .task(id: key) {
            let userID = session.user?.id
            if let room, room.listingID == listingID {
                if roomUserID == userID { await room.load() } else {
                    roomUserID = userID
                    await room.personChanged()
                }
            } else {
                let fresh = DataRoom(listingID: listingID, client: session.client)
                room = fresh
                roomUserID = userID
                await fresh.load()
            }
        }
    }

    /// What decides what the room holds for them: their NDA, their deal, who they are, and a refresh of the page.
    private var key: Key {
        Key(
            listingID: listingID, status: listing.status, ndaStatus: listing.nda?.status, unlocked: listing.nda?.unlocked,
            dealID: listing.viewer?.dealId, userID: session.user?.id, refreshes: refreshes
        )
    }

    private struct Key: Hashable {
        let listingID: String
        let status: ListingStatus
        let ndaStatus: ListingDetail.NDA.Status?
        let unlocked: Bool?
        let dealID: String?
        let userID: String?
        let refreshes: Int
    }
}

private struct DataRoomCard: View {
    let room: DataRoom
    let contents: DataRoomContents
    @State private var opening: String?
    @State private var opened: OpenedFile?
    @State private var problem: String?
    @State private var isAsking = false
    @State private var isOnScreen = false
    @AccessibilityFocusState private var focusedQuestion: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 4) {
                SectionTitle("Data room")
                Text("Files the seller has shared for this sale.").foregroundStyle(Color.peTextSecondary)
            }
            if let error = room.reloadError {
                Label("Couldn't refresh. \(error)", systemImage: "exclamationmark.triangle").font(.peSmall).foregroundStyle(Color.peDanger)
            }
            if let problem { NoticeView(text: problem) }
            if contents.folders.isEmpty {
                Text("Nothing has been shared yet.").foregroundStyle(Color.peTextSecondary)
            }
            ForEach(contents.folders) { folder in
                FolderView(folder: folder, opening: opening) { open($0, in: folder) }
            }
            questions
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
        .sheet(item: $opened) { FileViewer(file: $0) }
        .sheet(isPresented: $isAsking) { AskQuestionSheet(room: room) }
        .onAppear { isOnScreen = true }
        .onDisappear { isOnScreen = false }
    }

    @ViewBuilder
    private var questions: some View {
        Hairline()
        Text("Questions").font(.pe(18, .semibold)).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
        if contents.questions.isEmpty {
            Text(contents.canAsk ? "No questions yet. Ask the seller about anything in the room." : "No questions yet.")
                .foregroundStyle(Color.peTextSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        ForEach(contents.questions) { question in
            QuestionView(question: question, isWorking: room.isWorking, opening: opening, open: { openAttached($0) }) {
                Task {
                    if await room.close(questionID: question.id) {
                        focusedQuestion = question.id // its button went
                    } else {
                        announce(room.notice)
                    }
                }
            }
            .accessibilityFocused($focusedQuestion, equals: question.id)
        }
        if let notice = room.notice, !isAsking { NoticeView(text: notice) }
        if contents.canAsk {
            Button("Ask the seller a question") { isAsking = true }.buttonStyle(.brand(.ink))
        }
    }

    private func open(_ file: DataRoomContents.File, in folder: DataRoomContents.Folder) {
        let share: OpenedFile.Share = room.canShare(fileID: file.id) ? .download { try await room.file(id: file.id, download: true) } : .none
        fetch(file.id, title: file.name, share: share, note: folder.viewOnly ? DataRoom.viewOnlyText : nil)
    }

    /// A file the seller attached to an answer. Its folder isn't known here, so it is only ever viewed.
    private func openAttached(_ file: DataRoomContents.AttachedFile) {
        fetch(file.id, title: file.name, share: room.canShare(fileID: file.id) ? .download { try await room.file(id: file.id, download: true) } : .none, note: nil)
    }

    private func fetch(_ id: String, title: String, share: OpenedFile.Share, note: String?) {
        guard opening == nil else { return }
        opening = id
        problem = nil
        Task {
            defer { opening = nil }
            do {
                let url = try await room.file(id: id)
                // Gone while it downloaded: nothing will show it, so nothing will remove it either.
                guard isOnScreen else { return ProtectedFile.remove(url) }
                opened = OpenedFile(url: url, title: title, share: share, note: note)
            } catch is CancellationError {
            } catch {
                problem = DataRoom.fileError(error)
                announce(problem)
            }
        }
    }
}

private struct FolderView: View {
    let folder: DataRoomContents.Folder
    let opening: String?
    let open: (DataRoomContents.File) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label(folder.name, systemImage: "folder")
                .font(.pe(17, .semibold))
                .foregroundStyle(Color.peInk)
                .accessibilityAddTraits(.isHeader)
            if let access = folder.accessLabel { Text(access).font(.peSmall).foregroundStyle(Color.peTextMuted) }
            if folder.viewOnly { Callout(text: DataRoom.viewOnlyText, systemImage: "eye", tone: .amber) }
            if folder.files.isEmpty {
                Text("This folder is empty.").font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
            ForEach(folder.files) { file in
                Button { open(file) } label: {
                    HStack(spacing: 12) {
                        Image(systemName: "doc").foregroundStyle(Color.brand).accessibilityHidden(true)
                        VStack(alignment: .leading, spacing: 2) {
                            HStack(spacing: 6) {
                                Text(file.name).font(.pe(16, .medium)).foregroundStyle(Color.peInk).multilineTextAlignment(.leading)
                                if file.new { Badge("New", tone: .brand) }
                            }
                            Text(Self.detail(file)).font(.peSmall).foregroundStyle(Color.peTextMuted)
                        }
                        Spacer(minLength: 8)
                        if opening == file.id { ProgressView() }
                    }
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .accessibilityElement(children: .combine)
                .accessibilityLabel("\(file.name)\(file.new ? ", new" : ""), \(Self.detail(file))")
                .accessibilityHint(folder.viewOnly ? "Opens it to view. It can't be shared." : "Opens it.")
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.peInset, in: .rect(cornerRadius: 12))
    }

    static func detail(_ file: DataRoomContents.File) -> String {
        "\(ByteCountFormatter.string(fromByteCount: file.size, countStyle: .file)) · \(file.createdAt.formatted(date: .abbreviated, time: .omitted))"
    }
}

private struct QuestionView: View {
    let question: DataRoomContents.Question
    let isWorking: Bool
    let opening: String?
    let open: (DataRoomContents.AttachedFile) -> Void
    let close: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text([question.status.label, question.folderName].filter { !$0.isEmpty }.joined(separator: " · "))
                .font(.peSmall).foregroundStyle(Color.peTextMuted)
            Text(question.question).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            if !question.answer.isEmpty {
                Text(question.answer).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
                    .padding(.leading, 10)
                    .overlay(alignment: .leading) { Rectangle().fill(Color.peBorderStrong).frame(width: 2) }
            }
            ForEach(question.files) { file in
                Button { open(file) } label: {
                    HStack {
                        Label(file.name, systemImage: "paperclip")
                        if opening == file.id { ProgressView() }
                    }
                    .frame(minHeight: 44)
                }
                .accessibilityHint("Opens the attached file.")
            }
            if question.canClose {
                Button("Close question", action: close)
                    .font(.pe(15, .semibold))
                    .frame(minHeight: 44)
                    .accessibilityValue(isWorking ? "In progress" : "")
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.peInset, in: .rect(cornerRadius: 12))
    }
}

/// A due-diligence question to the seller, about the whole room or one folder.
private struct AskQuestionSheet: View {
    let room: DataRoom
    @Environment(\.dismiss) private var dismiss
    @State private var question = ""
    @State private var folderID = ""
    @State private var isAskingToDiscard = false
    @FocusState private var isQuestionFocused: Bool

    private var hasEntries: Bool { !question.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    var body: some View {
        NavigationStack {
            FormScreen {
                LabeledField(
                    "Your question", hint: "\(DataRoom.count(question)) characters. Only you and the seller see it.",
                    problem: room.questionProblem
                ) {
                    TextField("", text: $question, axis: .vertical)
                        .lineLimit(4...12)
                        .focused($isQuestionFocused)
                        .onChange(of: question) { if DataRoom.capped(question) != question { question = DataRoom.capped(question) } }
                        .accessibilityLabel(forField: "Your question", problem: room.questionProblem)
                        .accessibilityValue("\(question), \(DataRoom.count(question)) characters")
                }
                if !room.folders.isEmpty {
                    VStack(alignment: .leading, spacing: 6) {
                        Text("About").font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
                            .accessibilityHidden(true)
                        Picker("About", selection: $folderID) {
                            Text("The whole room").tag("")
                            ForEach(room.folders) { Text($0.name).tag($0.id) }
                        }
                        .pickerStyle(.menu)
                        .frame(minHeight: 44)
                    }
                }
                if let notice = room.notice { NoticeView(text: notice) }
                SubmitButton(title: "Send question", isWorking: room.isWorking, action: send)
            }
            .navigationTitle("Ask the seller")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { hasEntries ? (isAskingToDiscard = true) : dismiss() }
                        .confirmationDialog("Discard this question?", isPresented: $isAskingToDiscard, titleVisibility: .visible) {
                            Button("Discard", role: .destructive) { dismiss() }
                            Button("Keep writing", role: .cancel) {}
                        }
                }
            }
        }
        .interactiveDismissDisabled(hasEntries || room.isWorking)
        .onAppear { isQuestionFocused = true }
    }

    private func send() {
        Task {
            if await room.ask(question: question, folderID: folderID.isEmpty ? nil : folderID) {
                dismiss()
                announce("Question sent to the seller.")
            } else if room.questionProblem != nil {
                isQuestionFocused = true
                announce(room.questionProblem)
            } else {
                announce(room.notice)
            }
        }
    }
}
