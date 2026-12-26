package com.productexit.app.feature.listing

import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.feature.offers.OfferSide
import com.productexit.app.feature.offers.SaleType
import com.productexit.app.model.AssetType
import com.productexit.app.model.Category
import com.productexit.app.model.ListingChannel
import com.productexit.app.model.ListingType
import com.productexit.app.model.Stage
import com.productexit.app.model.Traction
import java.time.Instant
import kotlinx.serialization.Serializable

/** The API's `ListingDetail`. The server has already taken out whatever an NDA hides from this person. */
@Serializable
data class ListingDetail(
    val id: String,
    /** Its page's address on the website, such as `/listings/saas-business-1a2b3c4d`. */
    val path: String,
    val status: ListingStatus,
    val name: String,
    val logoUrl: String = "",
    val images: List<Image> = emptyList(),
    val video: Video? = null,
    val socials: List<Social> = emptyList(),
    val links: List<Link> = emptyList(),
    val tagline: String = "",
    val description: String = "",
    val saleReason: String = "",
    val category: Category,
    val billingModel: String = "",
    val stage: Stage,
    val techStack: List<String> = emptyList(),
    val listingType: ListingType,
    val askingPriceCents: Long,
    val saleTypesAccepted: List<SaleType> = emptyList(),
    val auction: AuctionDetail? = null,
    val currency: String,
    val displayPriceCents: Long? = null,
    val displayCurrency: String? = null,
    @Serializable(with = InstantSerializer::class) val publishedAt: Instant,
    @Serializable(with = InstantSerializer::class) val earlyAccessUntil: Instant? = null,
    val plan: String = "",
    val proViewer: Boolean = false,
    val ageMonths: Int = 0,
    val metrics: Metrics = Metrics(),
    val mrrHistory: List<MrrPoint> = emptyList(),
    val saasMetrics: List<SaasMetric> = emptyList(),
    val mrrCaveats: List<Caveat> = emptyList(),
    val traction: List<Traction> = emptyList(),
    val traffic: Traffic? = null,
    val verifications: List<Verification> = emptyList(),
    val inclusions: List<String> = emptyList(),
    val tech: Tech = Tech(),
    val seller: Seller,
    val supportDays: Int? = null,
    val nonCompeteMonths: Int? = null,
    val inspectionDays: Int = 0,
    val viewer: Viewer? = null,
    val nda: Nda? = null,
    val buyerRequirements: BuyerRequirements = BuyerRequirements(),
    val underLoi: Boolean = false,
    val domainUnverified: Boolean = false,
    val assetType: AssetType = AssetType.Unknown,
    val channel: ListingChannel? = null,
) {
    @Serializable data class Image(val id: String, val url: String)
    @Serializable data class Video(val provider: String, val url: String)
    @Serializable data class Social(val platform: String, val url: String)
    @Serializable data class Link(val label: String, val url: String)

    @Serializable
    data class AuctionDetail(
        val startingBidCents: Long,
        val currentBidCents: Long? = null,
        val bidCount: Int = 0,
        @Serializable(with = InstantSerializer::class) val endsAt: Instant? = null,
        val reserveMet: Boolean = false,
        /** The server takes bids. */
        val open: Boolean = false,
        val minNextBidCents: Long = 0,
        val bids: List<Bid> = emptyList(),
        val viewerStatus: BidStanding = BidStanding.Unknown,
    )

    @Serializable
    data class Bid(
        val alias: String,
        val amountCents: Long,
        @Serializable(with = InstantSerializer::class) val createdAt: Instant,
        val isViewer: Boolean = false,
    )

    @Serializable
    data class Metrics(
        val mrrCents: Long? = null,
        val trailingRevenueCents: Long? = null,
        val payingCustomers: Long? = null,
        val churnBps: Int? = null,
        val nrrBps: Int? = null,
        val monthlyCostsCents: Long? = null,
        val revenueSource: String = "",
        @Serializable(with = InstantSerializer::class) val revenueSyncedAt: Instant? = null,
        @Serializable(with = InstantSerializer::class) val revenueVerifiedUntil: Instant? = null,
    )

    /** @param period the first day of the month, `2026-01-01`. */
    @Serializable
    data class MrrPoint(
        val period: String,
        val mrrCents: Long,
        val verified: Boolean = false,
        val revenueCents: Long = 0,
        val newMrrCents: Long? = null,
        val expansionMrrCents: Long? = null,
        val contractionMrrCents: Long? = null,
        val churnedMrrCents: Long? = null,
    )

    @Serializable data class SaasMetric(val key: String, val unit: String, val value: Long = 0, val source: String = "", val na: Boolean = false)
    @Serializable data class Caveat(val source: String, val codes: List<String> = emptyList(), val note: String = "")

    @Serializable
    data class Traffic(
        val source: String = "",
        val months: List<TrafficMonth> = emptyList(),
        @Serializable(with = InstantSerializer::class) val syncedAt: Instant? = null,
        @Serializable(with = InstantSerializer::class) val verifiedUntil: Instant? = null,
    )

    @Serializable
    data class TrafficMonth(
        @Serializable(with = InstantSerializer::class) val period: Instant,
        val visitors: Long,
        val pageviews: Long,
    )

    @Serializable data class Verification(val kind: String, val status: String, val detail: String = "")

    @Serializable
    data class Tech(
        val commitCount: Int? = null,
        val testCoverageBps: Int? = null,
        val codeScanPassed: Boolean = false,
        val languages: List<Language> = emptyList(),
        val services: List<Service> = emptyList(),
        val code: Code? = null,
    )

    @Serializable data class Language(val name: String, val shareBps: Int)

    @Serializable
    data class Service(
        val layer: String = "",
        val service: String,
        val transfersAs: String = "",
        val monthlyCostCents: Long? = null,
        val costNote: String = "",
    )

    @Serializable
    data class Code(
        val verified: Boolean = false,
        val languages: List<Language> = emptyList(),
        val commits30d: Int = 0,
        val commits90d: Int = 0,
        @Serializable(with = InstantSerializer::class) val lastCommitAt: Instant? = null,
        val contributors: Int = 0,
        val repoAgeMonths: Int = 0,
        val openIssues: Int = 0,
        val approxLines: Long = 0,
        val ciConfigured: Boolean = false,
        val repoNames: List<String> = emptyList(),
    )

    @Serializable
    data class Seller(
        val id: String,
        val displayName: String,
        /** The NDA hides who they are: [id] is then the listing's and opens no profile. */
        val nameHidden: Boolean = false,
        val headline: String = "",
        @Serializable(with = InstantSerializer::class) val memberSince: Instant,
        val productsSold: Int = 0,
        val identityVerified: Boolean = false,
        val backgroundClear: Boolean = false,
        val avatarUrl: String = "",
        val ratingAverage: Double? = null,
        val ratingCount: Int = 0,
    )

    /** What the signed-in person already has going on it. */
    @Serializable
    data class Viewer(
        val isSeller: Boolean = false,
        val pendingOffer: PendingOffer? = null,
        val dealId: String? = null,
        val watching: Boolean = false,
    )

    @Serializable
    data class PendingOffer(
        val id: String,
        val amountCents: Long,
        val awaiting: OfferSide = OfferSide.Unknown,
        @Serializable(with = InstantSerializer::class) val expiresAt: Instant? = null,
    )

    @Serializable
    data class Nda(
        val kind: NdaKind = NdaKind.Unknown,
        val hidden: List<NdaSection> = emptyList(),
        val unlocked: Boolean = false,
        val status: NdaStatus = NdaStatus.Unknown,
    )

    @Serializable
    data class BuyerRequirements(
        val requireIdentity: Boolean = false,
        val requireProofOfFunds: Boolean = false,
        val proofTier: String = "",
    )
}

