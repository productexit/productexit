package com.productexit.app.feature.pages

import com.productexit.app.core.net.WireJson
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

internal const val GUIDE =
    """{"slug":"how-to-value-a-saas","title":"How to value a SaaS","description":"Multiples.","date":"2026-03-14","author":"Product Exit","tags":["selling","valuation"]}"""

internal fun sale(
    id: String = "d1", visibility: String = "anonymous", name: String = "null", price: String = "null", category: String = "analytics",
    multiple: String = "320", days: String = "42", badges: String = "\"revenue\",\"domain\"",
) = """
    {"id":"$id","visibility":"$visibility","name":$name,"priceCents":$price,"currency":"USD","category":"$category",
     "categoryLabel":"Analytics","businessModel":"seat_based","mrrBand":"${'$'}5k–${'$'}10k/month","priceBand":"${'$'}50k–${'$'}100k",
     "multipleX100":$multiple,"daysToSell":$days,"completedOn":"2026-11-02T10:00:00Z","badges":[$badges]}
"""

internal val STORY = """
    {"id":"s1","dealId":"d1","dealRef":"PE-1","headline":"From side project to sale","summary":"First part.\n\n  Second part.  \n\n",
     "quotes":[{"text":"Smooth.","author":"Sam","role":"Seller"},{"text":"Great.","author":"Ana","role":""}],
     "timeline":[{"at":"2026-10-01T00:00:00Z","label":"Listed"}],"multipleX100":320,"publishedAt":"2026-11-10T00:00:00Z",
     "sale":${sale()},"sellerConsent":true,"buyerConsent":true}
"""

class PublicTextTest {
    private inline fun <reified T> read(json: String): T = WireJson.decodeFromString(json)

    // Sales

    @Test
    fun `a full sale shows its name and price`() {
        val sale = read<SoldSale>(sale(visibility = "full", name = "\"Acme\"", price = "7500000"))
        assertEquals("Acme", sale.title)
        assertEquals("$75,000", sale.price(Locale.US))
        assertTrue(sale.isPriceExact)
        assertEquals("3.20x annual revenue", sale.multiple)
        assertEquals("Seat based", sale.businessModelText)
        assertEquals(listOf("Revenue verified", "Domain verified"), sale.badgeLabels)
    }

    @Test
    fun `a masked sale stays masked, whatever came with it`() {
        for (visibility in listOf("anonymous", "partial")) {
            val sale = read<SoldSale>(sale(visibility = visibility, name = "\"Secret Co\"", price = "7500000", badges = "\"new_badge\""))
            assertEquals("Analytics software business", sale.title)
            assertEquals("$50k–$100k", sale.price(Locale.US))
            assertFalse(sale.isPriceExact)
            assertTrue(sale.badgeLabels.isEmpty())
        }
    }

    @Test
    fun `no revenue means no multiple`() {
        assertEquals("Revenue $5k–$10k/month · No revenue at sale", read<SoldSale>(sale(multiple = "null", days = "null")).facts)
    }

    @Test
    fun `medians are absent below the minimum sample, even if one came`() {
        fun line(sample: Int, median: String) = read<SoldAggregates>(
            """{"categories":[{"category":"analytics","label":"Analytics","sampleSize":$sample,"medianMultipleX100":$median,"medianDaysToSell":30}],"minSample":5}""",
        ).let { it.line(it.categories[0]) }
        assertEquals("3 sales · median multiple Needs 5 sales", line(3, "250"))
        assertEquals("5 sales · median multiple 3.05x · median 30 days to sell", line(5, "305"))
    }

    @Test
    fun `the category filter puts those with sales first, with counts`() {
        val aggregates = SoldAggregates(
            listOf(SoldCategory("agriculture", "Agriculture"), SoldCategory("crm", "CRM", 1), SoldCategory("analytics", "Analytics", 7)), 5,
        )
        assertEquals(
            listOf("crm" to "CRM (1 sale)", "analytics" to "Analytics (7 sales)", "agriculture" to "Agriculture (no sales yet)"),
            aggregates.choices,
        )
    }

    @Test
    fun `a story reads as on the website`() {
        val story = read<SuccessStory>(STORY)
        assertEquals(listOf("First part.", "Second part."), story.paragraphs)
        assertEquals(listOf("Sam, Seller", "Ana"), story.quotes.map { it.byline })
        assertEquals("Analytics software business sold for $50k–$100k · 3.20x annual revenue · 42 days to sell.", story.outcome(Locale.US))
        assertEquals("a".repeat(160) + "…", story.copy(summary = "a".repeat(161)).excerpt)
    }

    // Guides

    @Test
    fun `a guide keeps its day wherever the phone is, and leaves out one it can't read`() {
        val guide = read<Guide>(GUIDE)
        assertEquals("Mar 14, 2026 · selling, valuation", guide.listLine(Locale.US))
        assertEquals("By Product Exit · Mar 14, 2026", guide.byline(Locale.US))
        assertEquals("selling, valuation", guide.copy(date = "soon").listLine())
    }

    // Profiles

    @Test
    fun `response times round as the website's do`() {
        val times = mapOf(
            3540L to "under an hour", 5400L to "about 2 hours", 5399L to "about 1 hour", 84_600L to "about 1 day",
            216_000L to "about 3 days", 122_400L to "about 1 day", 129_599L to "about 2 days",
        )
        times.forEach { (seconds, text) -> assertEquals(text, responseTime(seconds)) }
    }

