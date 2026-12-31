package com.productexit.app.feature.browse

import com.productexit.app.model.AssetType
import com.productexit.app.model.ListingType
import com.productexit.app.model.Stage
import java.math.BigDecimal
import java.text.DecimalFormatSymbols
import java.text.NumberFormat
import java.util.Currency
import java.util.Locale
import kotlin.math.abs
import kotlin.math.floor
import kotlinx.serialization.Serializable

/** The order of the marketplace's results. Names and labels follow the web's `labels.ts`. */
enum class ListingSort(val wire: String, val label: String) {
    Newest("newest", "Newest listed"),
    PriceAsc("price_asc", "Price: low to high"),
    PriceDesc("price_desc", "Price: high to low"),
    MrrDesc("mrr_desc", "Highest MRR"),
    EndingSoon("ending_soon", "Auctions ending soonest"),
    ProfitDesc("profit_desc", "Highest annual profit"),
    GrowthDesc("growth_desc", "Fastest growth"),
}

enum class BillingModel(val wire: String, val label: String) {
    Subscription("subscription", "Subscription"),
    UsageBased("usage_based", "Usage-based"),
    SeatBased("seat_based", "Seat-based"),
    OneTime("one_time", "One-time purchase"),
    Free("none", "None (free)"),
}

val ListingType.label: String
    get() = when (this) {
        ListingType.FixedPrice -> "Fixed price"
        ListingType.Auction -> "Auction"
        ListingType.Unknown -> ""
    }

/** A category's name from its slug, for when `GET /categories` hasn't said: "food_and_beverage" is "Food & beverage". */
fun nameFromSlug(slug: String): String =
    slug.replace("_and_", " & ").replace("_", " ").replaceFirstChar { it.uppercase(Locale.ROOT) }

/** A type's name from its slug, as filters hold it: a saved search may name one this app doesn't know. */
fun assetTypeName(slug: String): String =
    AssetType.entries.firstOrNull { it != AssetType.Unknown && it.wire == slug }?.label ?: nameFromSlug(slug)

/**
 * What someone is looking for in the marketplace: every option of `GET /api/v1/listings`, as the
 * website's `MarketplaceFilters` has them. Prices are whole units of [currency], as typed; the API
 * gets cents. Metric floors are percent.
 */
