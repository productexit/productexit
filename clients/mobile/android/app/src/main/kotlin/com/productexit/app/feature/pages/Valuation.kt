package com.productexit.app.feature.pages

import com.productexit.app.core.formatMoney
import java.util.Locale
import kotlin.math.abs
import kotlinx.serialization.Serializable

/** What the calculator sends. Money in cents and shares in basis points, never fractions. */
@Serializable
data class ValuationInputs(
    val ttmRevenueCents: Long,
    val mrrCents: Long,
    val growthBps: Long,
    val monthlyChurnBps: Long,
    val profitMarginBps: Long,
    val ageMonths: Int,
    val ownerHoursPerWeek: Int,
    val topCustomerShareBps: Long,
    /** Empty for "Not sure". */
    val category: String,
    val revenueVerified: Boolean,
)

/** The server's estimate. The multiples are ratios, not money. */
@Serializable
data class ValuationResult(
    val version: String = "",
    val lowCents: Long,
    val midCents: Long,
    val highCents: Long,
    val multipleRevenue: Double,
    /** Null for a business that makes no profit. */
    val multipleProfit: Double? = null,
    val baseMultiple: Double,
    /** The largest first. */
    val factors: List<Factor> = emptyList(),
) {
    @Serializable
    data class Factor(val label: String, val delta: Double)
}

/** In the order they appear. */
enum class ValuationField { Mrr, Ttm, Growth, Churn, Margin, AgeMonths, OwnerHours, TopCustomer }

/** What was typed into the calculator, read as the website reads it, so the same figures get the same estimate. */
data class ValuationDraft(
    val typed: Map<ValuationField, String> = emptyMap(),
    /** A category's API name, or empty for "Not sure". */
    val category: String = "",
    val revenueVerified: Boolean = false,
) {
    operator fun get(field: ValuationField): String = typed[field].orEmpty()

    fun with(field: ValuationField, text: String) = copy(typed = typed + (field to text))

    val hasEntries: Boolean get() = typed.values.any { it.isNotEmpty() } || category.isNotEmpty() || revenueVerified

    /** What to fix next to each field, in the website's words. Empty when [inputs] can be made. */
    fun problems(): Map<ValuationField, String> = buildMap {
        val mrr = money(ValuationField.Mrr)
        val ttm = money(ValuationField.Ttm)
        if (mrr == null) put(ValuationField.Mrr, "Monthly recurring revenue isn’t a valid amount.")
        if (ttm == null) put(ValuationField.Ttm, "Trailing 12-month revenue isn’t a valid amount.")
        if (mrr == 0L && ttm == 0L) put(ValuationField.Mrr, "Enter your monthly recurring revenue or your trailing 12-month revenue.")
        if (growth() == null) put(ValuationField.Growth, "12-month growth isn’t a valid percentage.")
        if (bps(this@ValuationDraft[ValuationField.Churn]).let { it == null || it !in 0..WHOLE }) {
            put(ValuationField.Churn, "Monthly churn must be between 0% and 100%.")
        }
        if (bps(this@ValuationDraft[ValuationField.Margin]).let { it == null || it > WHOLE }) {
            put(ValuationField.Margin, "Profit margin must be a percentage of at most 100%.")
        }
        if (count(this@ValuationDraft[ValuationField.AgeMonths]).let { it == null || it > 1200 }) {
            put(ValuationField.AgeMonths, "Business age must be a number of months.")
        }
        if (count(this@ValuationDraft[ValuationField.OwnerHours]).let { it == null || it > 168 }) {
            put(ValuationField.OwnerHours, "Owner hours per week must be between 0 and 168.")
        }
        if (bps(this@ValuationDraft[ValuationField.TopCustomer]).let { it == null || it !in 0..WHOLE }) {
            put(ValuationField.TopCustomer, "Largest customer’s share must be between 0% and 100%.")
        }
    }

    /** Null while there are [problems]. */
    fun inputs(): ValuationInputs? {
        if (problems().isNotEmpty()) return null
        return ValuationInputs(
            ttmRevenueCents = money(ValuationField.Ttm) ?: return null,
            mrrCents = money(ValuationField.Mrr) ?: return null,
            growthBps = growth() ?: return null,
            monthlyChurnBps = bps(this[ValuationField.Churn]) ?: return null,
            profitMarginBps = bps(this[ValuationField.Margin]) ?: return null,
            ageMonths = count(this[ValuationField.AgeMonths]) ?: return null,
            ownerHoursPerWeek = count(this[ValuationField.OwnerHours]) ?: return null,
            topCustomerShareBps = bps(this[ValuationField.TopCustomer]) ?: return null,
            category = category,
            revenueVerified = revenueVerified,
        )
    }

    private fun money(field: ValuationField): Long? = if (this[field].isBlank()) 0 else cents(this[field])

    private fun growth(): Long? = this[ValuationField.Growth].let { if (it.isBlank()) 0 else bps(it) }

    companion object {
        private const val WHOLE = 10_000L

        /** The website, in JavaScript, treats anything larger as invalid. */
        private const val MAX_SAFE = 9_007_199_254_740_991

        /** Thousands may have commas, in groups that make sense: "250,50" means 250.50 somewhere, so it isn't read as 25,050. */
        private val amount = Regex("""(?:([0-9]+)|([0-9]{1,3}(?:,[0-9]{2,3})*,[0-9]{3}))(?:\.([0-9]{1,2}))?""")
        private val percent = Regex("""(-?)([0-9]+)(?:\.([0-9]{1,2}))?""")
        private val ignored = Regex("""[\p{Sc}\s\u00A0\u202F]""")

        /** "$1,234.56" is 123456, exactly. */
        fun cents(text: String): Long? {
            val (plain, grouped, fraction) = amount.matchEntire(text.replace(ignored, ""))?.destructured ?: return null
            return hundredths((plain + grouped).replace(",", ""), fraction)
        }

        /** "-12.5" and "30%" are -1250 and 3000 basis points. */
        fun bps(text: String): Long? {
            val (sign, whole, fraction) = percent.matchEntire(text.replace(Regex("""[%\s\u00A0]"""), ""))?.destructured ?: return null
            return hundredths(whole, fraction)?.let { if (sign.isEmpty()) it else -it }
        }

        /** One to six digits. */
        fun count(text: String): Int? = text.trim().takeIf { it.matches(Regex("[0-9]{1,6}")) }?.toInt()

        private fun hundredths(whole: String, fraction: String): Long? =
            (whole + fraction.padEnd(2, '0')).toLongOrNull()?.takeIf { it <= MAX_SAFE }
    }
}

/** How the result reads, as on the website. */
object ValuationText {
    /** Whole US dollars: "$336,000". */
    fun dollars(cents: Long, locale: Locale = Locale.getDefault()): String =
        formatMoney(Math.floorDiv(cents + 50, 100L) * 100, "USD", locale)

    /** "2.8×". */
    fun multiple(value: Double): String = "${WebNumber.fixed(value, 1)}×"

    /** "+0.4×", "−0.25×": two decimals, without a final zero. */
    fun delta(value: Double): String = "${if (value >= 0) "+" else "−"}${WebNumber.fixed(abs(value), 2).removeSuffix("0")}×"
}
