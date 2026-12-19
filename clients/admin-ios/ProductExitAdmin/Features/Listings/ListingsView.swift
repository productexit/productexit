import AdminCore
import ProductExitKit
import SwiftUI

/// Every listing in every state, under the seller's own names.
struct ListingsView: View {
    let env: AdminEnvironment
    private let text: String
    @State private var filter: ListingFilter

    init(env: AdminEnvironment, filter: ListingFilter = ListingFilter(), text: String = "") {
        self.env = env
        self.text = text
        _filter = State(initialValue: filter)
    }

    private static let statuses: [ListingStatus] = [.pendingReview, .published, .underOffer, .draft, .ended, .sold, .withdrawn, .removed]

    var body: some View {
        StaffListScreen(
            title: "Listings", prompt: "Product, seller, email, or listing id", text: text,
            scope: "\(filter.status?.rawValue ?? "any") \(filter.flagged)",
            fetch: { [client = env.client, filter] in try await StaffListingsAPI.page(client, filter: filter, text: $0, cursor: $1) }
        ) {
            FilterChips(
                label: "Filter listings",
                options: [.init(value: ListingFilter(), title: "All"), .init(value: ListingFilter(flagged: true), title: "Flagged")]
                    + Self.statuses.map { .init(value: ListingFilter(status: $0), title: $0.label) },
                selection: $filter
            )
        } row: {
            ListingRow(listing: $0)
        }
    }
}

struct ListingRow: View {
    let listing: StaffListing

    var body: some View {
        let when = listing.when
        RowLink(.listing(listing.id)) {
            VStack(alignment: .leading, spacing: 6) {
                Text(listing.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                Text("\(listing.price.short) · by \(listing.sellerName)").font(.peSmall).foregroundStyle(Color.peTextSecondary)
                FlowLayout {
                    ListingStatusBadge(status: listing.status)
                    if listing.listingType == .auction { Badge("Auction") }
                    if listing.offerCount > 0 { Badge(listing.offerCount == 1 ? "1 offer" : "\(listing.offerCount) offers", tone: .brand) }
                    if listing.openFlags > 0 { Badge(listing.openFlags == 1 ? "1 flag" : "\(listing.openFlags) flags", tone: .orange, systemImage: "flag.fill") }
                }
                Text("\(when.label) \(when.date.day)" + (listing.verifications.isEmpty ? "" : " · verified: \(listing.verifications.joined(separator: ", "))"))
                    .font(.peCaption).foregroundStyle(Color.peTextMuted)
            }
        }
    }
}

struct ListingStatusBadge: View {
    let status: ListingStatus

    var body: some View {
        Badge(status.label, tone: tone)
    }

    private var tone: Badge.Tone {
        switch status {
        case .published: .green
        case .pendingReview, .underOffer: .amber
        case .removed: .orange
        case .sold: .ink
        case .draft, .ended, .withdrawn, .unknown: .neutral
        }
    }
}