@Serializable
data class ListingFilter(
    val text: String = "",
    /** Category slugs, in the order they were chosen. */
    val categories: List<String> = emptyList(),
    /** Asset type slugs. One this app doesn't know stays: dropping it would widen a saved search. */
    val assetTypes: List<String> = emptyList(),
    val billingModels: List<BillingModel> = emptyList(),
    /** Null for every stage. */
    val stage: Stage? = null,
    val format: ListingType? = null,
    val minPrice: Long? = null,
    val maxPrice: Long? = null,
    /** What the price bounds are typed in, and prices are shown in. Null: the person's currency. */
    val currency: String? = null,
    val revenueVerified: Boolean = false,
    val codeScanPassed: Boolean = false,
    val maxChurn: Double? = null,
    val minNrr: Double? = null,
    val minGrowth: Double? = null,
    val minMargin: Double? = null,
    val techStack: List<String> = emptyList(),
    val sort: ListingSort = ListingSort.Newest,
) {
    /** One choice that narrows the results, shown as a chip that takes it off. */
    sealed interface Chip {
        data class Category(val slug: String) : Chip
        data class Type(val slug: String) : Chip
        data class Billing(val model: BillingModel) : Chip
        data class Tech(val name: String) : Chip
        enum class One : Chip { Stage, Format, Price, RevenueVerified, CodeScanPassed, MaxChurn, MinNrr, MinGrowth, MinMargin, Sort }
    }

    /** The query of `GET /api/v1/listings`, without `limit` and `offset`, as the website's `toApiQuery`. */
    val query: List<Pair<String, String>>
        get() = buildList {
            if (text.isNotEmpty()) add("q" to text)
            categories.forEach { add("category" to it) }
            billingModels.forEach { add("billingModel" to it.wire) }
            assetTypes.forEach { add("assetType" to it) }
            chosenStage?.let { add("stage" to it.wire) }
            chosenFormat?.let { add("listingType" to it.wire) }
            cents(minPrice)?.let { add("minPriceCents" to "$it") }
            cents(maxPrice)?.let { add("maxPriceCents" to "$it") }
            if (revenueVerified) add("revenueVerified" to "true")
            if (codeScanPassed) add("codeScanPassed" to "true")
            currency?.let { add("currency" to it) }
            maxChurn?.let { add("maxChurn" to percentText(it)) }
            minNrr?.let { add("minNrr" to percentText(it)) }
            minGrowth?.let { add("minGrowth" to percentText(it)) }
            minMargin?.let { add("minMargin" to percentText(it)) }
            techStack.forEach { add("techStack" to it) }
            add("sort" to sort.wire)
        }

    /** Something narrows the results. Their order doesn't, nor the currency on its own. */
    val isFiltered: Boolean get() = text.isNotBlank() || chips.any { it != Chip.One.Sort }

    /** Only bounds above zero are sent. */
    val hasPriceBounds: Boolean get() = cents(minPrice) != null || cents(maxPrice) != null

    /** The website searches nothing until this is fixed. */
    val hasInvalidPriceRange: Boolean get() = minPrice != null && maxPrice != null && minPrice > maxPrice

    /** In the order the filters show them, the order of results last. */
    val chips: List<Chip>
        get() = buildList {
            categories.mapTo(this) { Chip.Category(it) }
            assetTypes.mapTo(this) { Chip.Type(it) }
            billingModels.mapTo(this) { Chip.Billing(it) }
            if (chosenStage != null) add(Chip.One.Stage)
            if (chosenFormat != null) add(Chip.One.Format)
            if (hasPriceBounds) add(Chip.One.Price)
            if (revenueVerified) add(Chip.One.RevenueVerified)
            if (codeScanPassed) add(Chip.One.CodeScanPassed)
            if (maxChurn != null) add(Chip.One.MaxChurn)
            if (minNrr != null) add(Chip.One.MinNrr)
            if (minGrowth != null) add(Chip.One.MinGrowth)
            if (minMargin != null) add(Chip.One.MinMargin)
            techStack.mapTo(this) { Chip.Tech(it) }
            if (sort != ListingSort.Newest) add(Chip.One.Sort)
        }

    fun removing(chip: Chip): ListingFilter = when (chip) {
        is Chip.Category -> copy(categories = categories - chip.slug)
        is Chip.Type -> copy(assetTypes = assetTypes - chip.slug)
        is Chip.Billing -> copy(billingModels = billingModels - chip.model)
        is Chip.Tech -> copy(techStack = techStack - chip.name)
        Chip.One.Stage -> copy(stage = null)
        Chip.One.Format -> copy(format = null)
        Chip.One.Price -> copy(minPrice = null, maxPrice = null, currency = null)
        Chip.One.RevenueVerified -> copy(revenueVerified = false)
        Chip.One.CodeScanPassed -> copy(codeScanPassed = false)
        Chip.One.MaxChurn -> copy(maxChurn = null)
        Chip.One.MinNrr -> copy(minNrr = null)
        Chip.One.MinGrowth -> copy(minGrowth = null)
        Chip.One.MinMargin -> copy(minMargin = null)
        Chip.One.Sort -> copy(sort = ListingSort.Newest)
    }

    /** @param fallbackCurrency what the price bounds are in when [currency] doesn't say. */
    fun label(
        chip: Chip,
        categoryName: (String) -> String = ::nameFromSlug,
        fallbackCurrency: String? = null,
        locale: Locale = Locale.getDefault(),
    ): String = when (chip) {
        is Chip.Category -> categoryName(chip.slug)
        is Chip.Type -> assetTypeName(chip.slug)
        is Chip.Billing -> chip.model.label
        is Chip.Tech -> chip.name
        Chip.One.Stage -> chosenStage?.label.orEmpty()
        Chip.One.Format -> chosenFormat?.label.orEmpty()
        Chip.One.Price -> {
            val min = minPrice?.takeIf { it > 0 }?.let { priceText(it, currency ?: fallbackCurrency, locale) }
            val max = maxPrice?.takeIf { it > 0 }?.let { priceText(it, currency ?: fallbackCurrency, locale) }
            when {
                min != null && max != null -> "$min–$max"
                min != null -> "Over $min"
                max != null -> "Under $max"
                else -> ""
            }
        }
        Chip.One.RevenueVerified -> "Verified revenue"
        Chip.One.CodeScanPassed -> "Code scan passed"
        Chip.One.MaxChurn -> "Churn ≤ ${percentText(maxChurn ?: 0.0)}%"
        Chip.One.MinNrr -> "NRR ≥ ${percentText(minNrr ?: 0.0)}%"
        Chip.One.MinGrowth -> "Growth ≥ ${percentText(minGrowth ?: 0.0)}%"
        Chip.One.MinMargin -> "Margin ≥ ${percentText(minMargin ?: 0.0)}%"
        Chip.One.Sort -> sort.label
    }

    /**
     * As searched for someone whose prices are shown in [shown]. Bounds keep the currency they were
     * typed in; without one they are each listing's own, and converting them now would change what they mean.
     */
    fun pricedIn(shown: String?): ListingFilter = if (currency != null || hasPriceBounds) this else copy(currency = shown)

    /**
     * A name for it as a saved search: "“crm” · Developer tools · Under $50,000", at most
     * [SAVED_NAME_MAX] characters. "All listings" when nothing narrows it.
     */
    fun searchName(categoryName: (String) -> String = ::nameFromSlug, locale: Locale = Locale.getDefault()): String {
        val parts = buildList {
            if (text.isNotBlank()) add("“${text.trim()}”")
            chips.filter { it != Chip.One.Sort }.mapTo(this) { label(it, categoryName, locale = locale) }
        }
        return parts.joinToString(" · ").ifEmpty { "All listings" }.takeCodePoints(SAVED_NAME_MAX)
    }

    /** What the website's `toSavedQuery` saves for the same choices. */
    fun toSaved() = SavedSearchQuery(
        q = text.trim().ifEmpty { null },
        category = categories.ifEmpty { null },
        billingModel = billingModels.map { it.wire }.ifEmpty { null },
        assetType = assetTypes.ifEmpty { null },
        stage = chosenStage?.wire,
        listingType = chosenFormat?.wire,
        techStack = techStack.ifEmpty { null },
        minPriceCents = cents(minPrice),
        maxPriceCents = cents(maxPrice),
        revenueVerified = if (revenueVerified) true else null,
        codeScanPassed = if (codeScanPassed) true else null,
        // Alerts then read the bounds in the currency they were typed in, as search does.
        currency = if (hasPriceBounds) currency else null,
        maxChurnBps = maxChurn?.let(::basisPoints),
        minNrrBps = minNrr?.let(::basisPoints),
        minGrowthBps = minGrowth?.let(::basisPoints),
        minMarginBps = minMargin?.let(::basisPoints),
    )

    private val chosenStage: Stage? get() = stage.takeIf { it != Stage.Unknown }
    private val chosenFormat: ListingType? get() = format.takeIf { it != ListingType.Unknown }

    companion object {
        /** The largest whole price accepted (the web's `maxPriceDollars`). */
        const val MAX_PRICE = 1_000_000_000L

        /** The server's limit on a saved search's name. */
        const val SAVED_NAME_MAX = 100

        /** The filter a saved search stands for, as the website's `fromSavedQuery`. What this app doesn't know is left out, but for categories and types. */
        fun fromSaved(query: SavedSearchQuery): ListingFilter {
            val filter = ListingFilter(
                text = query.q.orEmpty(),
                categories = query.category.orEmpty(),
                assetTypes = query.assetType.orEmpty(),
                billingModels = query.billingModel.orEmpty().mapNotNull { wire -> BillingModel.entries.firstOrNull { it.wire == wire } },
                stage = Stage.entries.firstOrNull { it != Stage.Unknown && it.wire == query.stage },
                format = ListingType.entries.firstOrNull { it != ListingType.Unknown && it.wire == query.listingType },
                minPrice = whole(query.minPriceCents),
                maxPrice = whole(query.maxPriceCents),
                revenueVerified = query.revenueVerified ?: false,
                codeScanPassed = query.codeScanPassed ?: false,
                maxChurn = query.maxChurnBps?.let { it / 100.0 },
                minNrr = query.minNrrBps?.let { it / 100.0 },
                minGrowth = query.minGrowthBps?.let { it / 100.0 },
                minMargin = query.minMarginBps?.let { it / 100.0 },
                techStack = query.techStack.orEmpty(),
            )
            return if (filter.hasPriceBounds) filter.copy(currency = query.currency) else filter
        }

        /** A whole price from what was typed, ignoring anything but digits. Null when empty or too large. */
        fun price(text: String): Long? = text.filter { it in '0'..'9' }.toLongOrNull()?.takeIf { it <= MAX_PRICE }

        private val PERCENT = Regex("[+-]?(\\d+\\.?\\d*|\\.\\d+)")

        /** A percentage such as "2.5" or "-5". The keyboard may type [locale]'s decimal separator; a point always works. */
        fun percent(text: String, locale: Locale = Locale.ROOT): Double? {
            val typed = text.trim().replace(DecimalFormatSymbols.getInstance(locale).decimalSeparator, '.')
            return if (PERCENT.matches(typed)) typed.toDoubleOrNull()?.takeIf { abs(it) <= 100_000 } else null
        }

        /** As JavaScript's `String(n)` writes it: "3", "2.5", "-0.25". */
        fun percentText(value: Double): String =
            if (value == 0.0) "0" else BigDecimal(value.toString()).stripTrailingZeros().toPlainString()

        /** The website sends a bound only above zero. */
        private fun cents(whole: Long?): Long? = whole?.takeIf { it > 0 }?.let { it * 100 }

        private fun whole(cents: Long?): Long? = cents?.takeIf { it > 0 }?.let { (it + 50) / 100 }?.takeIf { it > 0 }

        /** `Math.round(percent * 100)`: halves go up, also below zero. */
        private fun basisPoints(percent: Double): Int {
            val value = percent * 100
            val below = floor(value)
            return (if (value - below >= 0.5) below + 1 else below).toInt()
        }

        private fun priceText(whole: Long, code: String?, locale: Locale): String {
            val currency = code?.let { runCatching { Currency.getInstance(it) }.getOrNull() }
                ?: return listOfNotNull(code, NumberFormat.getIntegerInstance(locale).format(whole)).joinToString(" ")
            return NumberFormat.getCurrencyInstance(locale).apply {
                this.currency = currency
                minimumFractionDigits = 0
                maximumFractionDigits = 0
            }.format(whole)
        }
    }
}

/** The first [count] characters as the server counts them, never half an emoji. */
internal fun String.takeCodePoints(count: Int): String =
    if (codePointCount(0, length) <= count) this else substring(0, offsetByCodePoints(0, count))

/** The saved-search body's `query`, named as `GET /api/v1/listings` names them. Null fields are left out. */
@Serializable
data class SavedSearchQuery(
    val q: String? = null,
    val category: List<String>? = null,
    val billingModel: List<String>? = null,
    val assetType: List<String>? = null,
    val stage: String? = null,
    val listingType: String? = null,
    val techStack: List<String>? = null,
    val minPriceCents: Long? = null,
    val maxPriceCents: Long? = null,
    val revenueVerified: Boolean? = null,
    val codeScanPassed: Boolean? = null,
    val currency: String? = null,
    val maxChurnBps: Int? = null,
    val minNrrBps: Int? = null,
    val minGrowthBps: Int? = null,
    val minMarginBps: Int? = null,
)
