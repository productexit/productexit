import MarketplaceCore
import ProductExitKit
import QuickLook
import SwiftUI

/// A conversation to push: `NavigationLink(value: ThreadRoute(id: …))`, in a stack that has `.threadDestination()`.
struct ThreadRoute: Hashable {
    let id: String
}

/// The listing a conversation is about.
struct ThreadListing: Hashable {
    let id: String
    let name: String
}

extension View {
    /// Where the inbox and links open a conversation. Its listing opens from inside it.
    func threadDestination(onRead: @escaping @MainActor (String) -> Void = { _ in }) -> some View {
        modifier(ThreadDestination(onRead: onRead))
    }
}

private struct ThreadDestination: ViewModifier {
    let onRead: @MainActor (String) -> Void
    @Environment(SessionModel.self) private var session

    func body(content: Content) -> some View {
        content.navigationDestination(for: ThreadRoute.self) { ThreadView(session: session, id: $0.id, onRead: onRead) }
    }
}

/// The one place a thread opens its listing. The listing page needs a marketplace card, which a conversation doesn't have,
/// so until the page can load by id (`ListingRoute`) this says where it is.
private struct ListingDestination: View {
    let listing: ThreadListing
    @Environment(\.apiBaseURL) private var baseURL
    @Environment(\.openURL) private var openURL

    var body: some View {
        FormScreen {
            PageTitle(listing.name)
            MessageCard(
                title: "On the website for now",
                message: "The whole listing page is coming to the app. Until then, it's on the website.",
                systemImage: "safari", actionTitle: "Open the website"
            ) {
                openURL(baseURL.appending(path: "listings/\(listing.id)"))
            }
        }
        .navigationTitle(listing.name)
    }
}

/// One conversation: the listing it's about, the messages, and a reply. Read again every 10 seconds while on screen.
struct ThreadView: View {
    @State private var thread: MessageThread
    @State private var reporting: ChatMessage?
    @State private var reportForm: MessageReportForm?
    @State private var opening: String?
    @State private var problem: String?
    @State private var preview: URL?
    @State private var previewing: AttachmentFile?
    @State private var saving: AttachmentFile?
    @State private var isSaving = false
    @State private var isAskingToClose = false
    /// Where VoiceOver goes when the reply area changes under it.
    @AccessibilityFocusState private var isOnReply: Bool
    private let close: (() -> Void)?
    @Environment(\.scenePhase) private var scenePhase
    @Environment(SessionModel.self) private var session

    /// - Parameter close: for a thread at the top of a sheet: a Done button, which asks before a reply is lost.
    init(session: SessionModel, id: String, onRead: @escaping @MainActor (String) -> Void = { _ in }, close: (() -> Void)? = nil) {
        self.close = close
        _thread = State(initialValue: MessageThread(session: session, id: id, onRead: onRead))
    }

