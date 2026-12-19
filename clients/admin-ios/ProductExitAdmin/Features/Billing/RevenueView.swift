import AdminCore
import ProductExitKit
import SwiftUI

/// What each product has earned, refunds owed, and follow-ups staff still owe sellers.
struct RevenueView: View {
    let env: AdminEnvironment
    var focusID: String?
    @State private var boostDays = 30
    @State private var confirmation: Confirmation?

    var body: some View {
        LoadedScreen("Revenue", key: boostDays) { [client = env.client, boostDays] in try await BillingReportAPI.load(client, boostDays: boostDays) } content: { report, reload in
            ScreenScroll {
                let open = report.tasks.filter { $0.status != .done }.leading(with: focusID)
                if !open.isEmpty {
                    heading("Staff tasks (\(open.count) open)")
                    ForEach(open) { TaskCard(client: env.client, task: $0) { confirmation = $0 } .focused($0.id == focusID) }
                }
                if !report.refundsDue.isEmpty { refunds(report.refundsDue) }
                heading("Revenue by product")
                if report.products.isEmpty { Secondary("Nothing in the catalog yet.") }
                ForEach(report.products) { product in
                    SectionCard(title: product.productName) {
                        ValueRow(label: "Net", value: product.net.formatted())
                        ValueRow(label: "Net, last 30 days", value: product.last30Days.formatted())
                        ValueRow(label: "Gross, \(product.payments.formatted()) \(product.payments == 1 ? "payment" : "payments")", value: product.gross.formatted())
                        ValueRow(label: "Refunded", value: product.refunded.formatted())
                        ValueRow(label: "Free grants", value: product.activeGrants.formatted())
                    }
                }
                boosts(report.boosts)
                let done = report.tasks.filter { $0.status == .done }
                if !done.isEmpty {
                    heading("Finished tasks")
                    ForEach(done) { TaskCard(client: env.client, task: $0) { confirmation = $0 } .focused($0.id == focusID) }
                }
            }
            .confirmation($confirmation, reload: reload)
        }
    }

    private func heading(_ text: String) -> some View {
        Text(text).headingStyle().foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
    }

    private func refunds(_ refunds: [BillingReport.Refund]) -> some View {
        SectionCard(title: "Plan refunds owed", detail: "Removed for a platform fault. Refund each payment in Stripe; it leaves this list once Stripe confirms.") {
            ForEach(refunds) { refund in
                FactList([
                    Fact("Listing", refund.listingName, route: .listing(refund.listingId)),
                    Fact("\(refund.plan.capitalizedFirst) plan", "\(refund.amount.formatted()), since \(refund.dueSince.day)"),
                    Fact("Stripe payment", refund.paymentIntent, isCode: true, canCopy: true),
                ])
            }
        }
    }

    private func boosts(_ boosts: BillingReport.Boosts) -> some View {
        SectionCard(title: "Boosts", detail: "Boosts bought in the last \(boosts.periodDays) days. These are the pilot's go/no-go numbers.") {
            FilterChips(label: "Period", options: [7, 30, 90, 365].map { .init(value: $0, title: "\($0) days") }, selection: $boostDays)
            ForEach(boosts.rows, id: \.0) { ValueRow(label: $0.0, value: $0.1) }
            Hairline()
            Text("By status").font(.pe(15, .semibold)).foregroundStyle(Color.peInk)
            if boosts.statuses.isEmpty { Secondary("No boosts in this period.") }
            ForEach(Array(boosts.statuses.enumerated()), id: \.offset) { _, entry in ValueRow(label: entry.0.label, value: entry.1.formatted()) }
        }
    }
}

/// Something staff still owe a seller, or did.
struct TaskCard: View {
    let client: APIClient
    let task: StaffTask
    var canAct = true
    /// False on the boost's own page.
    var linksToBoost = true
    /// Asks on the screen, because finishing a task moves its card.
    let confirm: (Confirmation) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(task.kind.label).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            if !task.detail.isEmpty { Prose(task.detail) }
            Secondary("\(task.listingName.isEmpty ? "No listing" : task.listingName) · \(task.sellerName) (\(task.sellerEmail)) · opened \(task.createdAt.day)")
            if task.status == .done {
                Badge("Done \(task.completedAt?.day ?? "")", tone: .green)
                if !task.note.isEmpty { Prose(task.note) }
            }
            if linksToBoost, let id = task.boostId {
                NavigationLink("Open the boost", value: AdminRoute.boost(id)).buttonStyle(.brand(.outline))
            } else if linksToBoost, let id = task.listingId {
                NavigationLink("Open the listing", value: AdminRoute.listing(id)).buttonStyle(.brand(.outline))
            }
            if task.status != .done, canAct {
                Button("Mark done…") {
                    confirm(Confirmation(
                        title: "Mark “\(task.kind.label)” as done?", message: task.detail, button: "Mark done",
                        reason: .init(label: "Note (optional)", limit: 2000, isRequired: false, lines: 2)
                    ) { try await StaffTasksAPI.complete(client, id: task.id, note: $0.reason) })
                }
                .buttonStyle(.brand)
            }
        }
        .card(padding: 16)
    }
}
