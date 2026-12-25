package com.productexit.app.feature.browse

import java.text.DecimalFormatSymbols
import java.text.NumberFormat
import java.util.Locale
import kotlinx.serialization.Serializable

/** The filters' choices while they are made: the typed fields as typed, each with what is wrong with it. */
@Serializable
data class FilterDraft private constructor(
    /** The choices, with the typed fields that can be read. */
    val filter: ListingFilter,
    /**
     * What price bounds are typed in: those already applied keep theirs, new ones take the person's.
     * Null: each listing's own currency.
     */
    val currency: String?,
    private val texts: Map<Field, String>,
    private val localeTag: String,
) {
    enum class Field { MinPrice, MaxPrice, MaxChurn, MinNrr, MinGrowth, MinMargin }

    /** The server's own bounds, in percent. */
    private enum class Range(val field: Field, val min: Double, val max: Double, val label: String) {
        Churn(Field.MaxChurn, 0.0, 100.0, "Churn"),
        Nrr(Field.MinNrr, 0.0, 1000.0, "Net revenue retention"),
        Growth(Field.MinGrowth, -100.0, 10_000.0, "Growth"),
        Margin(Field.MinMargin, -1000.0, 100.0, "Margin"),
    }

    private val locale: Locale get() = Locale.forLanguageTag(localeTag)

    fun text(field: Field): String = texts[field].orEmpty()

    fun typing(field: Field, text: String): FilterDraft = copy(filter = read(filter, field, text), texts = texts + (field to text))

    /** Changes the choices that aren't typed. The typed fields stay as they are. */
    fun choosing(change: (ListingFilter) -> ListingFilter): FilterDraft =
        copy(filter = Field.entries.fold(change(filter)) { filter, field -> read(filter, field, text(field)) })

    val problems: Map<Field, String>
        get() = buildMap {
            for (field in listOf(Field.MinPrice, Field.MaxPrice)) {
                val text = text(field).trim()
                if (text.isEmpty() || ListingFilter.price(text) != null) continue
                val max = NumberFormat.getIntegerInstance(locale).format(ListingFilter.MAX_PRICE)
                put(field, if (text.any { it in '0'..'9' }) "Enter at most $max." else "Enter a whole number.")
            }
            if (isEmpty() && filter.hasInvalidPriceRange) put(Field.MaxPrice, "Min price is higher than max price.")
            for (range in Range.entries) {
                val text = text(range.field).trim()
                if (text.isEmpty()) continue
                val value = ListingFilter.percent(text, locale)
                if (value == null) {
                    put(range.field, "Enter a percentage, such as 2.5.")
                } else if (value < range.min || value > range.max) {
                    val low = ListingFilter.percentText(range.min)
                    put(range.field, "${range.label} must be between $low% and ${ListingFilter.percentText(range.max)}%.")
                }
            }
        }

    /** The filter to apply, its bounds carrying the currency they were typed in. Null while a field is wrong. */
    val result: ListingFilter?
        get() = if (problems.isEmpty()) filter.copy(currency = if (filter.hasPriceBounds) currency else null) else null

    /** Everything back to how it starts, the order of results included. The search text stays. */
    fun reset(): FilterDraft = of(ListingFilter(text = filter.text), currency, locale)

    private fun read(filter: ListingFilter, field: Field, text: String): ListingFilter = when (field) {
        Field.MinPrice -> filter.copy(minPrice = ListingFilter.price(text))
        Field.MaxPrice -> filter.copy(maxPrice = ListingFilter.price(text))
        Field.MaxChurn -> filter.copy(maxChurn = ListingFilter.percent(text, locale))
        Field.MinNrr -> filter.copy(minNrr = ListingFilter.percent(text, locale))
        Field.MinGrowth -> filter.copy(minGrowth = ListingFilter.percent(text, locale))
        Field.MinMargin -> filter.copy(minMargin = ListingFilter.percent(text, locale))
    }

    companion object {
        /** @param currency what the person's prices are shown in, as the search last sent it. */
        fun of(applied: ListingFilter, currency: String? = null, locale: Locale = Locale.getDefault()): FilterDraft {
            fun shown(value: Double?) = value?.let {
                ListingFilter.percentText(it).replace('.', DecimalFormatSymbols.getInstance(locale).decimalSeparator)
            }.orEmpty()
            return FilterDraft(
                filter = applied,
                currency = if (applied.hasPriceBounds) applied.currency else applied.currency ?: currency,
                texts = Field.entries.associateWith { field ->
                    when (field) {
                        Field.MinPrice -> applied.minPrice?.toString().orEmpty()
                        Field.MaxPrice -> applied.maxPrice?.toString().orEmpty()
                        Field.MaxChurn -> shown(applied.maxChurn)
                        Field.MinNrr -> shown(applied.minNrr)
                        Field.MinGrowth -> shown(applied.minGrowth)
                        Field.MinMargin -> shown(applied.minMargin)
                    }
                },
                localeTag = locale.toLanguageTag(),
            )
        }
    }
}
