package com.productexit.app.feature.common

import com.productexit.app.core.net.WireJson
import com.productexit.app.feature.common.ListingFacts.Badge
import com.productexit.app.feature.common.ListingFacts.Metric
import com.productexit.app.feature.common.ListingFacts.Price
import com.productexit.app.model.AssetType
import com.productexit.app.model.Auction
import com.productexit.app.model.Category
import com.productexit.app.model.ListingChannel
import com.productexit.app.model.ListingSummary
import com.productexit.app.model.ListingType
import com.productexit.app.model.Stage
import com.productexit.app.model.Traction
import java.time.Instant
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Test

/** The cases of the iPhone app's ListingTests and AssetTypeTests. */
class ListingFactsTest {
    private val listing = ListingSummary(
        id = "1", name = "Acme", tagline = "Invoices for dentists", category = Category.DeveloperTools, stage = Stage.PostRevenue,
        listingType = ListingType.FixedPrice, askingPriceCents = 6_400_000, currency = "USD", publishedAt = Instant.EPOCH,
        ageMonths = 14, mrrCents = 412_000, payingCustomers = 1200, techStack = listOf("Go"), assetType = AssetType.WebApp,
    )
    private val end = Instant.parse("2026-12-10T12:00:00Z")
    private val auction = Auction(startingBidCents = 500_000, bidCount = 0, endsAt = end)

    private fun facts(listing: ListingSummary) = ListingFacts(listing, Locale.US)

    @Test
    fun prices() {
        assertEquals(Price("Asking price", "$64,000", null), facts(listing).price)
        assertEquals("≈ €59,000", facts(listing.copy(displayPriceCents = 5_900_000, displayCurrency = "EUR")).price.approximate)
        assertEquals(null, facts(listing.copy(displayPriceCents = 6_400_000, displayCurrency = "USD")).price.approximate)
        assertEquals(Price("Starting bid", "$5,000", null), facts(listing.copy(auction = auction)).price)
        assertEquals(Price("Current bid", "$7,500.50", null), facts(listing.copy(auction = auction.copy(currentBidCents = 750_050))).price)
    }

    @Test
    fun `time left, in short and spoken`() {
        val busy = auction.copy(bidCount = 1, reserveMet = true)
        for ((seconds, short, spoken) in listOf(
            Triple(-1L, "Ended", "Ended"),
            Triple(30L, "<1m left", "less than a minute left"),
            Triple(300L, "5m left", "5 minutes left"),
            Triple(3660L, "1h 1m left", "1 hour 1 minute left"),
            Triple(2 * 86_400L + 4 * 3600, "2d 4h left", "2 days 4 hours left"),
        )) {
            val now = end.minusSeconds(seconds)
            assertEquals("1 bid · $short · Reserve met", auctionStatus(busy, now, locale = Locale.US))
            assertEquals("1 bid, $spoken, Reserve met", auctionStatus(busy, now, spoken = true, locale = Locale.US))
        }
    }

    @Test
    fun metrics() {
        assertEquals(listOf(Metric("MRR", "$4,120"), Metric("Customers", "1,200"), Metric("Age", "14 mo")), facts(listing).metrics)
        val early = listing.copy(
            stage = Stage.PreRevenue, mrrCents = null, ageMonths = 0,
            traction = listOf(Traction("Users", 5000), Traction("Users", 1), Traction("Stars", 12), Traction("Third", 1)),
        )
        assertEquals(listOf(Metric("Users", "5,000"), Metric("Stars", "12"), Metric("Age", "<1 mo")), facts(early).metrics)
        assertEquals(Metric("MRR", null), facts(listing.copy(mrrCents = null)).metrics.first())
    }

    @Test
    fun badges() {
        val all = listing.copy(
            auction = auction, ndaRequired = true, earlyAccess = true, revenueVerified = true, codeScanPassed = true, domainUnverified = true,
        )
        assertEquals(
            listOf(Badge.Auction, Badge.Nda, Badge.EarlyAccess, Badge.VerifiedRevenue, Badge.CodeScanned, Badge.UnverifiedDomain),
            facts(all).badges,
        )
    }

    @Test
    fun `a channel is never verified revenue or MRR, and has no tech stack`() {
        val channel = facts(
            listing.copy(
                assetType = AssetType.SocialChannel, revenueVerified = true, codeScanPassed = true, domainUnverified = true,
                channel = ListingChannel(subscribers = 120_000, monthlyRevenueCents = 250_000),
            ),
        )
        assertEquals("YouTube channel · Developer tools", channel.kind)
        assertEquals(emptyList<Badge>(), channel.badges)
        assertEquals(emptyList<String>(), channel.techStack)
        assertEquals(
            listOf(Metric("Subscribers", "120,000"), Metric("Monthly views", null), Metric("Monthly revenue", "$2,500")), channel.metrics,
        )
        assertEquals("Developer tools", facts(listing).kind)
    }

    @Test
    fun `values the app doesn't know don't stop a card`() {
        val odd = WireJson.decodeFromString<ListingSummary>(
            """{"id":"1","name":"A","tagline":"","category":"space_travel","stage":"building","listingType":"raffle","askingPriceCents":1,
            "currency":"USD","publishedAt":"2026-12-01T10:00:00.123456Z","ageMonths":3,"assetType":"nft","channel":null,"extra":1}""",
        )
        assertEquals(listOf("Age"), facts(odd).metrics.map { it.label })
        assertEquals("Other", facts(odd).kind)
    }
}
