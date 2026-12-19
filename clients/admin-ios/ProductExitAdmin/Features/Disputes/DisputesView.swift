import AdminCore
import ProductExitKit
import SwiftUI

/// Issues buyers and sellers raised on a deal, oldest first.
struct DisputesView: View {
    let env: AdminEnvironment
    @State private var status: DisputeStatus? = .open

    var body: some View {
        StaffListScreen(
            title: "Disputes", scope: status?.rawValue ?? "all",
            fetch: { [client = env.client, status] in try await DisputesAPI.page(client, status: status, cursor: $1) }
        ) {
            FilterChips(
                label: "Status",
                options: [.init(value: .open, title: "Open"), .init(value: .resolved, title: "Resolved"), .init(value: nil, title: "All")],
                selection: $status
            )
        } row: {
            DisputeRow(dispute: $0)
        }
    }
}

private struct DisputeRow: View {
    let dispute: Dispute

    var body: some View {
        RowLink(.dispute(dispute.id)) {
            VStack(alignment: .leading, spacing: 6) {
                Text(dispute.listingName).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                Text(dispute.reason).font(.peBody).foregroundStyle(Color.peTextSecondary).lineLimit(2)
                Secondary("#\(dispute.dealReference) · \(dispute.amount.short) · \(stage)")
                Secondary("Buyer \(dispute.buyer.displayName) · Seller \(dispute.seller.displayName)")
                FlowLayout {
                    if dispute.status == .resolved {
                        Badge("Resolved \(dispute.resolvedAt?.day ?? "")")
                    } else {
                        Badge(
                            "Opened \(dispute.createdAt.formatted(.relative(presentation: .numeric)))" + (dispute.isOverdue() ? ", over 48h" : ""),
                            tone: dispute.isOverdue() ? .orange : .amber
                        )
                    }
                    Badge("Escrow: \(dispute.escrowStatus?.spaced ?? "none")")
                }
            }
        }
    }

    private var stage: String {
        dispute.dealStatus == "disputed" ? "was \(dispute.statusBeforeDispute.map(DealStatus.label)?.lowercased() ?? "unknown")" : DealStatus.label(dispute.dealStatus)
    }
}