@Serializable(with = ListingStatusSerializer::class)
enum class ListingStatus(override val wire: String) : WireEnum {
    Published("published"),
    UnderOffer("under_offer"),
    Ended("ended"),
    Sold("sold"),
    Withdrawn("withdrawn"),
    Removed("removed"),
    Unknown(""),
}

/** How the viewer's own bid is doing. */
@Serializable(with = BidStandingSerializer::class)
enum class BidStanding(override val wire: String) : WireEnum { None("none"), Leading("leading"), Outbid("outbid"), Unknown("") }

@Serializable(with = NdaKindSerializer::class)
enum class NdaKind(override val wire: String) : WireEnum { BuiltIn("builtin"), Custom("custom"), Unknown("") }

@Serializable(with = NdaStatusSerializer::class)
enum class NdaStatus(override val wire: String) : WireEnum {
    None("none"),
    Pending("pending"),
    Approved("approved"),
    Declined("declined"),
    Unknown(""),
}

@Serializable(with = NdaSectionSerializer::class)
enum class NdaSection(override val wire: String) : WireEnum {
    Identity("identity"),
    Seller("seller"),
    Description("description"),
    Financials("financials"),
    Traction("traction"),
    Media("media"),
    Tech("tech"),
    Unknown(""),
}

object ListingStatusSerializer : WireEnumSerializer<ListingStatus>("ListingStatus", ListingStatus.entries, ListingStatus.Unknown)
object BidStandingSerializer : WireEnumSerializer<BidStanding>("BidStanding", BidStanding.entries, BidStanding.Unknown)
object NdaKindSerializer : WireEnumSerializer<NdaKind>("NdaKind", NdaKind.entries, NdaKind.Unknown)
object NdaStatusSerializer : WireEnumSerializer<NdaStatus>("NdaStatus", NdaStatus.entries, NdaStatus.Unknown)
object NdaSectionSerializer : WireEnumSerializer<NdaSection>("NdaSection", NdaSection.entries, NdaSection.Unknown)
