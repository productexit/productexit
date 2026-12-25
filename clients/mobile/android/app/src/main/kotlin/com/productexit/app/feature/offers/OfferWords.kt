package com.productexit.app.feature.offers

import com.productexit.app.core.formatMoney
import java.math.BigDecimal
import java.text.DecimalFormatSymbols
import java.text.NumberFormat
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.time.temporal.ChronoUnit
import java.util.Currency
import java.util.Locale

/** An amount typed in a currency, read as whole minor units with no floating point. */
object AmountText {
    /**
     * "120,000" or "120000.50" in `USD` is 12000000 or 12000050 cents. Null when it isn't an amount: more minor
     * digits than the currency has, letters, two decimal separators, or too large.
     */
    fun cents(text: String, currency: String, locale: Locale = Locale.getDefault()): Long? {
        val decimal = DecimalFormatSymbols.getInstance(locale).decimalSeparator
        val grouping = separators(locale) - decimal
        val trimmed = text.trim()
        if (!groupsAreSound(trimmed.substringBefore(decimal), grouping)) return null
        val parts = trimmed.filterNot { it in grouping }.split(decimal)
        if (parts.size > 2 || parts[0].isEmpty()) return null
        val digits = fractionDigits(currency)
        val fraction = parts.getOrElse(1) { "" }
        if (fraction.length > digits || (parts[0] + fraction).any { it !in '0'..'9' }) return null
        return (parts[0] + fraction.padEnd(digits, '0')).toLongOrNull()
    }

    /**
     * A separator before the decimal point must sit between groups of digits: one to three first, two or three in the
     * middle (Indian grouping), and three last. So "250,50", which means 250.50 where the comma is the decimal
     * separator, is refused where it is not, instead of being read as 25,050.
     */
    private fun groupsAreSound(whole: String, grouping: Set<Char>): Boolean {
        val groups = whole.split(*grouping.toCharArray())
        return groups.size == 1 || groups.withIndex().all { (index, group) ->
            when (index) {
                0 -> group.length in 1..3
                groups.lastIndex -> group.length == 3
                else -> group.length in 2..3
            }
        }
    }

    private fun separators(locale: Locale) =
        setOf(',', '.', ' ', '\'', '’', '\u00A0', '\u202F', DecimalFormatSymbols.getInstance(locale).groupingSeparator)

    /** As an editable amount: "132,000", with the minor digits only when there are some. */
    fun text(cents: Long, currency: String, locale: Locale = Locale.getDefault()): String {
        val digits = fractionDigits(currency)
        val amount = BigDecimal.valueOf(cents, digits)
        val shown = if (amount.stripTrailingZeros().scale() <= 0) 0 else digits
        return NumberFormat.getNumberInstance(locale).apply {
            minimumFractionDigits = shown
            maximumFractionDigits = shown
        }.format(amount)
    }

    /** Whole units, for a bid: no decimal part. */
    fun wholeCents(text: String, currency: String, locale: Locale = Locale.getDefault()): Long? {
        if (DecimalFormatSymbols.getInstance(locale).decimalSeparator in text || text.count(Char::isDigit) > 12) return null
        return cents(text, currency, locale)
    }

    /** Whole units, rounded up so that it is never below [cents]. */
    fun wholeUnits(cents: Long, currency: String, locale: Locale = Locale.getDefault()): String {
        val unit = unit(currency)
        return NumberFormat.getIntegerInstance(locale).format((cents + unit - 1) / unit)
    }

    internal fun unit(currency: String): Long = BigDecimal.ONE.movePointRight(fractionDigits(currency)).toLong()

    private fun fractionDigits(currency: String): Int =
        runCatching { Currency.getInstance(currency.uppercase()).defaultFractionDigits }.getOrDefault(2).coerceAtLeast(0)
}

/** "That's $15.": an amount as it will be read, under the field while it is typed. */
fun amountPreview(text: String, currency: String, locale: Locale = Locale.getDefault()): String? =
    AmountText.cents(text, currency, locale)?.let { "That's ${formatMoney(it, currency, locale)}." }

/** What is wrong with a typed price, or null. */
fun amountProblem(cents: Long?, currency: String, locale: Locale = Locale.getDefault()): String? = when {
    cents == null -> "Enter an amount in $currency."
    cents < 100 -> "Offer at least ${formatMoney(100, currency, locale)}." // the server's limit
    else -> null
}

/** Longer than the server takes. It counts code points. */
fun lengthProblem(text: String, max: Int): String? =
    if (text.codePointCount(0, text.length) > max) "Use at most ${NumberFormat.getIntegerInstance().format(max)} characters." else null

/**
 * An amount as a person checks it before agreeing to it: "$120,000 (one hundred twenty thousand USD)", so an
 * extra zero can't slip past.
 */
fun amountInWords(cents: Long, currency: String, locale: Locale = Locale.getDefault()): String {
    val unit = AmountText.unit(currency)
    val fraction = cents % unit
    val words = spell(cents / unit) + if (fraction > 0) " and $fraction/$unit" else ""
    return "${formatMoney(cents, currency, locale)} ($words $currency)"
}

private val small = ("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen " +
    "sixteen seventeen eighteen nineteen").split(' ')
