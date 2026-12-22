import MarketplaceCore
import ProductExitKit
import QuickLook
import SwiftUI

/// A conversation to push: `NavigationLink(value: ThreadRoute(id: …))`, in a stack that has `.threadDestination()`.
struct ThreadRoute: Hashable {
    let id: String
}

extension View {
    /// Where the inbox and links open a conversation. Its listing opens from inside it.
    func threadDestination(settings: NotificationSettings, onRead: @escaping @MainActor (String) -> Void = { _ in }) -> some View {
        modifier(ThreadDestination(settings: settings, onRead: onRead))
    }
}

private struct ThreadDestination: ViewModifier {
    let settings: NotificationSettings
    let onRead: @MainActor (String) -> Void
    @Environment(SessionModel.self) private var session

    func body(content: Content) -> some View {
        content.navigationDestination(for: ThreadRoute.self) {
            ThreadView(session: session, id: $0.id, settings: settings, onRead: onRead)
        }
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
    @State private var listingAPI: ListingDetailAPI
    /// The bottom of the messages is on screen, so a new one scrolls into view. Otherwise a button says it came.
    @State private var isAtBottom = true
    @State private var hasNewMessage = false
    private let settings: NotificationSettings
    /// Where VoiceOver goes when the reply area changes under it.
    @AccessibilityFocusState private var isOnReply: Bool
    private let close: (() -> Void)?
    private let id: String
    @Environment(\.scenePhase) private var scenePhase
    @Environment(SessionModel.self) private var session
    @Environment(PushRegistration.self) private var push

    /// - Parameters:
    ///   - draft: a message that may not have arrived, to send from here if it didn't.
    ///   - close: for a thread at the top of a sheet: a Done button, which asks before a reply is lost.
    init(
        session: SessionModel, id: String, settings: NotificationSettings, draft: Composer? = nil,
        onRead: @escaping @MainActor (String) -> Void = { _ in }, close: (() -> Void)? = nil
    ) {
        self.close = close
        self.id = id
        self.settings = settings
        _thread = State(initialValue: MessageThread(session: session, id: id, draft: draft, onRead: onRead))
        _listingAPI = State(initialValue: ListingDetailAPI(client: session.client))
    }

    var body: some View {
        LoadableView(thread.state, retry: thread.load) { conversation in
            content(conversation)
        }
        .background(Color.pePage.ignoresSafeArea())
        .onAppear { push.threadOnScreen = id }
        .onDisappear { if push.threadOnScreen == id { push.threadOnScreen = nil } }
        .navigationTitle(thread.conversation?.summary.other.displayName ?? "Conversation")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if let conversation = thread.conversation {
                ToolbarItem(placement: .topBarTrailing) {
                    let other = conversation.summary.other
                    let reportable = reportable(conversation)
                    BlockAction(
                        userID: other.id, name: other.displayName, isBlocked: conversation.blockedByMe,
                        report: reportable.map { message in { @MainActor in report(message) } },
                        reportTitle: "Report their latest message"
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
        .navigationDestination(for: ListingRoute.self) { ListingPage(route: $0, api: listingAPI, settings: settings) }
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
                ReportMessageSheet(form: reportForm, preview: message.reportPreview) {}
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
                .onScrollGeometryChange(for: Bool.self) { geometry in
                    geometry.contentOffset.y + geometry.containerSize.height >= geometry.contentSize.height - 60
                } action: { _, atBottom in
                    isAtBottom = atBottom
                    if atBottom { hasNewMessage = false }
                }
                .onChange(of: conversation.messages.last?.id, initial: true) { old, last in
                    guard let last else { return }
                    // The first time, their own message, or while they're reading the newest: show it. Otherwise say so.
                    let isMine = conversation.messages.last.map(thread.isMine) ?? false
                    if old == nil || isAtBottom || isMine {
                        scroller.scrollTo(last, anchor: .bottom)
                    } else {
                        hasNewMessage = true
                        announce("New message from \(conversation.summary.other.displayName)")
                    }
                }
                .overlay(alignment: .bottom) {
                    if hasNewMessage, let last = conversation.messages.last?.id {
                        Button {
                            withAnimation { scroller.scrollTo(last, anchor: .bottom) }
                            hasNewMessage = false
                        } label: {
                            Label("New message", systemImage: "arrow.down").font(.pe(15, .semibold)).frame(minHeight: 44)
                        }
                        .buttonStyle(.brand)
                        .fixedSize()
                        .padding(.bottom, 12)
                        .accessibilityHint("Scrolls to the newest message")
                    }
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
            NavigationLink(value: ListingRoute(inApp: summary.listingId)) {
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
                    if await thread.send() {
                        announce("Sent.")
                        await push.offerAfterAction()
                    } else {
                        announce(thread.composer.sendProblem)
                    }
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
