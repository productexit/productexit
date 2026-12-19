import AdminCore
import ProductExitKit
import SwiftUI

/// Platform numbers in one place.
struct KPIsView: View {
    let env: AdminEnvironment
    @State private var window = KPIWindow.month
    @ScaledMetric private var tileWidth = 150.0

    var body: some View {
        LoadedScreen("KPIs") { [client = env.client, window] in try await KPIsAPI.load(client, window: window) } content: { kpis, _ in
            ScreenScroll {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: tileWidth), spacing: 12)], spacing: 12) {
                    tile("Signups", kpis.users.signups.formatted(), window.title)
                    tile("Total users", kpis.users.total.formatted(), "All time")
                    tile("Email verified", kpis.verifiedShare, "\(kpis.users.verified.formatted()) of \(kpis.users.total.formatted())")
                }
                money("GMV", "Deals completed", kpis.gmv)
                money("Success-fee revenue", "From completed deals", kpis.successFees)
                money("Billing revenue", "Purchases paid", kpis.billingRevenue)
                money("Escrow secured", nil, kpis.escrowSecured)
                Secondary("Money is shown per currency and is never added across currencies.")
                counts("Listings by status", kpis.listingsByStatus) { ListingStatus(rawValue: $0)?.label ?? $0.spaced.capitalizedFirst }
                counts("Deals by stage", kpis.dealsByStatus, DealStatus.label)
                SectionCard(title: "Email outbox") {
                    row("Failed", kpis.outbox.failed.formatted())
                    row("Pending", kpis.outbox.pending.formatted())
                    row("Oldest pending", kpis.outbox.oldest)
                }
                Secondary("As of \(kpis.generatedAt.moment)")
            }
        }
        .id(window)
        .filterBar { FilterChips(label: "Window", options: KPIWindow.allCases.map { .init(value: $0, title: $0.title) }, selection: $window) }
    }

    private func tile(_ title: String, _ value: String, _ hint: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title).font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
            Text(value).displayStyle(28).foregroundStyle(Color.peInk)
            Text(hint).font(.peCaption).foregroundStyle(Color.peTextMuted)
        }
        .card(padding: 16)
        .accessibilityElement(children: .combine)
    }

    private func money(_ title: String, _ detail: String?, _ totals: [KPIs.Total]) -> some View {
        SectionCard(title: title, detail: detail) {
            if totals.isEmpty { Secondary("None in this window.") }
            ForEach(Array(totals.enumerated()), id: \.offset) { _, total in row("\(total.amount.currency) · \(total.count.formatted())", total.amount.formatted()) }
        }
    }

    private func counts(_ title: String, _ counts: [KPIs.Count], _ label: @escaping (String) -> String) -> some View {
        SectionCard(title: title) {
            if counts.isEmpty { Secondary("None.") }
            ForEach(Array(counts.enumerated()), id: \.offset) { _, count in row(label(count.status), count.count.formatted()) }
        }
    }

    private func row(_ label: String, _ value: String) -> some View { ValueRow(label: label, value: value) }
}

/// A label with its figure at the end of the line.
struct ValueRow: View {
    let label: String
    let value: String

    var body: some View {
        ViewThatFits(in: .horizontal) {
            HStack(alignment: .firstTextBaseline) { name; Spacer(minLength: 12); figure }
            VStack(alignment: .leading, spacing: 2) { name; figure }
        }
        .accessibilityElement(children: .combine)
    }

    private var name: some View { Text(label).font(.peBody).foregroundStyle(Color.peTextSecondary) }
    private var figure: some View { Text(value).font(.pe(16, .semibold)).foregroundStyle(Color.peInk).monospacedDigit() }
}
