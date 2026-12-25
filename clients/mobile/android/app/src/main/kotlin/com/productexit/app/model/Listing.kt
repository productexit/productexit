package com.productexit.app.model

import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import java.time.Instant
import kotlinx.serialization.Serializable

@Serializable
data class ListingPage(
    val listings: List<ListingSummary>,
    val total: Int,
    val limit: Int,
    val offset: Int,
)

/** A marketplace card. The server has already masked whatever an NDA hides. */
@Serializable
data class ListingSummary(
    val id: String,
    val name: String,
    val tagline: String,
    val category: Category,
    val stage: Stage,
    val listingType: ListingType,
    val askingPriceCents: Long,
    val currency: String,
    val auction: Auction? = null,
    /** Approximate price in the viewer's currency, when a search asks for one. */
    val displayPriceCents: Long? = null,
    val displayCurrency: String? = null,
    @Serializable(with = InstantSerializer::class) val publishedAt: Instant,
    val ageMonths: Int,
    val mrrCents: Long? = null,
    val payingCustomers: Long? = null,
    val traction: List<Traction> = emptyList(),
    val techStack: List<String> = emptyList(),
    val revenueVerified: Boolean = false,
    val domainUnverified: Boolean = false,
    val ndaRequired: Boolean = false,
    val earlyAccess: Boolean = false,
    val featured: Boolean = false,
    /** A path on the API host. Empty when there is none, or an NDA hides it. */
    val logoUrl: String = "",
    val codeScanPassed: Boolean = false,
    val assetType: AssetType = AssetType.Unknown,
    /** Set only for a [AssetType.SocialChannel]. */
    val channel: ListingChannel? = null,
    /** `published` in the marketplace; the watchlist also has `under_offer`, `ended`, `sold` and `withdrawn`. */
    val status: String = "published",
)

/**
 * A social channel's facts, as its seller states them. Money is a monthly average in the listing's
 * currency. A null field is hidden by the NDA, or wasn't stated.
 */
@Serializable
data class ListingChannel(
    val channelUrl: String? = null,
    val niche: String = "",
    val subscribers: Long? = null,
    val monthlyViews: Long? = null,
    /** In the YouTube Partner Program. */
    val monetized: Boolean = false,
    /** On a Brand Account, which is how a channel changes owner. */
    val brandAccount: Boolean = false,
    val activeStrikes: Int = 0,
    val contentNotes: String? = null,
    val monthlyRevenueCents: Long? = null,
    val monthlyProfitCents: Long? = null,
    /** When staff checked the seller's revenue exports. Never to be called verified revenue. */
    @Serializable(with = InstantSerializer::class) val revenueReviewedAt: Instant? = null,
)

/** What a listing sells, separate from its industry category. */
@Serializable(with = AssetTypeSerializer::class)
enum class AssetType(override val wire: String, val label: String) : WireEnum {
    WebApp("web_app", "Web app"),
    MobileApp("mobile_app", "Mobile app"),
    BrowserExtension("browser_extension", "Browser extension"),
    Api("api", "API"),
    Company("company", "Company"),
    SocialChannel("social_channel", "YouTube channel"),
    Other("other", "Other software"),
    Unknown("", ""),
}

@Serializable
data class Auction(
    val startingBidCents: Long,
    val currentBidCents: Long? = null,
    val bidCount: Int,
    @Serializable(with = InstantSerializer::class) val endsAt: Instant? = null,
    val reserveMet: Boolean = false,
)

@Serializable
data class Traction(val label: String, val value: Long)

@Serializable(with = StageSerializer::class)
enum class Stage(override val wire: String, val label: String) : WireEnum {
    PreRevenue("pre_revenue", "Pre-revenue"),
    PostRevenue("post_revenue", "Post-revenue"),
    Unknown("", ""),
}

@Serializable(with = ListingTypeSerializer::class)
enum class ListingType(override val wire: String) : WireEnum {
    FixedPrice("fixed_price"),
    Auction("auction"),
    Unknown(""),
}

@Serializable(with = CategorySerializer::class)
enum class Category(override val wire: String, val label: String) : WireEnum {
    Agriculture("agriculture", "Agriculture"),
    Construction("construction", "Construction"),
    DeveloperTools("developer_tools", "Developer tools"),
    Ecommerce("ecommerce", "Ecommerce"),
    Education("education", "Education"),
    Energy("energy", "Energy"),
    Finance("finance", "Finance"),
    FoodAndBeverage("food_and_beverage", "Food & beverage"),
    Government("government", "Government"),
    Healthcare("healthcare", "Healthcare"),
    Hospitality("hospitality", "Hospitality"),
    HumanResources("human_resources", "Human resources"),
    Insurance("insurance", "Insurance"),
    Legal("legal", "Legal"),
    Logistics("logistics", "Logistics"),
    Manufacturing("manufacturing", "Manufacturing"),
    Marketing("marketing", "Marketing"),
    Media("media", "Media"),
    Nonprofit("nonprofit", "Nonprofit"),
    Productivity("productivity", "Productivity"),
    ProfessionalServices("professional_services", "Professional services"),
    RealEstate("real_estate", "Real estate"),
    Retail("retail", "Retail"),
    Security("security", "Security"),
    Other("other", "Other"),
    Unknown("", "Other"),
}

object StageSerializer : WireEnumSerializer<Stage>("Stage", Stage.entries, Stage.Unknown)
object ListingTypeSerializer : WireEnumSerializer<ListingType>("ListingType", ListingType.entries, ListingType.Unknown)
object CategorySerializer : WireEnumSerializer<Category>("Category", Category.entries, Category.Unknown)
object AssetTypeSerializer : WireEnumSerializer<AssetType>("AssetType", AssetType.entries, AssetType.Unknown)
