import Foundation
import ProductExitKit

/// The API's `ListingDetail`: one listing's own page. Only the fields a screen uses, checked against
/// `server/api/openapi.yaml`. The server has already removed whatever an NDA hides from this visitor, and
/// decided what they may see before the listing's public date: nothing here is masked or hidden by the app.
public struct ListingDetail: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    /// The canonical address on the website, `/listings/<slug>-<shortId>`.
    public let path: String
    public let status: ListingStatus
    /// "Confidential listing" while an NDA hides it.
    public let name: String
    /// A path on the API host. Empty when there is none, or the NDA hides it.
    public let logoUrl: String
    public let images: [Image]
    public let video: Video?
    public let socials: [Social]
    public let links: [Link]
    public let tagline: String
    public let description: String
    public let saleReason: String
    public let category: String
    public let billingModel: BillingModel
    public let stage: ListingStage
    public let techStack: [String]
    /// The fixed price, or the auction's starting bid.
    public let askingPriceCents: Int64
    public let auction: AuctionDetail?
    public let currency: String
    /// Approximate, and only when the request named a currency. For an auction, the current bid.
    public let displayPriceCents: Int64?
    public let displayCurrency: String?
    public let publishedAt: Date
    /// When it opens to everyone. Nil once it has.
    public let earlyAccessUntil: Date?
    public let plan: ListingPlan
    /// The visitor is a Pro buyer.
    public let proViewer: Bool
    public let ageMonths: Int
    public let metrics: Metrics
    /// Oldest first. Up to 12 months, or every month for a Pro buyer.
    public let mrrHistory: [MRRPoint]
    public let saasMetrics: [SaaSMetric]
    public let mrrCaveats: [MRRCaveat]
    public let traction: [TractionSignal]
    public let traffic: VerifiedTraffic?
    public let verifications: [Verification]
    public let inclusions: [String]
    public let tech: Tech
    public let seller: Seller
    public let supportDays: Int?
    public let nonCompeteMonths: Int?
    public let inspectionDays: Int
    /// How the seller will sell it. An offer may name a share sale only when it is here.
    public let saleTypesAccepted: [SaleType]
    /// Nil when signed out.
    public let viewer: Viewer?
    /// Nil when the listing needs no NDA.
    public let nda: NDA?
    /// What the seller asks of buyers. `ListingRequirements` says it in words.
    public let buyerRequirements: ListingBuyerRequirements
    /// A signed letter of intent still has exclusivity left. The status stays `underOffer`.
    public let underLoi: Bool
    public let domainUnverified: Bool
    private let assetType: AssetType?
    /// Set only for a social channel.
    public let channel: ListingChannel?

    /// What is being sold. Unknown from a server that doesn't say.
    public var type: AssetType { assetType ?? .unknown }

    public struct Image: Decodable, Hashable, Sendable, Identifiable {
        public let id: String
        /// A path on the API host.
        public let url: String
    }

    public struct Video: Decodable, Hashable, Sendable {
        public let provider: VideoProvider
        /// The watch page on the provider's own site.
        public let url: String
    }

    public struct Social: Decodable, Hashable, Sendable {
        public let platform: SocialPlatform
        public let url: String
    }

    public struct Link: Decodable, Hashable, Sendable {
        public let label: String
        public let url: String
    }

    public struct Metrics: Decodable, Hashable, Sendable {
        public let mrrCents: Int64?
        public let trailingRevenueCents: Int64?
        public let payingCustomers: Int?
        public let churnBps: Int?
        public let nrrBps: Int?
        public let monthlyCostsCents: Int64?
        public let revenueSource: RevenueSource
        public let revenueSyncedAt: Date?
        /// Set once the connector was disconnected: the verified figures stop here.
        public let revenueVerifiedUntil: Date?
    }

    public struct MRRPoint: Decodable, Hashable, Sendable {
        /// The month, as `2026-01-01`.
        public let period: String
        public let mrrCents: Int64
        /// A connector supplied this month.
        public let verified: Bool
        public let revenueCents: Int64
        /// Null when the source can't tell.
        public let newMrrCents: Int64?
        public let expansionMrrCents: Int64?
        public let contractionMrrCents: Int64?
        public let churnedMrrCents: Int64?
    }

    public struct SaaSMetric: Decodable, Hashable, Sendable {
        public let key: SaaSMetricKey
        public let unit: Unit
        public let value: Int64
        public let source: Source
        /// Defined but can't be computed, such as LTV with no churn.
        public let na: Bool

        public enum Unit: String, ServerEnum { case bps, cents, unknown }
        public enum Source: String, ServerEnum { case verified, selfReported = "self_reported", partial, unknown }
    }

    public struct MRRCaveat: Decodable, Hashable, Sendable {
        public let source: RevenueSource
        public let codes: [Code]
        /// The connector's own note. Empty when there is none.
        public let note: String

        public enum Code: String, ServerEnum {
            case rebuiltFromCurrentSubscriptions = "rebuilt_from_current_subscriptions"
            case discountsNotSubtracted = "discounts_not_subtracted"
            case currentVariantPrices = "current_variant_prices"
            case unknown
        }
    }

    public struct VerifiedTraffic: Decodable, Hashable, Sendable {
        public let source: TrafficSource
        /// Oldest first. The last may be the current month, so far.
        public let months: [TrafficMonth]
        public let syncedAt: Date?
        /// Set after a disconnect: the verified figures stop here.
        public let verifiedUntil: Date?

        public enum TrafficSource: String, ServerEnum { case plausible, unknown }
    }

    public struct TrafficMonth: Decodable, Hashable, Sendable {
        public let period: Date
        public let visitors: Int64
        public let pageviews: Int64
    }

    public struct Verification: Decodable, Hashable, Sendable {
        public let kind: Kind
        public let status: Status
        public let detail: String

        public enum Kind: String, ServerEnum { case revenue, codeScan = "code_scan", domain, traffic, unknown }
        public enum Status: String, ServerEnum { case pending, passed, failed, unknown }
    }

    public struct Tech: Decodable, Hashable, Sendable {
        public let commitCount: Int?
        public let testCoverageBps: Int?
        public let codeScanPassed: Bool
        public let languages: [Language]
        public let services: [Service]
        /// Read from GitHub. Nil until a repository is linked, and while an NDA hides the tech section.
        public let code: Code?

        public struct Service: Decodable, Hashable, Sendable {
            public let layer: String
            public let service: String
            public let transfersAs: String
            public let monthlyCostCents: Int64?
            /// Such as "% of volume", when there is no fixed cost.
            public let costNote: String
        }

        public struct Code: Decodable, Hashable, Sendable {
            public let verified: Bool
            public let languages: [Language]
            public let commits30d: Int
            public let commits90d: Int
            public let lastCommitAt: Date?
            public let contributors: Int
            public let repoAgeMonths: Int
            public let openIssues: Int
            /// Estimated from the size of the code, not counted.
            public let approxLines: Int64
            public let ciConfigured: Bool
            /// Only those the seller chose to show.
            public let repoNames: [String]
        }
    }

    public struct Language: Decodable, Hashable, Sendable {
        public let name: String
        public let shareBps: Int
    }

    public struct Seller: Decodable, Hashable, Sendable {
        public let id: String
        public let displayName: String
        /// The NDA hides who they are: `id` is then the listing's and opens no profile.
        public let nameHidden: Bool?
        public let headline: String
        public let memberSince: Date
        public let productsSold: Int
        public let identityVerified: Bool
        public let backgroundClear: Bool
        /// A path on the API host. Empty when they have no photo.
        public let avatarUrl: String
        public let ratingAverage: Double?
        public let ratingCount: Int
    }

    /// The signed-in visitor's own state on this listing.
    public struct Viewer: Decodable, Hashable, Sendable {
        public let isSeller: Bool
        public let watching: Bool
        /// The seller's Studio product. Only set for the seller.
        public let productId: String?
        public let pendingOffer: PendingOffer?
        /// Their deal on this listing, while one is open.
        public let dealId: String?
    }

    /// The visitor's open offer: the latest proposal in its thread.
    public struct PendingOffer: Decodable, Hashable, Sendable {
        public let id: String
        public let amountCents: Int64
        /// Who must answer it.
        public let awaiting: OfferSide
        public let message: String
        public let expiresAt: Date?
        /// What the proposal asks for. Nil keeps the platform's inspection period and the listing's support.
        public let inspectionDays: Int?
        public let supportDays: Int?
        public let termsNote: String
    }

    public struct NDA: Decodable, Hashable, Sendable {
        public let kind: Kind
        /// What it hides until the visitor is unlocked.
        public let hidden: [NDASection]
        /// They see everything: the seller, an approved signer, or someone in a deal on it.
        public let unlocked: Bool
        public let status: Status

        public enum Kind: String, ServerEnum { case builtin, custom, unknown }
        public enum Status: String, ServerEnum { case unsigned = "none", pending, approved, declined, unknown }
    }
}

