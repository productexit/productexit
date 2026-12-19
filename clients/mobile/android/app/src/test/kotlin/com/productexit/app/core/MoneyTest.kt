package com.productexit.app.core

import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Test

class MoneyTest {
    private fun us(cents: Long, currency: String = "USD") = formatMoney(cents, currency, Locale.US)

    @Test
    fun `drops a zero fraction and keeps any other`() {
        assertEquals("$64,000", us(6_400_000))
        assertEquals("$64,000.50", us(6_400_050))
        assertEquals("$0", us(0))
        assertEquals("$0.01", us(1))
        assertEquals("-$12.30", us(-1230))
    }

    @Test
    fun `is exact where a double isn't`() {
        assertEquals("$90,071,992,547,409.93", us(9_007_199_254_740_993))
        assertEquals("$92,233,720,368,547,758.07", us(Long.MAX_VALUE))
    }

    @Test
    fun `follows the currency and the locale`() {
        assertEquals("€1,234.56", us(123_456, "EUR"))
        assertEquals("¥1,234", us(1_234, "JPY"))
        assertEquals("1.234,56 €", formatMoney(123_456, "EUR", Locale.GERMANY).replace(' ', ' '))
    }

    @Test
    fun `an unknown currency doesn't crash`() {
        assertEquals("QQQ 1,234.50", us(123_450, "QQQ"))
        assertEquals("nonsense 1", us(100, "nonsense"))
    }

    @Test
    fun `a converted price says it is approximate`() {
        assertEquals("≈ $64,000", formatApproxMoney(6_400_000, "USD", Locale.US))
    }
}