    @Test
    fun `an answer is one to a thousand characters`() {
        assertEquals("Write something first.", AnswerKind.problem("  \n "))
        assertNull(AnswerKind.problem("😀".repeat(1000)))
        assertNull(AnswerKind.problem(" " + "a".repeat(1000) + " "))
        assertEquals("Use at most 1,000 characters.", AnswerKind.problem("a".repeat(1001)))
    }

    // Email addresses

    @Test
    fun `addresses are cleaned, and only slips are refused`() {
        assertEquals("a@x.test", EmailText.cleaned(" a @ x.test\n"))
        assertEquals("\"a @ b\"@x.test", EmailText.cleaned("\"a @ b\"@x.test"))
        assertEquals("Enter your email address.", EmailText.problem(""))
        for (good in listOf("a@b", "a.b+c@x.test", "\"a b\"@x.test")) assertNull(good, EmailText.problem(good))
        for (bad in listOf("nope", "a@", "@x.test", "a@@x.test", "a..b@x.test", "a@x.test.", "a b@x.test", "a,b@x.test")) {
            assertEquals(bad, "Enter a valid email address.", EmailText.problem(bad))
        }
    }

    // Valuation figures

    @Test
    fun `money is read exactly, as the website does`() {
        val good = mapOf(
            "0.29" to 29L, "1.15" to 115L, "1,000.1" to 100_010L, "007" to 700L, "$12,345.67" to 1_234_567L, " 148,000 " to 14_800_000L,
            "90071992547409.91" to 9_007_199_254_740_991,
        )
        good.forEach { (text, cents) -> assertEquals(text, cents, ValuationDraft.cents(text)) }
        val bad = listOf(
            "", "$", "1.234", ".5", "5.", "-3", "1e3", "12a", "1.2.3", "90071992547409.92", "99999999999999999999999", "250,50", "1,2345",
        )
        bad.forEach { assertNull(it, ValuationDraft.cents(it)) }
    }

    @Test
    fun `percentages are basis points`() {
        val good = mapOf("30%" to 3000L, "-12.5" to -1250L, "0.01" to 1L, "100" to 10_000L, " 4 " to 400L)
        good.forEach { (text, bps) -> assertEquals(text, bps, ValuationDraft.bps(text)) }
        listOf("", "-", "--5", "+5", "1.234", "five").forEach { assertNull(it, ValuationDraft.bps(it)) }
    }

    @Test
    fun `each problem is on its field`() {
        val draft = draft(mrr = "abc", ttm = "1.234", growth = "x", churn = "101", margin = "120", age = "", hours = "200", top = "-1")
        assertNull(draft.inputs())
        assertEquals(
            mapOf(
                ValuationField.Mrr to "Monthly recurring revenue isn’t a valid amount.",
                ValuationField.Ttm to "Trailing 12-month revenue isn’t a valid amount.",
                ValuationField.Growth to "12-month growth isn’t a valid percentage.",
                ValuationField.Churn to "Monthly churn must be between 0% and 100%.",
                ValuationField.Margin to "Profit margin must be a percentage of at most 100%.",
                ValuationField.AgeMonths to "Business age must be a number of months.",
                ValuationField.OwnerHours to "Owner hours per week must be between 0 and 168.",
                ValuationField.TopCustomer to "Largest customer’s share must be between 0% and 100%.",
            ),
            draft.problems(),
        )
        assertEquals(
            mapOf(ValuationField.Mrr to "Enter your monthly recurring revenue or your trailing 12-month revenue."),
            draft(mrr = "0").problems(),
        )
        assertEquals(setOf(ValuationField.AgeMonths, ValuationField.OwnerHours), draft(age = "1201", hours = "1234567").problems().keys)
        assertTrue(draft(churn = "0", margin = "-500", age = "1200", hours = "168", top = "100").problems().isEmpty())
    }

    @Test
    fun `an estimate reads as on the website, ties rounding up`() {
        assertEquals("$336,000", ValuationText.dollars(33_600_000, Locale.US))
        assertEquals("$420,001", ValuationText.dollars(42_000_050, Locale.US))
        assertEquals("$420,000", ValuationText.dollars(42_000_049, Locale.US))
        val multiples = mapOf(2.8 to "2.8×", 2.25 to "2.3×", 3.25 to "3.3×", 0.45 to "0.5×", 0.15 to "0.1×", 3.0 to "3.0×")
        multiples.forEach { (value, text) -> assertEquals(text, ValuationText.multiple(value)) }
        val deltas = mapOf(
            0.4 to "+0.4×", -0.25 to "−0.25×", 1.2 to "+1.2×", 0.125 to "+0.13×", -0.125 to "−0.13×", 0.995 to "+0.99×", 9.995 to "+9.99×",
        )
        deltas.forEach { (value, text) -> assertEquals(text, ValuationText.delta(value)) }
    }
}

/** Typed as on the website's form. */
internal fun draft(
    mrr: String = "10,000", ttm: String = "", growth: String = "", churn: String = "3", margin: String = "25", age: String = "24",
    hours: String = "20", top: String = "15",
) = ValuationDraft(ValuationField.entries.zip(listOf(mrr, ttm, growth, churn, margin, age, hours, top)).toMap())
