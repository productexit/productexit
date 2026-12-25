package com.productexit.app.model

import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireJson
import com.productexit.app.feature.common.ListingFacts
import com.productexit.app.feature.common.auctionStatus
import java.time.Instant
import java.util.Locale
import kotlinx.serialization.SerializationException
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Before
import org.junit.Test

class ListingTest {
    private val locale = Locale.getDefault()

    @Before fun useUsLocale() = Locale.setDefault(Locale.US)
    @After fun restoreLocale() = Locale.setDefault(locale)

    /** A card as the server sends it, with [extra] fields added or replaced. */
    private fun listing(vararg extra: Pair<String, String>): ListingSummary {
        val fields = linkedMapOf(
            "id" to "\"a1b2c3d4-0000-0000-0000-000000000000\"", "path" to "\"/listings/invoicely-a1b2c3d4\"",
            "name" to "\"Invoicely\"", "logoUrl" to "\"\"", "tagline" to "\"Invoices\"", "category" to "\"finance\"",
            "billingModel" to "\"subscription\"", "stage" to "\"post_revenue\"", "techStack" to "[\"Go\"]",
            "listingType" to "\"fixed_price\"", "askingPriceCents" to "6400000", "auction" to "null", "currency" to "\"USD\"",
            "publishedAt" to "\"2026-12-01T10:00:00Z\"", "ageMonths" to "14", "mrrCents" to "120050", "payingCustomers" to "1200",
            "traction" to "[]", "revenueVerified" to "true", "codeScanPassed" to "false", "domainUnverified" to "false",
            "ndaRequired" to "false", "status" to "\"published\"", "earlyAccess" to "false", "plan" to "\"basic\"", "featured" to "false",
        )
        fields.putAll(extra)
        val json = fields.entries.joinToString(",", "{", "}") { "\"${it.key}\":${it.value}" }
        return WireJson.decodeFromString(json)
    }

    private fun date(text: String): Instant = WireJson.decodeFromString(InstantSerializer, "\"$text\"")

    @Test
    fun `dates decode with and without fractional seconds, in any offset`() {
        val whole = Instant.parse("2026-12-10T12:00:00Z")
        assertEquals(whole, date("2026-12-10T12:00:00Z"))
        assertEquals(whole, date("2026-12-10T05:00:00-07:00"))
        assertEquals(whole.plusMillis(120), date("2026-12-10T12:00:00.12Z"))
        assertEquals(whole.plusNanos(123_456_789), date("2026-12-10T14:00:00.123456789+02:00"))
        assertThrows(SerializationException::class.java) { date("yesterday") }
    }

    @Test
    fun `values this version doesn't know still decode`() {
        val card = listing("category" to "\"space\"", "stage" to "\"profitable\"", "listingType" to "\"raffle\"", "plan" to "\"ultra\"")
        assertEquals(Category.Unknown, card.category)
        assertEquals(Stage.Unknown, card.stage)
        assertEquals(ListingType.Unknown, card.listingType)
        assertEquals(listOf("Age" to "14 mo"), metrics(card))
    }

    @Test
    fun `every known value decodes to itself`() {
        (Category.entries - Category.Unknown).forEach { assertEquals(it, listing("category" to "\"${it.wire}\"").category) }
        (Stage.entries - Stage.Unknown).forEach { assertEquals(it, listing("stage" to "\"${it.wire}\"").stage) }
        (ListingType.entries - ListingType.Unknown).forEach { assertEquals(it, listing("listingType" to "\"${it.wire}\"").listingType) }
    }

    @Test
    fun `figures hidden by an NDA are missing, not zero`() {
        assertEquals(listOf("MRR" to "$1,200.50", "Customers" to "1,200", "Age" to "14 mo"), metrics(listing()))
        val masked = listing("mrrCents" to "null", "payingCustomers" to "null", "ageMonths" to "0")
        assertNull(masked.mrrCents)
        assertEquals(listOf("MRR" to null, "Customers" to null, "Age" to "<1 mo"), metrics(masked))
    }

    @Test
    fun `an auction says how it stands`() {
        val auction = listing(
            "listingType" to "\"auction\"",
            "auction" to """{"startingBidCents":100,"currentBidCents":null,"bidCount":1,"endsAt":"2026-12-12T15:30:00.5Z","reserveMet":true}""",
        ).auction!!
        assertNull(auction.currentBidCents)
        assertEquals("1 bid · 2d 3h left · Reserve met", auctionStatus(auction, Instant.parse("2026-12-10T12:00:00Z")))
        assertEquals("1 bid · 3h 30m left · Reserve met", auctionStatus(auction, Instant.parse("2026-12-12T12:00:00Z")))
        assertEquals("1 bid · Ended · Reserve met", auctionStatus(auction, Instant.parse("2026-12-13T12:00:00Z")))
    }

    private fun metrics(card: ListingSummary) = ListingFacts(card, java.util.Locale.US).metrics.map { it.label to it.value }
}
