package com.productexit.app.feature.pages

import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import java.math.BigDecimal
import java.math.RoundingMode
import java.text.DecimalFormatSymbols
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.math.floor
import kotlinx.serialization.Serializable

/** Numbers as the website writes them. */
object WebNumber {
    /** JavaScript's `toFixed`: the exact value the double holds, with a tie going up. 2.25 is "2.3"; 0.15, held as 0.1499…, is "0.1". */
    fun fixed(x: Double, digits: Int): String {
        val rounded = BigDecimal(x).setScale(digits, RoundingMode.HALF_UP)
        return (if (rounded.signum() == 0) rounded.abs() else rounded).toPlainString()
    }

    /** JavaScript's `Math.round`: a tie goes up. */
    fun round(x: Double): Long = floor(x + 0.5).toLong()
}

/** "Dec 14, 2026". */
fun Instant.shortDate(zone: ZoneId = ZoneId.systemDefault(), locale: Locale = Locale.getDefault()): String =
    DateTimeFormatter.ofPattern("MMM d, yyyy", locale).format(atZone(zone))

/** "4.5 (3 reviews)", or "No reviews yet". */
fun ratingText(average: Double?, count: Int, locale: Locale = Locale.getDefault()): String {
    if (average == null || count <= 0) return "No reviews yet"
    val stars = WebNumber.fixed(average, 1).replace('.', DecimalFormatSymbols.getInstance(locale).decimalSeparator)
    return "$stars ($count ${if (count == 1) "review" else "reviews"})"
}

/** @param label empty when there is nothing to say. */
@Serializable(with = BuyerTypeSerializer::class)
enum class BuyerType(override val wire: String, val label: String) : WireEnum {
    Individual("individual", "Individual"),
    Company("company", "Company"),
    Fund("fund", "Fund"),
    SearchFund("search_fund", "Search fund"),
    Unknown("", ""),
}

object BuyerTypeSerializer : WireEnumSerializer<BuyerType>("BuyerType", BuyerType.entries, BuyerType.Unknown)

/** How much verified money a buyer has shown. [label] is empty when none is, or this version doesn't know the tier. */
@Serializable(with = ProofTierSerializer::class)
enum class ProofTier(override val wire: String, val label: String) : WireEnum {
    Under50k("under_50k", "Under \$50k"),
    From50kTo250k("50k_250k", "\$50k–\$250k"),
    From250kTo1m("250k_1m", "\$250k–\$1m"),
    Over1m("1m_plus", "\$1m+"),
    Unknown("", ""),
}

object ProofTierSerializer : WireEnumSerializer<ProofTier>("ProofTier", ProofTier.entries, ProofTier.Unknown)

/** "Proof of funds $50k–$250k". */
fun proofOfFundsText(tier: ProofTier) = "Proof of funds ${tier.label}".trim()