    var body: some View {
        LoadableView(thread.state, retry: thread.load) { conversation in
            content(conversation)
        }
        .background(Color.pePage.ignoresSafeArea())
        .navigationTitle(thread.conversation?.summary.other.displayName ?? "Conversation")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if let conversation = thread.conversation {
                ToolbarItem(placement: .topBarTrailing) {
                    let other = conversation.summary.other
                    let reportable = reportable(conversation)
                    BlockAction(
                        userID: other.id, name: other.displayName, isBlocked: conversation.blockedByMe,
                        report: reportable.map { message in { @MainActor in report(message) } }
                    ) { _ in Task { await thread.load() } }
                }
            }
        }
        .toolbar {
            if let close {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { if thread.composer.hasDraft { isAskingToClose = true } else { close() } }
                        .confirmationDialog("Leave without sending?", isPresented: $isAskingToClose, titleVisibility: .visible) {
                            Button("Discard reply", role: .destructive, action: close)
                            Button("Keep editing", role: .cancel) {}
                        }
                }
            }
        }
        .modifier(LeavingAsks(hasDraft: thread.composer.hasDraft, isInSheet: close != nil))
        .navigationDestination(for: ThreadListing.self) { ListingDestination(listing: $0) }
        .task(id: scenePhase) {
            // Only while it is on screen and the app is in front.
            guard scenePhase == .active else { return }
            while !Task.isCancelled {
                await thread.load()
                try? await Task.sleep(for: .seconds(10))
            }
        }
        .sheet(item: $reporting) { message in
            if let reportForm {
                ReportMessageSheet(form: reportForm, preview: MessageMarkdown.preview(message.body)) {}
            }
        }
        .quickLookPreview($preview)
        .onChange(of: preview) {
            // Closed: the file goes.
            guard preview == nil else { return }
            previewing?.remove()
            previewing = nil
        }
        .fileMover(isPresented: $isSaving, file: saving?.url) { result in
            if case .failure = result { problem = "It wasn't saved. Try again." }
            saving?.remove() // moved, or not wanted
            saving = nil
        }
        .alert("Couldn't open the file", isPresented: Binding(get: { problem != nil }, set: { if !$0 { problem = nil } })) {
            Button("OK") {}
        } message: {
            Text(problem ?? "")
        }
    }

    private func content(_ conversation: Conversation) -> some View {
        VStack(spacing: 0) {
            ScrollViewReader { scroller in
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 14) {
                        header(conversation)
                        if let notice = thread.notice { NoticeView(text: notice) }
                        if let error = thread.reloadError { ProblemText("This may be out of date. \(error)") }
                        if conversation.messages.isEmpty {
                            Text("No messages yet.").font(.peSmall).foregroundStyle(Color.peTextMuted)
                        }
                        ForEach(conversation.messages) { message in
                            row(message, conversation: conversation).id(message.id)
                        }
                    }
                    .frame(maxWidth: 680)
                    .padding(16)
                    .frame(maxWidth: .infinity)
                }
                .refreshable { await thread.load() }
                .scrollDismissesKeyboard(.interactively)
                .onChange(of: conversation.messages.last?.id, initial: true) { _, last in
                    if let last { scroller.scrollTo(last, anchor: .bottom) }
                }
            }
            Hairline()
            reply(conversation)
                .frame(maxWidth: 680)
                .padding(16)
                .frame(maxWidth: .infinity)
                .background(Color.peSurface)
        }
    }

    private func header(_ conversation: Conversation) -> some View {
        let summary = conversation.summary
        return VStack(alignment: .leading, spacing: 12) {
            NavigationLink(value: ThreadListing(id: summary.listingId, name: summary.listingName)) {
                HStack(spacing: 12) {
                    ProfileAvatar(name: summary.other.displayName, photo: summary.other.avatarUrl, size: 40)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("About \(summary.listingName)").font(.pe(16, .semibold)).foregroundStyle(Color.brand)
                        Text(summary.role == .seller ? "You are the seller" : "You are the buyer")
                            .font(.peSmall).foregroundStyle(Color.peTextSecondary)
                    }
                    Spacer(minLength: 0)
                    Image(systemName: "chevron.right").foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
                }
                .frame(minHeight: 44)
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityHint("Opens the listing")
            if summary.role == .seller, let buyer = conversation.buyer {
                BuyerCard(buyer: buyer, backgroundChecksOffered: thread.backgroundChecksOffered)
            }
        }
        .padding(.bottom, 4)
    }

    private func row(_ message: ChatMessage, conversation: Conversation) -> some View {
        MessageRow(
            message: message, isMine: thread.isMine(message), senderName: conversation.summary.other.displayName,
            canLike: thread.canLike(message), canReport: thread.canReport(message), isLiking: thread.liking.contains(message.id),
            opening: opening,
            like: { Task { await thread.toggleLike(message) ; announce(thread.notice) } },
            report: { report(message) },
            open: open
        )
    }

    @ViewBuilder
    private func reply(_ conversation: Conversation) -> some View {
        if let line = thread.blockedLine {
            BlockedComposer(line: line, other: conversation.summary.other, session: session) {
                Task {
                    await thread.load()
                    // The Unblock button has gone: the composer takes its place.
                    try? await Task.sleep(for: .milliseconds(600))
                    isOnReply = true
                }
            }
            .accessibilityFocused($isOnReply)
        } else {
            ComposerView(composer: thread.composer, label: "Reply", placeholder: "Write a reply…", submitTitle: "Send") {
                Task {
                    if await thread.send() { announce("Sent.") } else { announce(thread.composer.sendProblem) }
                }
            }
            .accessibilityFocused($isOnReply)
        }
    }

    /// Their newest message that can still be reported, for Report in the menu.
    private func reportable(_ conversation: Conversation) -> ChatMessage? {
        conversation.messages.last { thread.canReport($0) }
    }

    private func report(_ message: ChatMessage) {
        reportForm = thread.reportForm(for: message)
        reporting = message
    }

    private func open(_ attachment: MessageAttachment) {
        guard opening == nil else { return }
        opening = attachment.id
        Task {
            defer { opening = nil }
            do {
                let data = try await MessagesAPI(client: session.client).attachment(attachment.id)
                let file = try AttachmentFile.write(data, for: attachment)
                switch attachment.opening {
                case .preview:
                    previewing = file
                    preview = file.url
                case .download:
                    saving = file
                    isSaving = true
                }
            } catch is CancellationError {
            } catch {
                problem = "\(attachment.filename) couldn't be opened. \(error.userMessage)"
            }
        }
    }
}

