import AdminCore
import ProductExitKit
import SwiftUI

struct MessageReportsView: View {
    let env: AdminEnvironment

    var body: some View {
        LoadedList(
            "Message reports", filters: ReportStatus.allCases.map { .init(value: $0, title: $0.title) }, initial: .open,
            empty: { $0 == .open ? "No open reports" : "Nothing closed yet" },
            load: { [client = env.client] in try await MessageReportsAPI.list(client, status: $0) }
        ) { report, _ in
            RowLink(.messageReport(report.id)) {
                VStack(alignment: .leading, spacing: 6) {
                    Text("From \(report.sender.displayName)").font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                    Text(report.body).font(.peBody).foregroundStyle(Color.peTextSecondary).lineLimit(3)
                    Secondary("About \(report.listingName) · \(report.reports.count == 1 ? "1 report" : "\(report.reports.count) reports")")
                }
            }
        }
    }
}

/// A reported message with the thread around it. One decision covers every report on it.
struct MessageReportView: View {
    let env: AdminEnvironment
    let id: String

    var body: some View {
        LoadedScreen("Message report") { [client = env.client, id] in
            try await MessageReportsAPI.find(client, id: id)
        } content: { report, reload in
            MessageReportContent(env: env, report: report, reload: reload)
        }
    }
}

private struct MessageReportContent: View {
    let env: AdminEnvironment
    let report: ReportedMessage
    let reload: Reload
    @State private var confirmation: Confirmation?

    private func decide(_ decision: MessageDecision) async throws {
        try await MessageReportsAPI.resolve(env.client, id: report.id, decision)
    }

    var body: some View {
        ScreenScroll {
            VStack(alignment: .leading, spacing: 10) {
                Text("Message from \(report.sender.displayName)").headingStyle(24).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                FlowLayout {
                    Badge(report.status.title, tone: report.status == .open ? .orange : .green)
                    if report.removed { Badge("Removed from the thread") }
                    if report.senderSuspended { Badge("Sender suspended", tone: .orange) }
                }
                FactList([
                    Fact("Sender", report.sender.displayName, route: env.isAdmin ? .user(report.sender.id) : nil),
                    Fact("About", report.listingName), Fact("Sent", report.sentAt.moment),
                ])
            }
            .card()
            SectionCard(title: "Reports") {
                ForEach(Array(report.reports.enumerated()), id: \.offset) { _, item in
                    VStack(alignment: .leading, spacing: 2) {
                        Text("\(item.reporterName) reported it as \(item.reason.spaced)").font(.peBody).foregroundStyle(Color.peInk)
                        if !item.details.isEmpty { Prose(item.details) }
                        Secondary(item.createdAt.moment)
                    }
                }
            }
            SectionCard(title: "The thread") {
                ForEach(report.context) { message in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack {
                            Secondary("\(message.senderName) · \(message.sentAt.moment)")
                            if message.reported { Badge("Reported", tone: .orange) }
                        }
                        Prose(message.body)
                    }
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(message.reported ? Color.peDangerTint : Color.peInset, in: .rect(cornerRadius: 10))
                }
            }
            if !env.isAdmin { Secondary("Support can read reports but only admins can act on them.") }
        }
        .actionBar(actions)
        .confirmation($confirmation, reload: reload)
    }

    private var actions: [ActionItem] {
        guard env.isAdmin, report.status == .open else { return [] }
        return [
            ActionItem("Remove message…", "trash", isDestructive: true) {
                confirmation = Confirmation(
                    title: "Remove this message from \(report.sender.displayName)?",
                    message: "Both people see “Removed by Product Exit” instead. This closes every report on it.", button: "Remove message", isDestructive: true
                ) { _ in try await decide(.removeMessage) }
            },
            ActionItem("Dismiss…", "xmark.circle") {
                confirmation = Confirmation(
                    title: "Dismiss the reports on this message?", message: "The message stays, and every report on it is closed.", button: "Dismiss"
                ) { _ in try await decide(.dismiss) }
            },
            ActionItem("Remove and suspend sender…", "person.slash", isDestructive: true) {
                confirmation = Confirmation(
                    title: "Suspend \(report.sender.displayName)",
                    message: "The message is removed, they are signed out everywhere and can't sign in. They see your reason word for word.",
                    button: "Remove and suspend", isDestructive: true, reason: .init(label: "Reason", limit: 1000, lines: 4)
                ) { try await decide(.suspendSender(reason: $0.reason)) }
            },
        ]
    }
}
