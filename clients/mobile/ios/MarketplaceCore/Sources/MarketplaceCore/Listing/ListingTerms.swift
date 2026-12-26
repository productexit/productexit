import Foundation
import ProductExitKit

// The terms of a sale, the checks Product Exit ran, and the seller.

extension ListingSections {
    // MARK: Terms, checks and the seller

    public struct Terms: Hashable, Sendable {
        public let escrow: String
        public let handover: String?

        init(_ d: ListingDetail) {
            escrow = "Your payment is held in escrow. It's released to the seller only after every handover item is confirmed "
                + "and your \(d.inspectionDays)-day inspection window ends."
            let parts = [
                d.supportDays.map { $0 == 0 ? "no post-sale support" : "\($0) days of support" },
                d.nonCompeteMonths.map { $0 == 0 ? "no non-compete" : "a \($0)-month non-compete" },
            ].compactMap { $0 }
            handover = parts.isEmpty ? nil
                : "Handover contract: \(parts.joined(separator: " and ")). You and the seller both sign it when an offer is accepted."
        }
    }

    public struct Verification: Hashable, Sendable {
        public let checks: [Check]
        /// Shown when there are none.
        public let empty: String

        public struct Check: Hashable, Sendable, Identifiable {
            public let title: String
            public let detail: String
            public var id: String { title }
        }

        init(_ d: ListingDetail) {
            let isChannel = d.type == .socialChannel
            // A channel's revenue review isn't one of these: the channel's own section says what it was.
            empty = isChannel ? "We haven't checked the seller's identity or background."
                : "No checks completed yet. Figures are self-reported."
            var checks = d.verifications.filter { $0.status == .passed && !(isChannel && $0.kind == .revenue) }.compactMap { v -> Check? in
                let title: String? = switch v.kind {
                case .revenue: "Revenue verified"
                case .codeScan: "Code scan passed"
                case .domain: "Domain ownership confirmed"
                case .traffic: "Traffic verified"
                case .unknown: nil
                }
                return title.map { Check(title: $0, detail: v.detail) }
            }
            if d.seller.backgroundClear { checks.append(Check(title: "Background check clear", detail: "Checked with Checkr")) }
            if d.seller.identityVerified {
                checks.append(Check(title: "Seller identity verified", detail: "Government ID and selfie, checked with Stripe Identity"))
            }
            self.checks = checks
        }
    }

    public struct SellerCard: Hashable, Sendable {
        public let id: String
        public let name: String
        /// False while the NDA hides who they are: there is no profile to open.
        public let opensProfile: Bool
        /// "Backend engineer · member since 2026".
        public let subtitle: String
        /// "4.5 (3 reviews)", or "No reviews yet".
        public let rating: String
        public let identityVerified: Bool
        public let backgroundClear: Bool
        public let avatarPath: String
        public let facts: [Figure]

        init(_ d: ListingDetail, format: Format) {
            let s = d.seller
            id = s.id
            name = s.displayName
            opensProfile = s.nameHidden != true
            let year = Calendar(identifier: .gregorian).component(.year, from: s.memberSince)
            subtitle = [s.headline, "member since \(year)"].filter { !$0.isEmpty }.joined(separator: " · ")
            rating = s.nameHidden == true ? "Name and reviews are shared once the seller approves your NDA."
                : RatingText.summary(average: s.ratingAverage, count: s.ratingCount, locale: format.locale)
            identityVerified = s.identityVerified
            backgroundClear = s.backgroundClear
            avatarPath = s.avatarUrl
            facts = [
                ("Products sold", format.count(s.productsSold)),
                d.supportDays.map { ("Post-sale support", "\($0) days") },
                d.nonCompeteMonths.map { ("Non-compete", $0 == 0 ? "None" : "\($0) months") },
            ].compactMap { $0 }.map { Figure(label: $0.0, value: $0.1, selfReported: false) }
        }
    }
}

/// Someone's reviews in a line, for the seller card and the buyer card alike.
enum RatingText {
    /// "4.5 (3 reviews)", or "No reviews yet". Rounded as the website's `toFixed(1)`: 4.25 is 4.3.
    static func summary(average: Double?, count: Int, locale: Locale) -> String {
        guard let average, count > 0 else { return "No reviews yet" }
        let stars = JSNumber.fixed(average, digits: 1).replacing(".", with: locale.decimalSeparator ?? ".")
        return "\(stars) (\(count) \(count == 1 ? "review" : "reviews"))"
    }
}
