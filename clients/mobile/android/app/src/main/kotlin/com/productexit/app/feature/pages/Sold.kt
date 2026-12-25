package com.productexit.app.feature.pages

import com.productexit.app.core.formatMoney
import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.core.net.segment
import java.time.Instant
import java.util.Locale
import kotlin.math.abs
import kotlinx.serialization.Serializable

@Serializable(with = SaleVisibilitySerializer::class)
enum class SaleVisibility(override val wire: String) : WireEnum { Full("full"), Anonymous("anonymous"), Unknown("") }

object SaleVisibilitySerializer :
    WireEnumSerializer<SaleVisibility>("SaleVisibility", SaleVisibility.entries, SaleVisibility.Unknown)

@Serializable(with = SaleBadgeSerializer::class)
enum class SaleBadge(override val wire: String, val label: String?) : WireEnum {
    Revenue("revenue", "Revenue verified"),
    CodeScan("code_scan", "Code scanned"),
    Domain("domain", "Domain verified"),
    Traffic("traffic", "Traffic verified"),
    Unknown("", null),
}

object SaleBadgeSerializer : WireEnumSerializer<SaleBadge>("SaleBadge", SaleBadge.entries, SaleBadge.Unknown)

/**
 * A business that sold on Product Exit, as public as its seller chose. The server leaves out hidden sales, and the name and
 * exact price of anonymous ones.
 */
@Serializable
data class SoldSale(
    /** The deal's. */
    val id: String,
    val visibility: SaleVisibility = SaleVisibility.Unknown,
    private val name: String? = null,
    private val priceCents: Long? = null,
    val currency: String = "USD",
    val category: String = "",
    val categoryLabel: String = "",
    val businessModel: String = "",
    /** A range in the sale's currency, such as "$5k–$10k/month", or "Pre-revenue". */
    val mrrBand: String = "",
    val priceBand: String = "",
    private val multipleX100: Int? = null,
    val daysToSell: Int? = null,
    @Serializable(with = InstantSerializer::class) val completedOn: Instant,
    val badges: List<SaleBadge> = emptyList(),
) {
    /** Only a full sale is named. Anything else is its category, whatever else came with it. */
    val title: String
        get() = name?.takeIf { visibility == SaleVisibility.Full && it.isNotEmpty() } ?: "$categoryLabel software business"

    /** Whether [price] is the exact figure rather than a range. */
    val isPriceExact: Boolean get() = visibility == SaleVisibility.Full && priceCents != null

    fun price(locale: Locale = Locale.getDefault()): String =
        priceCents?.takeIf { isPriceExact }?.let { formatMoney(it, currency, locale) } ?: priceBand

    /** "3.20x annual revenue", or null when it had no revenue. */
    val multiple: String? get() = multipleX100?.let { "${multipleText(it)} annual revenue" }

    /** "Seat based" for "seat_based". */
    val businessModelText: String get() = businessModel.replace('_', ' ').replaceFirstChar { it.uppercase(Locale.ROOT) }

    val badgeLabels: List<String> get() = badges.mapNotNull { it.label }

    /** "Revenue $5k–$10k/month · 3.20x annual revenue · 42 days to sell". */
    val facts: String
        get() = listOfNotNull("Revenue $mrrBand", multiple ?: "No revenue at sale", daysToSell?.let { "${daysText(it)} to sell" })
            .joinToString(" · ")
}

/** One category's public sales. */
@Serializable
data class SoldCategory(
    val category: String,
    val label: String,
    val sampleSize: Int = 0,
    val medianMultipleX100: Int? = null,
    val medianDaysToSell: Int? = null,
)

/** Every category's sales, and how many a category needs before its medians are shown. */
@Serializable
data class SoldAggregates(val categories: List<SoldCategory>, val minSample: Int) {
    val withSales: List<SoldCategory> get() = categories.filter { it.sampleSize > 0 }

