package com.productexit.app.core

import java.math.BigDecimal
import java.text.NumberFormat
import java.util.Currency
import java.util.Locale

/**
 * Formats whole cents, exactly: the amount is never a float. A zero fraction is
 * dropped ($64,000), any other is shown in full ($64,000.50).
 */
fun formatMoney(cents: Long, currencyCode: String, locale: Locale = Locale.getDefault()): String {
    val currency = try {
        Currency.getInstance(currencyCode)
    } catch (_: IllegalArgumentException) {
        null
    }
    val digits = currency?.defaultFractionDigits?.coerceAtLeast(0) ?: 2
    val amount = BigDecimal.valueOf(cents, digits)
    val shown = if (amount.stripTrailingZeros().scale() <= 0) 0 else digits
    val format = if (currency != null) NumberFormat.getCurrencyInstance(locale) else NumberFormat.getNumberInstance(locale)
    if (currency != null) format.currency = currency
    // After the currency, which may reset these.
    format.minimumFractionDigits = shown
    format.maximumFractionDigits = shown
    val text = format.format(amount)
    return if (currency != null) text else "$currencyCode $text"
}

/** A converted price, which is always approximate and always says so. */
fun formatApproxMoney(cents: Long, currencyCode: String, locale: Locale = Locale.getDefault()): String =
    "≈ " + formatMoney(cents, currencyCode, locale)
