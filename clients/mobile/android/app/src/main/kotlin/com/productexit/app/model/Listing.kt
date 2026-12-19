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
)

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
