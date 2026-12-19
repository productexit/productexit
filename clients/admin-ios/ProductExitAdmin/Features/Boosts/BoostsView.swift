import AdminCore
import ProductExitKit
import SwiftUI

/// Paid ads Product Exit runs for listings, by what they need next.
struct BoostsView: View {
    let env: AdminEnvironment
    var tab = BoostTab.toReview

    var body: some View {
        LoadedList(
            "Boosts", label: "Queue", filters: BoostTab.allCases.map { .init(value: $0, title: $0.title) }, initial: tab, empty: { _ in "No boosts here" },
            load: { [client = env.client] in try await BoostsAPI.list(client, tab: $0) }
        ) { boost, _ in
            RowLink(.boost(boost.id)) {
                VStack(alignment: .leading, spacing: 6) {
                    Text(boost.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                    Secondary("\(boost.packageName) · \(boost.price.short) · \(boost.sellerName)")
                    FlowLayout {
                        BoostStatusBadge(boost: boost)
                        if boost.status == .pendingApproval {
                            Badge(boost.sellerApprovedAt == nil ? "Seller not approved yet" : "Seller approved", tone: boost.sellerApprovedAt == nil ? .neutral : .green)
                            Badge(boost.staffApprovedAt == nil ? "Staff to approve" : "Staff approved", tone: boost.staffApprovedAt == nil ? .amber : .green)
                        }
                        if let owed = boost.refundOwed { Badge("Refund \(owed.short)", tone: .orange) }
                    }
                    Text(boost.startsAt.map { start in start.day + (boost.endsAt.map { " to \($0.day)" } ?? "") } ?? "Bought \(boost.createdAt.day)")
                        .font(.peCaption).foregroundStyle(Color.peTextMuted)
                }
            }
        }
    }
}

struct BoostStatusBadge: View {
    let boost: Boost

    var body: some View {
        Badge(boost.status.label + (boost.pauseReason.isEmpty ? "" : " (\(boost.pauseReason.spaced))"), tone: tone)
    }

    private var tone: Badge.Tone {
        switch boost.status {
        case .running: .green
        case .pendingApproval, .changesRequested, .approved, .scheduled, .paused: .amber
        case .rejected, .needsRefund: .orange
        case .completed, .cancelled, .unknown: .neutral
        }
    }
}
