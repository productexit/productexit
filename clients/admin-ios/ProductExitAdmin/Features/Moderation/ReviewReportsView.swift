import AdminCore
import ProductExitKit
import SwiftUI

struct ReviewReportsView: View {
    let env: AdminEnvironment

    var body: some View {
        LoadedList(
            "Review reports", filters: ReportStatus.allCases.map { .init(value: $0, title: $0.title) }, initial: .open,
            empty: { $0 == .open ? "No open reports" : "Nothing closed yet" },
            load: { [client = env.client] in try await ReviewReportsAPI.list(client, status: $0) }
        ) { review, _ in
            RowLink(.reviewReport(review.id)) {
                VStack(alignment: .leading, spacing: 6) {
                    Text("\(review.reviewerName) about \(review.revieweeName)").font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                    Stars(rating: review.rating)
                    if !review.body.isEmpty { Text(review.body).font(.peBody).foregroundStyle(Color.peTextSecondary).lineLimit(3) }
                    if review.hidden { Badge("Hidden") }
                }
            }
        }
    }
}

struct Stars: View {
    let rating: Int

    var body: some View {
        HStack(spacing: 2) {
            ForEach(1...5, id: \.self) { Image(systemName: $0 <= rating ? "star.fill" : "star") }
        }
        .font(.footnote)
        .foregroundStyle(.orange)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(rating) out of 5")
    }
}

/// A review the person it is about reported.
struct ReviewReportView: View {
    let env: AdminEnvironment
    let id: String

    var body: some View {
        LoadedScreen("Review report") { [client = env.client, id] in
            try await ReviewReportsAPI.find(client, id: id)
        } content: { review, reload in
            ReviewReportContent(env: env, review: review, reload: reload)
        }
    }
}

private struct ReviewReportContent: View {
    let env: AdminEnvironment
    let review: ReportedReview
    let reload: Reload
    @State private var confirmation: Confirmation?

    var body: some View {
        ScreenScroll {
            VStack(alignment: .leading, spacing: 10) {
                Text("\(review.reviewerName) about \(review.revieweeName)").headingStyle(24).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                FlowLayout {
                    Badge(review.status.title, tone: review.status == .open ? .orange : .green)
                    if review.hidden { Badge("Hidden") }
                }
                Stars(rating: review.rating)
                FactList([
                    Fact("Communication", "\(review.communication) out of 5"), Fact("Deal", review.listingName), Fact("Written", review.createdAt.moment),
                    Fact("Reviewer", review.reviewerName, route: env.isAdmin ? .user(review.reviewerId) : nil),
                    Fact("About", review.revieweeName, route: env.isAdmin ? .user(review.revieweeId) : nil),
                ])
            }
            .card()
            SectionCard(title: "The review") {
                if review.body.isEmpty { Secondary("No text, only the rating.") } else { Prose(review.body) }
                if let reply = review.reply { Notice(reply.body, title: "\(review.revieweeName) replied") }
            }
            SectionCard(title: "Reports") {
                ForEach(Array(review.reports.enumerated()), id: \.offset) { _, report in
                    Secondary("\(report.reporterName) · \(report.createdAt.moment)")
                    Prose(report.reason)
                }
            }
            if review.hidden, !review.hiddenReason.isEmpty { Notice(review.hiddenReason, title: "Hidden because") }
            Secondary("A hidden review still counts toward deals completed, not the rating.")
            if !env.isAdmin { Secondary("Support can read reports but only admins can act on them.") }
        }
        .actionBar(actions)
        .confirmation($confirmation, reload: reload)
    }

    private var actions: [ActionItem] {
        guard env.isAdmin else { return [] }
        let client = env.client
        var items: [ActionItem] = []
        if !review.hidden {
            items.append(ActionItem("Hide review…", "eye.slash", isDestructive: true) {
                confirmation = Confirmation(
                    title: "Hide the review by \(review.reviewerName)", message: "It leaves \(review.revieweeName)'s profile and rating.",
                    button: "Hide review", isDestructive: true, reason: .init(label: "Reason, kept in the audit log", limit: 2000, lines: 4)
                ) { try await ReviewReportsAPI.hide(client, id: review.id, reason: $0.reason) }
            })
        } else {
            items.append(ActionItem("Show again", "eye") {
                confirmation = Confirmation(
                    title: "Show this review again?", message: "It returns to \(review.revieweeName)'s profile and rating.", button: "Show again"
                ) { _ in try await ReviewReportsAPI.unhide(client, id: review.id) }
            })
        }
        if review.status == .open {
            items.append(ActionItem("Dismiss…", "xmark.circle") {
                confirmation = Confirmation(title: "Dismiss the reports on this review?", message: "The review stays as it is.", button: "Dismiss") { _ in
                    try await ReviewReportsAPI.dismiss(client, id: review.id)
                }
            })
        }
        return items
    }
}
