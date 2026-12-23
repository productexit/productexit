import Foundation
import ProductExitKit

/// What a listing's card says. Wording follows the web's `listing-card.tsx`.
public struct ListingPresentation: Sendable {
    public struct Price: Equatable, Sendable {
        public let label: String
        public let amount: String
        /// The price in the person's own currency, marked as approximate.
        public let approximate: String?
    }

    public struct Metric: Equatable, Sendable, Identifiable {
        public let label: String
        /// Nil when there is none, or the NDA hides it: the app can't tell which.
        public let value: String?
        public var id: String { label }
    }

    public enum Badge: Hashable, Sendable {
        case featured, auction, nda, earlyAccess, verifiedRevenue, codeScanned, unverifiedDomain

        public var label: String {
            switch self {
            case .featured: "Featured"
            case .auction: "Auction"
            case .nda: "NDA"
            case .earlyAccess: "Early access"
            case .verifiedRevenue: "Verified revenue"
            case .codeScanned: "Code scan passed"
            case .unverifiedDomain: "Unverified domain"
            }
        }
    }

    private let listing: Listing
    private let locale: Locale

    public init(_ listing: Listing, locale: Locale = .current) {
        self.listing = listing
        self.locale = locale
    }

    /// "food_and_beverage" is "Food & beverage". Works for categories added later.
    public var category: String { CategoryName.label(listing.category) }

    /// "Mobile app". Nil for a web app, which is what most listings are, and for a type this app doesn't know.
    public var type: String? { listing.type.listingLabel }

    /// What it is built with. A channel isn't software.
    public var techStack: [String] { listing.type == .socialChannel ? [] : listing.techStack }

    public var stage: String? {
        listing.stage.label
    }

    public var price: Price {
        let (label, cents): (String, Int64) = switch listing.auction {
        case nil: ("Asking price", listing.askingPriceCents)
        case let auction?: if let bid = auction.currentBidCents { ("Current bid", bid) } else { ("Starting bid", auction.startingBidCents) }
        }
        var approximate: String?
        if let cents = listing.displayPriceCents, let currency = listing.displayCurrency,
           !currency.isEmpty, currency != listing.currency {
            approximate = Money(cents: cents, currency: currency).formattedApproximate(locale: locale)
        }
        return Price(label: label, amount: money(cents), approximate: approximate)
    }

    /// "3 bids · 2d 4h left · Reserve met". Nil when it isn't an auction.
    /// - Parameter spoken: full words, for VoiceOver.
    public func auctionStatus(now: Date, spoken: Bool = false) -> String? {
        guard let auction = listing.auction else { return nil }
        var parts = [auction.bidCount == 1 ? "1 bid" : "\(auction.bidCount.formatted(.number.locale(locale))) bids"]
        if let endsAt = auction.endsAt { parts.append(AuctionCountdown.timeLeft(until: endsAt, now: now, spoken: spoken)) }
        if auction.reserveMet { parts.append("Reserve met") }
        return parts.joined(separator: spoken ? ", " : " · ")
    }

    /// Revenue once there is some, traction before that. A channel's audience and revenue, which is never MRR.
    public var metrics: [Metric] {
        if listing.type == .socialChannel {
            let count = { (value: Int64) in value.formatted(.number.locale(locale)) }
            return [
                Metric(label: "Subscribers", value: listing.channel?.subscribers.map(count)),
                Metric(label: "Monthly views", value: listing.channel?.monthlyViews.map(count)),
                Metric(label: "Monthly revenue", value: listing.channel?.monthlyRevenueCents.map(money)),
            ]
        }
        let age = Metric(label: "Age", value: listing.ageMonths < 1 ? "<1 mo" : "\(listing.ageMonths) mo")
        switch listing.stage {
        case .postRevenue:
            return [
                Metric(label: "MRR", value: listing.mrrCents.map(money)),
                Metric(label: "Customers", value: listing.payingCustomers.map { $0.formatted(.number.locale(locale)) }),
                age,
            ]
        case .preRevenue, .unknown:
            // Two signals with one label would share an id.
            var seen: Set = ["Age"]
            let signals = listing.traction.filter { seen.insert($0.label).inserted }.prefix(2)
            return signals.map { Metric(label: $0.label, value: $0.value.formatted(.number.locale(locale))) } + [age]
        }
    }

    public var badges: [Badge] {
        var badges: [Badge] = []
        if listing.isFeatured { badges.append(.featured) }
        if listing.auction != nil { badges.append(.auction) }
        if listing.ndaRequired { badges.append(.nda) }
        if listing.earlyAccess { badges.append(.earlyAccess) }
        // Checks on software: a channel has none of them, and its revenue is never called verified.
        guard listing.type != .socialChannel else { return badges }
        if listing.revenueVerified { badges.append(.verifiedRevenue) }
        if listing.codeScanPassed { badges.append(.codeScanned) }
        if listing.domainUnverified { badges.append(.unverifiedDomain) }
        return badges
    }

    /// The logo's address: a path on the API host, or a full https one.
    public func logoURL(base: URL) -> URL? { ImageAddress.url(listing.logoUrl, base: base) }

    private func money(_ cents: Int64) -> String {
        Money(cents: cents, currency: listing.currency).formatted(trimZeroFraction: true, locale: locale)
    }
}

/// How long an auction has left, the same on a card and on the listing's page.
enum AuctionCountdown {
    static func timeLeft(until end: Date, now: Date, spoken: Bool) -> String {
        let seconds = Int(end.timeIntervalSince(now))
        if seconds <= 0 { return "Ended" }
        if seconds < 60 { return spoken ? "less than a minute left" : "<1m left" }
        let days = seconds / 86_400, hours = seconds % 86_400 / 3600, minutes = seconds % 3600 / 60
        let parts = days > 0 ? [(days, "day"), (hours, "hour")]
            : hours > 0 ? [(hours, "hour"), (minutes, "minute")] : [(minutes, "minute")]
        let text = parts.map { count, unit in
            spoken ? "\(count) \(unit)\(count == 1 ? "" : "s")" : "\(count)\(unit.prefix(1))"
        }
        return text.joined(separator: " ") + " left"
    }
}

/// Where an image the API names is: logos, gallery images and photos.
public enum ImageAddress {
    /// A path on the API host, or a full https address. Nil for anything else, such as an empty one.
    public static func url(_ text: String, base: URL) -> URL? {
        if text.hasPrefix("/"), !text.hasPrefix("//") { return URL(string: text, relativeTo: base)?.absoluteURL }
        guard let url = URL(string: text), url.scheme == "https" else { return nil }
        return url
    }
}
