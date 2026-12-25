package com.productexit.app.feature.account

/** US dollars as typed, to and from cents, with no floating point on the way. */
object DollarAmount {
    sealed interface Parsed {
        data object Empty : Parsed
        data object Invalid : Parsed
        data class Cents(val value: Long) : Parsed
    }

    // Plain digits, or groups of three behind commas or spaces.
    private val pattern = Regex("""([0-9]+|[0-9]{1,3}(?:[, ][0-9]{3})+)(?:\.([0-9]{1,2}))?""")

    /** "$1,250,000", "250 000" or "10000.50". */
    fun parse(text: String): Parsed {
        val typed = text.replace('\u00A0', ' ').replace('\u202F', ' ').trim()
        if (typed.isEmpty()) return Parsed.Empty
        val (whole, fraction) = pattern.matchEntire(typed.removePrefix("$").trim())?.destructured ?: return Parsed.Invalid
        val cents = (whole.filter { it.isDigit() } + fraction.padEnd(2, '0')).toLongOrNull() ?: return Parsed.Invalid
        return Parsed.Cents(cents)
    }

    fun cents(text: String): Long? = (parse(text) as? Parsed.Cents)?.value

    /** "250,000", or "10,000.50" when there are cents. Empty for null. */
    fun text(cents: Long?): String {
        if (cents == null) return ""
        val dollars = (cents / 100).toString().reversed().chunked(3).joinToString(",").reversed()
        val rest = cents % 100
        return if (rest == 0L) dollars else "$dollars.${rest.toString().padStart(2, '0')}"
    }
}