private val tens = "x x twenty thirty forty fifty sixty seventy eighty ninety".split(' ')
private val scales = listOf("", " thousand", " million", " billion", " trillion", " quadrillion", " quintillion")

/** In English, as the app's sentences are. */
internal fun spell(number: Long): String {
    if (number == 0L) return small[0]
    fun belowThousand(n: Int): String = listOfNotNull(
        if (n >= 100) "${small[n / 100]} hundred" else null,
        (n % 100).let {
            when {
                it == 0 -> null
                it < 20 -> small[it]
                it % 10 == 0 -> tens[it / 10]
                else -> "${tens[it / 10]}-${small[it % 10]}"
            }
        },
    ).joinToString(" ")
    val groups = generateSequence(number) { it / 1000 }.takeWhile { it > 0 }.map { (it % 1000).toInt() }.toList()
    return groups.withIndex().reversed().filter { it.value > 0 }.joinToString(" ") { belowThousand(it.value) + scales[it.index] }
}

/** An offer's status as the buyer who made it reads it. */
fun buyerOfferLabel(status: OfferStatus, awaiting: OfferSide, paused: Boolean): String = when (status) {
    OfferStatus.Pending -> when {
        paused -> "Paused: the seller is in exclusive talks"
        awaiting == OfferSide.Buyer -> "Seller countered: your move"
        else -> "With the seller"
    }
    OfferStatus.Accepted -> "Accepted"
    OfferStatus.Declined -> "Declined"
    OfferStatus.Withdrawn -> "Withdrawn"
    OfferStatus.Countered -> "Countered"
    OfferStatus.Expired -> "Expired"
    OfferStatus.Unknown -> "Updated"
}

/** "7-day inspection · 30 days of support", or empty when the proposal keeps the listing's terms. */
fun offerTerms(inspectionDays: Int?, supportDays: Int?): String = listOfNotNull(
    inspectionDays?.let { "$it-day inspection" },
    supportDays?.let { "$it ${if (it == 1) "day" else "days"} of support" },
).joinToString(" · ")

/** How dates are written: the person's language and time zone. */
data class DateWords(val locale: Locale = Locale.getDefault(), val zone: ZoneId = ZoneId.systemDefault()) {
    /** "Today, 3:04 pm", "Yesterday", "Dec 3", or "Dec 3, 2025" in another year. */
    fun activity(date: Instant, now: Instant): String {
        val days = ChronoUnit.DAYS.between(date.atZone(zone).toLocalDate(), now.atZone(zone).toLocalDate())
        return when (days) {
            0L -> "Today, ${time(date).lowercase(locale)}"
            1L -> "Yesterday"
            else -> short(date, now)
        }
    }

    /** "Dec 3", with the year when it isn't this year's. */
    fun short(date: Instant, now: Instant): String {
        val day = date.atZone(zone)
        return DateTimeFormatter.ofPattern(if (day.year == now.atZone(zone).year) "MMM d" else "MMM d, yyyy", locale).format(day)
    }

    /** "December 23, 2026". */
    fun long(date: Instant): String = DateTimeFormatter.ofLocalizedDate(FormatStyle.LONG).withLocale(locale).format(date.atZone(zone))

    /** "Dec 21, 2026". */
    fun medium(date: Instant): String = DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(locale).format(date.atZone(zone))

    /** "December 23, 2026 at 9:24 AM". */
    fun dateTime(date: Instant): String = "${long(date)} at ${time(date)}"

    // Newer Androids put a narrow space before AM.
    private fun time(date: Instant): String =
        DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale).format(date.atZone(zone)).replace('\u202F', ' ')
}

/** One negotiation, in words, as the website's offers list and history show it. */
class OfferThreadSummary(thread: OfferThread, now: Instant, private val dates: DateWords = DateWords()) {
    private val money = { cents: Long -> formatMoney(cents, thread.currency, dates.locale) }

    val title = thread.productName

    /** "Seller countered: your move · Dec 3". */
    val status = "${buyerOfferLabel(thread.status, thread.awaiting, thread.pausedAt != null)} · ${dates.short(thread.createdAt, now)}"
    val amount = money(thread.amountCents)
    val history = thread.history.map { step ->
        val mine = step.proposedBy == OfferSide.Buyer
        Step(
            id = step.id,
            line = listOf(
                "${if (mine) "You" else "The seller"} offered ${money(step.amountCents)}",
                offerTerms(step.inspectionDays, step.supportDays),
                dates.activity(step.createdAt, now),
            ).filter { it.isNotEmpty() }.joinToString(" · "),
            message = step.message.ifEmpty { null }?.let { "“$it”" },
            termsNote = step.termsNote.ifEmpty { null },
            isMine = mine,
        )
    }

    /** "Your answer is due by Dec 28." */
    val due: String? = thread.expiresAt?.takeIf { thread.status == OfferStatus.Pending && thread.pausedAt == null }?.let {
        val by = dates.activity(it, now)
        if (thread.awaiting == OfferSide.Buyer) "Your answer is due by $by." else "Waiting for the seller by $by."
    }

    /** @param line "You offered $120,000 · 7-day inspection · Today, 3:04 pm". */
    data class Step(val id: String, val line: String, val message: String?, val termsNote: String?, val isMine: Boolean)
}