public enum ListingStatus: String, ServerEnum {
    case published, underOffer = "under_offer", ended, sold, withdrawn, removed, unknown
}

public enum ListingPlan: String, ServerEnum { case basic, plus, premium, unknown }

public enum RevenueSource: String, ServerEnum {
    case unset = "", selfReported = "self_reported", stripe, paddle, lemonSqueezy = "lemon_squeezy"
    case dodoPayments = "dodo_payments", unknown
}

public enum VideoProvider: String, ServerEnum { case youtube, vimeo, loom, unknown }

public enum SocialPlatform: String, ServerEnum { case github, x, instagram, facebook, tiktok, youtube, unknown }

public enum OfferSide: String, ServerEnum { case buyer, seller, unknown }

public enum NDASection: String, ServerEnum { case identity, seller, description, financials, traction, media, tech, unknown }

public enum SaaSMetricKey: String, ServerEnum {
    case growth3m = "growth_3m", growth6m = "growth_6m", growth12m = "growth_12m", grossChurn = "gross_churn", nrr
    case logoChurn = "logo_churn", arpu, ltv, cac, annualProfit = "annual_profit", profitMargin = "profit_margin"
    case topCustomer = "top_customer", top10Customers = "top10_customers", unknown
}

/// The API's `AuctionDetail`. The reserve price itself is never sent to buyers.
public struct AuctionDetail: Decodable, Hashable, Sendable {
    public let startingBidCents: Int64
    public let currentBidCents: Int64?
    public let bidCount: Int
    public let endsAt: Date?
    public let reserveMet: Bool
    /// Taking bids now.
    public let open: Bool
    public let minNextBidCents: Int64
    /// Highest first, up to 20.
    public let bids: [Bid]
    public let viewerStatus: ViewerStatus

    public struct Bid: Decodable, Hashable, Sendable {
        /// Such as "Bidder 2".
        public let alias: String
        public let amountCents: Int64
        public let createdAt: Date
        public let isViewer: Bool
    }

    public enum ViewerStatus: String, ServerEnum { case notBidding = "none", leading, outbid, unknown }
}

struct ListingDetailEnvelope: Decodable {
    let listing: ListingDetail
}
