import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Paid placements, kept apart from the results below. Nothing at all while there are none, or if they can't load,
/// as on the website.
struct FeaturedStrip: View {
    let state: Loadable<[Listing]>
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        if let listings = state.value, !listings.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(FeaturedWording.title)
                        .displayStyle(26)
                        .foregroundStyle(Color.peInk)
                        .accessibilityAddTraits(.isHeader)
                    Text(FeaturedWording.note).font(.peSmall).foregroundStyle(Color.peTextMuted)
                }
                if typeSize.isAccessibilitySize {
                    // Too tall to page through sideways.
                    VStack(spacing: 16) { cards(listings) }
                } else {
                    ScrollView(.horizontal) {
                        LazyHStack(alignment: .top, spacing: 16) {
                            cards(listings).containerRelativeFrame(.horizontal) { width, _ in min(width * 0.86, 420) }
                        }
                        .scrollTargetLayout()
                    }
                    .scrollTargetBehavior(.viewAligned)
                    .scrollIndicators(.hidden)
                    .contentMargins(.horizontal, 0)
                }
            }
        }
    }

    private func cards(_ listings: [Listing]) -> some View {
        ForEach(listings) { listing in
            NavigationLink(value: listing) { ListingCard(listing: listing) }
                .buttonStyle(.card)
                .accessibilityHint("Featured")
        }
    }
}
