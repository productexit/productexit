import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The "More" button for a person: report them, and block or unblock them. For the toolbar of a conversation or a profile.
///
/// It is the whole menu and not one item, because a menu's items are gone once tapped, and the question with them.
/// Signed out, it asks them to sign in first. Don't show it to someone about themselves.
struct BlockAction: View {
    private let userID: String
    private let name: String
    private let isBlocked: Bool
    private let report: (@MainActor () -> Void)?
    private let reportTitle: String
    private let reportNeedsAccount: Bool
    private let onChange: (Bool) -> Void
    @Environment(SessionModel.self) private var session

    /// - Parameters:
    ///   - isBlocked: whether they have already blocked this person, such as a conversation's `blockedByMe`. Never whether
    ///     this person has blocked them: the server doesn't say.
    ///   - report: opens the form for reporting them. Nil where there is nothing to report.
    ///   - reportTitle: what Report says, when it reports something of theirs rather than them.
    ///   - reportNeedsAccount: false when reporting works signed out, such as by email.
    ///   - onChange: the server has blocked (true) or unblocked them. Read again what depends on it.
    init(
        userID: String, name: String, isBlocked: Bool = false, report: (@MainActor () -> Void)? = nil,
        reportTitle: String = "Report", reportNeedsAccount: Bool = true, onChange: @escaping (Bool) -> Void = { _ in }
    ) {
        self.userID = userID
        self.name = name
        self.isBlocked = isBlocked
        self.report = report
        self.reportTitle = reportTitle
        self.reportNeedsAccount = reportNeedsAccount
        self.onChange = onChange
    }

    var body: some View {
        BlockMenu(
            session: session, userID: userID, name: name, isBlocked: isBlocked, report: report, reportTitle: reportTitle,
            reportNeedsAccount: reportNeedsAccount, onChange: onChange
        )
            .id(userID) // a different person gets fresh state
    }
}

private struct BlockMenu: View {
    let isBlocked: Bool
    let report: (@MainActor () -> Void)?
    let reportTitle: String
    let reportNeedsAccount: Bool
    let onChange: (Bool) -> Void
    @State private var blocking: Blocking
    @State private var question: Blocking.Question?
    @State private var isAsking = false
    @Environment(SignInPrompt.self) private var signIn

    init(
        session: SessionModel, userID: String, name: String, isBlocked: Bool, report: (@MainActor () -> Void)?,
        reportTitle: String, reportNeedsAccount: Bool, onChange: @escaping (Bool) -> Void
    ) {
        self.isBlocked = isBlocked
        self.report = report
        self.reportTitle = reportTitle
        self.reportNeedsAccount = reportNeedsAccount
        self.onChange = onChange
        _blocking = State(initialValue: Blocking(session: session, userID: userID, name: name, isBlocked: isBlocked))
    }

    var body: some View {
        Menu {
            if let report { Button(reportTitle, systemImage: "flag") { reportNeedsAccount ? signIn.require(report) : report() } }
            Button(blocking.next.verb, systemImage: "hand.raised", role: blocking.next == .block ? .destructive : nil) {
                signIn.require {
                    question = blocking.question()
                    isAsking = true
                }
            }
        } label: {
            Image(systemName: "ellipsis.circle")
                .opacity(blocking.isWorking ? 0 : 1)
                .overlay { if blocking.isWorking { ProgressView() } }
                .frame(minWidth: 44, minHeight: 44)
                .contentShape(.rect)
        }
        .disabled(blocking.isWorking)
        .accessibilityLabel("More about \(blocking.name)")
        .accessibilityValue(blocking.isWorking ? "In progress" : "")
        .onChange(of: isBlocked) { blocking.isBlocked = isBlocked }
        .confirmationDialog(
            (question?.change ?? blocking.next).question(blocking.name), isPresented: $isAsking, titleVisibility: .visible,
            presenting: question
        ) { question in
            Button(question.change.verb, role: question.change == .block ? .destructive : nil) { submit(question) }
            if question.change == .block, let report { Button("Report instead", action: report) }
            Button("Cancel", role: .cancel) {}
        } message: { question in
            Text(question.change.explanation)
        }
        .alert(
            blocking.problem?.title ?? "", isPresented: Binding(get: { blocking.problem != nil }, set: { if !$0 { blocking.problem = nil } }),
            presenting: blocking.problem
        ) { _ in
            Button("OK") {}
        } message: { problem in
            Text(problem.message)
        }
    }

    private func submit(_ question: Blocking.Question) {
        Task {
            guard await blocking.submit(question) else { return } // the alert says why
            announce(question.change.done(blocking.name))
            onChange(blocking.isBlocked)
        }
    }
}

#Preview("Block and unblock") {
    let session = SessionModel(configuration: try! APIConfiguration(baseURL: "https://invalid.invalid"), keychainService: "preview")
    NavigationStack {
        List {
            LabeledContent("Not blocked") { BlockAction(userID: "1", name: "Sam Lee") }
            LabeledContent("With a report") { BlockAction(userID: "2", name: "Sam Lee", report: {}) }
            LabeledContent("Blocked") { BlockAction(userID: "3", name: "Sam Lee", isBlocked: true) }
        }
        .navigationTitle("BlockAction")
    }
    .environment(session)
    .environment(SignInPrompt(session: session))
    .tint(.brand)
}