    /** "7 sales · median multiple 3.20x · median 42 days to sell". Never a median from too few sales. */
    fun line(row: SoldCategory): String {
        val enough = row.sampleSize >= minSample
        val multiple = row.medianMultipleX100?.takeIf { enough }?.let(::multipleText) ?: "Needs $minSample sales"
        val days = row.medianDaysToSell?.takeIf { enough }?.let { " · median ${daysText(it)} to sell" }.orEmpty()
        return "${salesText(row.sampleSize)} · median multiple $multiple$days"
    }

    /** For the filter: categories with public sales first, with how many, then the rest. */
    val choices: List<Pair<String, String>>
        get() = withSales.map { it.category to "${it.label} (${salesText(it.sampleSize)})" } +
            categories.filter { it.sampleSize <= 0 }.map { it.category to "${it.label} (no sales yet)" }
}

/** A success story both sides agreed to publish. */
@Serializable
data class SuccessStory(
    val id: String,
    val headline: String,
    val summary: String = "",
    val quotes: List<Quote> = emptyList(),
    val timeline: List<Event> = emptyList(),
    private val multipleX100: Int? = null,
    val sale: SoldSale,
) {
    @Serializable
    data class Quote(val text: String, val author: String = "", val role: String = "") {
        /** "Sam Lee, Founder". */
        val byline: String get() = if (role.isEmpty()) author else "$author, $role"
    }

    @Serializable
    data class Event(@Serializable(with = InstantSerializer::class) val at: Instant, val label: String)

    /** Blank lines separate them. */
    val paragraphs: List<String> get() = summary.split(Regex("""\n\s*\n""")).map { it.trim() }.filter { it.isNotEmpty() }

    /** The start of it, for a list. */
    val excerpt: String
        get() = if (summary.codePointCount(0, summary.length) <= EXCERPT) summary
        else summary.substring(0, summary.offsetByCodePoints(0, EXCERPT)) + "…"

    /** "Analytics software business sold for $50k–$100k · 3.20x annual revenue · 42 days to sell." */
    fun outcome(locale: Locale = Locale.getDefault()): String = listOfNotNull(
        "${sale.title} sold for ${sale.price(locale)}",
        multipleX100?.let { "${multipleText(it)} annual revenue" },
        sale.daysToSell?.let { "${daysText(it)} to sell" },
    ).joinToString(" · ") + "."

    private companion object {
        const val EXCERPT = 160
    }
}

/** 320 is "3.20x". */
internal fun multipleText(x100: Int): String =
    "${if (x100 < 0) "-" else ""}${abs(x100) / 100}.${(abs(x100) % 100).toString().padStart(2, '0')}x"

internal fun daysText(days: Int) = if (days == 1) "1 day" else "$days days"

internal fun salesText(count: Int) = if (count == 1) "1 sale" else "$count sales"

/** No account needed. */
class SoldApi(private val api: ApiClient) {
    @Serializable
    private class SalesReply(val sales: List<SoldSale>)

    @Serializable
    private class SaleReply(val sale: SoldSale)

    @Serializable
    private class StoriesReply(val stories: List<SuccessStory>)

    @Serializable
    private class StoryReply(val story: SuccessStory)

    /** Newest first. [category] null for every one. */
    suspend fun sales(category: String?): List<SoldSale> =
        api.get<SalesReply>("/api/v1/sold", listOfNotNull(category?.let { "category" to it }), Access.Public).sales

    suspend fun sale(id: String): SoldSale = api.get<SaleReply>("/api/v1/sold/${segment(id)}", access = Access.Public).sale

    suspend fun aggregates(): SoldAggregates = api.get("/api/v1/sold/aggregates", access = Access.Public)

    suspend fun stories(): List<SuccessStory> = api.get<StoriesReply>("/api/v1/sold/stories", access = Access.Public).stories

    suspend fun story(id: String): SuccessStory =
        api.get<StoryReply>("/api/v1/sold/stories/${segment(id)}", access = Access.Public).story
}
