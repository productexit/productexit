import MarketplaceCore
import ProductExitKit
import SwiftUI

/// A card that opens its listing, with the watch heart in its top corner, as on the website. The heart sits over the
/// link rather than inside it, so tapping it never opens the listing, and VoiceOver reaches it after the card.
struct WatchableListingCard<Value: Hashable>: View {
    let listing: Listing
    /// What the link pushes: a `ListingRoute`, or in Browse's featured strip the `Listing` itself.
    let value: Value

    var body: some View {
        ZStack(alignment: .topTrailing) {
            NavigationLink(value: value) { ListingCard(listing: listing, roomForHeart: true) }
                .buttonStyle(.card)
            WatchHeart(listingID: listing.id, name: listing.name)
                .padding(.top, 8)
                .padding(.trailing, 8)
        }
    }
}

/// Follows the web's `listing-card.tsx`.
struct ListingCard: View {
    let listing: Listing
    /// The top corner is kept free for a `WatchHeart` laid over the card.
    var roomForHeart = false
    /// The heart's frame less the card's padding, growing with it.
    @ScaledMetric(relativeTo: .title2) private var heartReserve = 36.0

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            CardHeader(listing: listing).padding(.trailing, roomForHeart ? heartReserve : 0)
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 12) {
                    ProductLogo(listing: listing)
                    Text(listing.name).headingStyle(24).foregroundStyle(Color.peInk)
                }
                Text(listing.tagline)
                    .font(.peBody)
                    .foregroundStyle(Color.peTextSecondary)
                    .lineSpacing(3)
                    .lineLimit(3)
            }
            MetricTray(listing: listing)
            let techStack = ListingPresentation(listing).techStack
            if !techStack.isEmpty { TechTags(names: Array(techStack.prefix(3))) }
            Hairline()
            HStack(alignment: .bottom) {
                ListingPrice(listing: listing)
                Spacer(minLength: 12)
                HStack(spacing: 4) {
                    Text("View listing")
                    Image(systemName: "arrow.right").imageScale(.small)
                }
                .font(.pe(14, .semibold, relativeTo: .subheadline))
                .foregroundStyle(Color.brand)
                .padding(.bottom, 4)
                .fixedSize()
                .accessibilityHidden(true)
            }
        }
        .multilineTextAlignment(.leading)
        .card()
        .accessibilityElement(children: .combine)
    }
}

/// Type and category on the left and stage on the right, as on the web. The listing's own screen has every badge.
private struct CardHeader: View {
    let listing: Listing

    var body: some View {
        let shown = ListingPresentation(listing)
        let badges = shown.badges.filter { $0 != .codeScanned }
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                CategoryLabel(text: [shown.type, shown.category].compactMap(\.self).joined(separator: " · "))
                Spacer(minLength: 8)
                StageBadge(listing: listing)
            }
            if !badges.isEmpty {
                FlowLayout {
                    ForEach(badges, id: \.self) { Badge($0.label, tone: $0.tone, systemImage: $0.systemImage) }
                }
            }
        }
    }
}

private struct CategoryLabel: View {
    let text: String

    var body: some View {
        Text(text)
            .font(.peMono(12, relativeTo: .caption))
            .foregroundStyle(Color.peTextMuted)
            .padding(.vertical, 3)
    }
}

private struct StageBadge: View {
    let listing: Listing

    var body: some View {
        if let stage = ListingPresentation(listing).stage {
            Badge(stage, tone: listing.stage == .postRevenue ? .brand : .orange)
        }
    }
}

// The parts are shared with the listing's own page.

extension ListingPresentation.Badge {
    var tone: Badge.Tone {
        switch self {
        case .featured: .amber
        case .auction: .ink
        case .nda: .orange
        case .earlyAccess: .amber
        case .verifiedRevenue, .codeScanned: .green
        case .unverifiedDomain: .neutral
        }
    }

    var systemImage: String? {
        switch self {
        case .featured, .auction, .earlyAccess, .unverifiedDomain: nil
        case .nda: "lock"
        case .verifiedRevenue: "checkmark.seal"
        case .codeScanned: "checkmark.shield"
        }
    }
}

/// The three figures on a card.
private struct MetricTray: View {
    let listing: Listing
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        let layout = typeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 10)) : AnyLayout(HStackLayout(alignment: .top, spacing: 12))
        layout {
            ForEach(ListingPresentation(listing).metrics) { metric in
                VStack(alignment: .leading, spacing: 4) {
                    Text(metric.label).font(.peCaption).foregroundStyle(Color.peTextMuted).lineLimit(1)
                    Text(metric.value ?? "—")
                        .font(.peMono(15, .medium))
                        .foregroundStyle(Color.peInk)
                        .lineLimit(1)
                        .minimumScaleFactor(0.7)
                        .accessibilityLabel(metric.value ?? "Not shown")
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .background(Color.peInset, in: .rect(cornerRadius: 12))
    }
}

struct TechTags: View {
    let names: [String]

    var body: some View {
        FlowLayout {
            ForEach(Array(names.enumerated()), id: \.offset) { Tag($0.element) }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Built with \(names.joined(separator: ", "))")
    }
}

struct ListingPrice: View {
    let listing: Listing
    var size = 26.0

    var body: some View {
        let shown = ListingPresentation(listing)
        let price = shown.price
        VStack(alignment: .leading, spacing: 2) {
            Text(price.label).font(.peCaption).foregroundStyle(Color.peTextMuted)
            Text(price.amount).displayStyle(size).foregroundStyle(Color.peInk)
            if let approximate = price.approximate {
                Text(approximate)
                    .font(.peCaption)
                    .foregroundStyle(Color.peTextMuted)
                    .accessibilityLabel(approximate.replacing("≈", with: "About"))
            }
            if listing.auction != nil {
                TimelineView(.periodic(from: .now, by: 30)) { context in
                    if let status = shown.auctionStatus(now: context.date) {
                        Text(status)
                            .font(.peCaption)
                            .foregroundStyle(Color.peTextSecondary)
                            .accessibilityLabel(shown.auctionStatus(now: context.date, spoken: true) ?? status)
                    }
                }
            }
        }
    }
}

/// The logo, or the name's first letter on an ink tile. Decorative: the name is always beside it.
struct ProductLogo: View {
    private let name: String
    private let logoPath: String
    @Environment(\.apiBaseURL) private var baseURL
    @ScaledMetric private var size: CGFloat

    init(listing: Listing, size: CGFloat = 40) {
        self.init(name: listing.name, logoPath: listing.logoUrl, size: size)
    }

    /// - Parameter logoPath: as the API sends it. Empty when there is none, or an NDA hides it.
    init(name: String, logoPath: String, size: CGFloat = 40) {
        self.name = name
        self.logoPath = logoPath
        _size = ScaledMetric(wrappedValue: size)
    }

    var body: some View {
        Group {
            if let url = ImageAddress.url(logoPath, base: baseURL) {
                AsyncImage(url: url) { phase in
                    if let image = phase.image {
                        image.resizable().scaledToFit().background(.white)
                    } else {
                        letter
                    }
                }
            } else {
                letter
            }
        }
        .frame(width: size, height: size)
        .clipShape(.rect(cornerRadius: size * 0.28))
        .overlay { RoundedRectangle(cornerRadius: size * 0.28).strokeBorder(Color.peBorder) }
        .accessibilityHidden(true)
    }

    private var letter: some View {
        Text(name.prefix(1).uppercased())
            .font(.custom("PEInter-ExtraBold", fixedSize: size * 0.45))
            .foregroundStyle(Color.peHeroAccent)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color.peHero)
    }
}
