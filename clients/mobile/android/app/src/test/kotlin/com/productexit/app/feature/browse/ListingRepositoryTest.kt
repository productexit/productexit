package com.productexit.app.feature.browse

import com.productexit.app.TestApi
import com.productexit.app.core.SettingsRepository
import com.productexit.app.model.AssetType
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ListingRepositoryTest {
    private fun TestApi.listings(chosen: String? = null, device: String? = "EUR") =
        ListingRepository(api, SettingsRepository(api) { now }, { chosen }, { device })

    private fun TestApi.settings(json: String) = on("/api/v1/settings") { TestApi.json(json) }

    /** What they chose in Account comes first. The server refuses a currency it doesn't know, so that is never asked for. */
    @Test
    fun `prices are in the chosen currency, else the device's, if the server converts to it`() = TestApi().use { t ->
        runBlocking {
            t.on("/api/v1/settings") { TestApi.error(500, "INTERNAL") }
            val listings = t.listings()
            assertNull(listings.currency())
            t.settings("""{"supportedCurrencies":["USD","EUR"]}""")
            assertEquals("EUR", listings.currency()) // asked again after the failure
            assertEquals("USD", t.listings(chosen = "USD").currency())
            assertNull(t.listings(chosen = "XXX").currency())
            assertNull(t.listings(device = "JPY").currency())
        }
    }

    @Test
    fun `asks for pages and counts with the whole filter`() = TestApi().use { t ->
        t.on("/api/v1/listings") { TestApi.json("""{"listings":[],"total":41,"limit":1,"offset":0}""") }
        t.on("/api/v1/listings/facets") { TestApi.json("""{"techStacks":[{"name":"Go","count":2}]}""") }
        runBlocking {
            val filter = ListingFilter(categories = listOf("legal"), minPrice = 5, currency = "EUR")
            t.listings().page(filter, 48)
            assertEquals(41, t.listings().count(filter))
            assertEquals(
                listOf("limit=24&offset=48", "limit=1&offset=0").map { "category=legal&minPriceCents=500&currency=EUR&sort=newest&$it" },
                t.calls("/api/v1/listings").map { it.query },
            )
            assertEquals(listOf("Go"), t.listings().techStacks())
        }
    }

    @Test
    fun `channels are offered only while they can be listed`() = TestApi().use { t ->
        runBlocking {
            val listings = t.listings()
            t.settings("""{"channelListingsEnabled":true}""")
            assertTrue(AssetType.SocialChannel in listings.assetTypes())
            t.settings("""{"channelListingsEnabled":false}""")
            assertEquals(AssetType.entries - AssetType.SocialChannel - AssetType.Unknown, listings.assetTypes())
            // A server that can't filter by type would ignore the choice.
            t.settings("""{"supportedCurrencies":["USD"]}""")
            assertTrue(listings.assetTypes().isEmpty())
        }
    }

    @Test
    fun `reads categories, their intro and the featured strip`() = TestApi().use { t ->
        val legal = """{"category":"legal","label":"Legal","intro":"First  line\n of one.\n\n  Second.\n \n\n","listings":3}"""
        t.on("/api/v1/categories") { TestApi.json("""{"categories":[$legal,{"category":"space","label":"Space","intro":"","listings":0,"extra":1}]}""") }
        t.on("/api/v1/categories/legal") { TestApi.json("""{"category":$legal}""") }
        t.on("/api/v1/listings/featured") { TestApi.json("""{"listings":[]}""") }
        runBlocking {
            assertEquals(listOf("legal", "space"), t.listings().categories().map { it.category })
            assertEquals(listOf("First line of one.", "Second."), t.listings().category("legal").paragraphs)
            t.listings().featured()
            t.listings().featured("legal")
            assertEquals(listOf(null, "category=legal"), t.calls("/api/v1/listings/featured").map { it.query?.ifEmpty { null } })
        }
    }
}
