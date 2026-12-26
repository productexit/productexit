import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Who is selling, as their public profile has it. Tapping it opens the profile,
/// unless the NDA hides who they are.
struct SellerCard: View {
    let seller: ListingSections.SellerCard
    let openProfile: () -> Void
    @Environment(\.apiBaseURL) private var baseURL
    @ScaledMetric private var avatarSize = 48.0

    var body: some View {
        if seller.opensProfile {
            Button(action: openProfile) { content }
                .buttonStyle(.card)
                .accessibilityElement(children: .combine)
                .accessibilityHint("Opens their profile")
        } else {
            content.accessibilityElement(children: .combine)
        }
    }

    private var content: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack(alignment: .top, spacing: 14) {
                avatar
                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 6) {
                        Text(seller.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                        if seller.identityVerified {
                            Image(systemName: "checkmark.seal.fill").foregroundStyle(Color.brand).accessibilityLabel("Identity verified")
                        }
                        if seller.backgroundClear {
                            Image(systemName: "checkmark.shield.fill").foregroundStyle(Color.peSuccess).accessibilityLabel("Background check clear")
                        }
                    }
                    Text(seller.subtitle).font(.peSmall).foregroundStyle(Color.peTextMuted).fixedSize(horizontal: false, vertical: true)
                    Text(seller.rating).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 0)
                if seller.opensProfile {
                    Image(systemName: "chevron.right").foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
                }
            }
            FlowLayout(spacing: 24) {
                ForEach(seller.facts) { fact in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(fact.label).font(.peSmall).foregroundStyle(Color.peTextMuted)
                        Text(fact.value).font(.peMono(16)).foregroundStyle(Color.peInk)
                    }
                }
            }
        }
        .multilineTextAlignment(.leading)
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }

    @ViewBuilder
    private var avatar: some View {
        if let url = ImageAddress.url(seller.avatarPath, base: baseURL) {
            AsyncImage(url: url) { phase in
                if let image = phase.image { image.resizable().scaledToFill() } else { InitialsAvatar(seller.name, size: avatarSize) }
            }
            .frame(width: avatarSize, height: avatarSize)
            .clipShape(.circle)
            .accessibilityHidden(true)
        } else {
            InitialsAvatar(seller.name, size: avatarSize).accessibilityHidden(true)
        }
    }
}
