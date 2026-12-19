import AdminCore
import ProductExitKit
import SwiftUI

/// Every listing in every state.
struct ListingsView: View {
    let env: AdminEnvironment
    var filter = ListingFilter()

    var body: some View {
        StaffListScreen(
            title: "Listings", prompt: "Product, seller, email, or listing id",
            count: { "\($0.formatted()) listings" },
            fetch: { [client = env.client, filter] in try await StaffListingsAPI.page(client, filter: filter, text: $0, cursor: $1) },
            row: ListingRow.init
        )
    }
}

private struct ListingRow: View {
    let listing: StaffListing

    init(_ listing: StaffListing) { self.listing = listing }

    var body: some View {
        let when = listing.when
        VStack(alignment: .leading, spacing: 6) {
            Text(listing.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            Text("by \(listing.sellerName)").font(.peSmall).foregroundStyle(Color.peTextSecondary)
            Text(listing.price.formatted(trimZeroFraction: true)).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            FlowLayout {
                Badge(listing.status.label, tone: tone)
                if listing.listingType == .auction { Badge("Auction") }
                if listing.offerCount > 0 { Badge(listing.offerCount == 1 ? "1 offer" : "\(listing.offerCount) offers", tone: .brand) }
                if listing.openFlags > 0 { Badge(listing.openFlags == 1 ? "1 flag" : "\(listing.openFlags) flags", tone: .orange, systemImage: "flag.fill") }
            }
            Text("\(when.label) \(when.date.formatted(date: .abbreviated, time: .omitted))")
                .font(.peSmall).foregroundStyle(Color.peTextMuted)
        }
    }

    private var tone: Badge.Tone {
        switch listing.status {
        case .published: .green
        case .pendingReview, .underOffer: .amber
        case .removed: .orange
        case .sold: .ink
        case .draft, .ended, .withdrawn, .unknown: .neutral
        }
    }
}