/// Going back asks first while there is a reply; in a sheet, swiping it away waits for Done.
private struct LeavingAsks: ViewModifier {
    let hasDraft: Bool
    let isInSheet: Bool

    func body(content: Content) -> some View {
        if isInSheet { content.interactiveDismissDisabled(hasDraft) } else { content.asksBeforeLeaving(hasDraft) }
    }
}

/// In place of the composer while they have blocked the other person.
private struct BlockedComposer: View {
    let line: String
    let other: ConversationParty
    let unblocked: () -> Void
    @State private var blocking: Blocking
    @State private var isAsking = false

    init(line: String, other: ConversationParty, session: SessionModel, unblocked: @escaping () -> Void) {
        self.line = line
        self.other = other
        self.unblocked = unblocked
        _blocking = State(initialValue: Blocking(session: session, userID: other.id, name: other.displayName, isBlocked: true))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(line).font(.peBody).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
            if let problem = blocking.problem { NoticeView(text: "\(problem.title). \(problem.message)") }
            Button { if !blocking.isWorking { isAsking = true } } label: {
                Text(BlockChange.unblock.verb)
                    .opacity(blocking.isWorking ? 0 : 1)
                    .overlay { if blocking.isWorking { ProgressView() } }
            }
            .buttonStyle(.brand(.outline))
            .fixedSize()
            .accessibilityLabel("Unblock \(other.displayName)")
            .accessibilityValue(blocking.isWorking ? "In progress" : "")
            .confirmationDialog(BlockChange.unblock.question(other.displayName), isPresented: $isAsking, titleVisibility: .visible) {
                Button(BlockChange.unblock.verb) { unblock() }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text(BlockChange.unblock.explanation)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func unblock() {
        let question = blocking.question()
        Task {
            guard await blocking.submit(question) else { return announce(blocking.problem?.message) }
            announce(BlockChange.unblock.done(other.displayName))
            unblocked() // the composer takes this one's place
        }
    }
}

/// What a seller sees about the buyer, as on the website.
private struct BuyerCard: View {
    let buyer: BuyerSummary
    let backgroundChecksOffered: Bool

    var body: some View {
        let text = BuyerCardText(buyer, backgroundChecksOffered: backgroundChecksOffered)
        HStack(alignment: .top, spacing: 12) {
            ProfileAvatar(name: buyer.displayName, photo: buyer.avatarUrl, size: 48)
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Text(buyer.displayName).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                    if buyer.identityVerified {
                        Image(systemName: "checkmark.seal.fill").foregroundStyle(Color.brand).accessibilityLabel("Identity verified")
                    }
                    if buyer.proBuyer { Badge("Pro buyer", tone: .brand) }
                }
                Text(text.summary).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
                Text(text.rating).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                ForEach(text.checks, id: \.self) { check in
                    Label(check.text, systemImage: check.isMet ? "checkmark" : "minus")
                        .font(.peSmall)
                        .foregroundStyle(check.isMet ? Color.peSuccess : Color.peTextMuted)
                }
            }
            Spacer(minLength: 0)
        }
        .card(padding: 16)
        .accessibilityElement(children: .combine)
    }
}
