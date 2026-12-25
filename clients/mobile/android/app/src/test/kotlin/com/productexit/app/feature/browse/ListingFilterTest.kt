package com.productexit.app.feature.browse

import com.productexit.app.core.net.WireJson
import com.productexit.app.feature.browse.FilterDraft.Field
import com.productexit.app.feature.browse.ListingFilter.Chip
import com.productexit.app.model.ListingType
import com.productexit.app.model.Stage
import java.util.Locale
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The expected values are what the website's own `toApiQuery` and `toSavedQuery` return for the same choices. */
class ListingFilterTest {
    private val everything = ListingFilter(
        text = "crm",
        categories = listOf("developer_tools", "food_and_beverage"),
        billingModels = listOf(BillingModel.Subscription, BillingModel.SeatBased),
        stage = Stage.PostRevenue,
        format = ListingType.Auction,
        minPrice = 50_000,
        maxPrice = 90_000,
        revenueVerified = true,
        codeScanPassed = true,
        currency = "EUR",
        maxChurn = 2.5,
        minNrr = 100.0,
        minGrowth = -5.0,
        minMargin = 0.125,
        techStack = listOf("Go", "React Native"),
        sort = ListingSort.MrrDesc,
    )

    private fun ListingFilter.sent() = query.joinToString("&") { "${it.first}=${it.second}" }

    @Test
    fun `an empty filter sends only the order`() {
        assertEquals("sort=newest", ListingFilter().sent())
        assertEquals("{}", WireJson.encodeToString(ListingFilter().toSaved()))
        assertFalse(ListingFilter().isFiltered)
    }

    @Test
    fun `every choice is sent as the website sends it`() {
        assertEquals(
            "q=crm&category=developer_tools&category=food_and_beverage&billingModel=subscription&billingModel=seat_based" +
                "&stage=post_revenue&listingType=auction&minPriceCents=5000000&maxPriceCents=9000000&revenueVerified=true" +
                "&codeScanPassed=true&currency=EUR&maxChurn=2.5&minNrr=100&minGrowth=-5&minMargin=0.125&techStack=Go" +
                "&techStack=React Native&sort=mrr_desc",
            everything.sent(),
        )
        assertEquals("sort=newest", ListingFilter(stage = Stage.Unknown, format = ListingType.Unknown).sent())
    }

    @Test
    fun `bounds of zero are not sent`() {
        val filter = ListingFilter(minPrice = 0, maxPrice = 0)
        assertEquals("sort=newest", filter.sent())
        assertEquals(SavedSearchQuery(), filter.toSaved())
        assertTrue(filter.chips.isEmpty())
    }

    @Test
    fun `percentages are written and rounded as the website does`() {
        val filter = ListingFilter(maxChurn = 2.505, minNrr = 0.0, minGrowth = -2.505, minMargin = -0.5)
        assertEquals("maxChurn=2.505&minNrr=0&minGrowth=-2.505&minMargin=-0.5&sort=newest", filter.sent())
        val saved = filter.toSaved()
        assertEquals(listOf(251, 0, -250, -50), listOf(saved.maxChurnBps, saved.minNrrBps, saved.minGrowthBps, saved.minMarginBps))
    }

    @Test
    fun `saves what the website saves, with the currency of its bounds`() {
        val web = """{"q":"crm","category":["developer_tools","food_and_beverage"],"billingModel":["subscription","seat_based"],
            "stage":"post_revenue","listingType":"auction","techStack":["Go","React Native"],"minPriceCents":5000000,
            "maxPriceCents":9000000,"revenueVerified":true,"codeScanPassed":true,"maxChurnBps":250,"minNrrBps":10000,
            "minGrowthBps":-500,"minMarginBps":13,"currency":"EUR"}"""
        assertEquals(Json.parseToJsonElement(web), Json.parseToJsonElement(WireJson.encodeToString(everything.toSaved())))
        assertNull(ListingFilter(currency = "EUR").toSaved().currency)
        assertNull(ListingFilter.fromSaved(SavedSearchQuery(currency = "EUR")).currency)
    }

    @Test
    fun `a saved search opens as it was saved`() {
        val filters = listOf(everything.copy(minMargin = 33.25, sort = ListingSort.Newest), ListingFilter(), ListingFilter(assetTypes = listOf("api")))
        for (filter in filters) {
            assertEquals(filter, ListingFilter.fromSaved(WireJson.decodeFromString(WireJson.encodeToString(filter.toSaved()))))
        }
    }

    @Test
    fun `what the app doesn't know is left out of a saved search, but for its types`() {
        val query = """{"stage":"pre_seed","listingType":"raffle","billingModel":["subscription","barter"],"minPriceCents":30,
            "maxPriceCents":12345,"assetType":["podcast_network"]}"""
        val filter = ListingFilter.fromSaved(WireJson.decodeFromString(query))
        // Dropping the type would turn "podcast networks" into "everything".
        assertEquals(ListingFilter(billingModels = listOf(BillingModel.Subscription), maxPrice = 123, assetTypes = listOf("podcast_network")), filter)
        assertEquals("Podcast network", filter.label(filter.chips[0]))
    }

    @Test
    fun `chips can each be removed`() {
        val filter = everything.copy(assetTypes = listOf("mobile_app"))
        assertEquals(17, filter.chips.size)
        assertEquals(Chip.One.Sort, filter.chips.last())
        for (chip in filter.chips) assertEquals("$chip", filter.chips - chip, filter.removing(chip).chips)
        assertNull(filter.removing(Chip.One.Price).currency)
        assertFalse(ListingFilter(sort = ListingSort.PriceAsc).isFiltered)
        assertTrue(ListingFilter(text = "crm").isFiltered)
    }

    @Test
    fun `chip labels`() {
        fun price(min: Long?, max: Long?, currency: String?) =
            ListingFilter(minPrice = min, maxPrice = max).label(Chip.One.Price, fallbackCurrency = currency, locale = Locale.US)
        assertEquals("$50,000–$90,000", price(50_000, 90_000, "USD"))
        assertEquals("Over $50,000", price(50_000, null, "USD"))
        assertEquals("Under 900", price(null, 900, null))
        assertEquals("Under €900", ListingFilter(maxPrice = 900, currency = "EUR").label(Chip.One.Price, locale = Locale.US))
        assertEquals("Food & beverage", everything.label(Chip.Category("food_and_beverage")))
        assertEquals("Law", everything.label(Chip.Category("legal"), categoryName = { "Law" }))
        assertEquals("YouTube channel", everything.label(Chip.Type("social_channel")))
        assertEquals("Growth ≥ -5%", everything.label(Chip.One.MinGrowth))
        assertEquals("Churn ≤ 2.5%", everything.label(Chip.One.MaxChurn))
    }

    @Test
    fun `its name says what it looks for`() {
        val filter = ListingFilter(
            text = " crm ", categories = listOf("developer_tools"), maxPrice = 50_000, currency = "USD", revenueVerified = true, sort = ListingSort.PriceAsc,
        )
        assertEquals("“crm” · Developer tools · Under $50,000 · Verified revenue", filter.searchName(locale = Locale.US))
        assertEquals("All listings", ListingFilter().searchName())
        val long = ListingFilter(text = "😀".repeat(140)).searchName()
        assertEquals(100, long.codePointCount(0, long.length))
    }

    @Test
    fun `reads what is typed as the website does`() {
        assertEquals(50_000L, ListingFilter.price("50,000"))
        assertEquals(12L, ListingFilter.price("$ 1 2"))
        assertEquals(1_000_000_000L, ListingFilter.price("1000000000"))
        for (bad in listOf("", "abc", "1000000001", "٣")) assertNull(bad, ListingFilter.price(bad))
        assertEquals(2.5, ListingFilter.percent(" 2.5 "))
        assertEquals(-5.0, ListingFilter.percent("-5"))
        assertEquals(2.5, ListingFilter.percent("2,5", Locale.FRANCE))
        assertEquals(2.5, ListingFilter.percent("2.5", Locale.FRANCE))
        for (bad in listOf("", "x", "100001", "inf", "NaN", "2,5", "1f", "0x1p3")) assertNull(bad, ListingFilter.percent(bad))
    }

    @Test
    fun `the draft keeps what is typed and says what is wrong on the field`() {
        var draft = FilterDraft.of(ListingFilter(text = "crm", minPrice = 5, maxChurn = 2.5), locale = Locale.US)
        assertEquals(listOf("5", "2.5"), listOf(draft.text(Field.MinPrice), draft.text(Field.MaxChurn)))
        draft = draft.typing(Field.MaxPrice, "3")
        assertEquals(mapOf(Field.MaxPrice to "Min price is higher than max price."), draft.problems)
        assertNull(draft.result)
        draft = draft.typing(Field.MaxPrice, "1000000001")
        assertEquals(mapOf(Field.MaxPrice to "Enter at most 1,000,000,000."), draft.problems)
        draft = draft.typing(Field.MaxPrice, "abc")
        assertEquals(mapOf(Field.MaxPrice to "Enter a whole number."), draft.problems)
        draft = draft.typing(Field.MaxPrice, "").typing(Field.MinGrowth, "-101").typing(Field.MinNrr, "x")
        assertEquals(
            mapOf(Field.MinGrowth to "Growth must be between -100% and 10000%.", Field.MinNrr to "Enter a percentage, such as 2.5."),
            draft.problems,
        )
        draft = draft.typing(Field.MinGrowth, "-5").typing(Field.MinNrr, "")
            .choosing { it.copy(categories = listOf("legal"), minGrowth = 99.0) } // the typed field wins
        assertEquals(ListingFilter(text = "crm", categories = listOf("legal"), minPrice = 5, maxChurn = 2.5, minGrowth = -5.0), draft.result)
        assertEquals(ListingFilter(text = "crm"), draft.reset().result)
        assertEquals("", draft.reset().text(Field.MinPrice))
        // It survives the app being closed.
        assertEquals(draft, WireJson.decodeFromString<FilterDraft>(WireJson.encodeToString(draft)))
    }

    @Test
    fun `the draft stamps the currency its bounds are typed in`() {
        val draft = FilterDraft.of(ListingFilter(), "EUR")
        assertNull(draft.result?.currency) // without bounds the search picks the person's currency
        assertEquals("EUR", draft.typing(Field.MinPrice, "500").result?.currency)
        assertNull(draft.typing(Field.MinPrice, "500").typing(Field.MinPrice, "").result?.currency)
        // Bounds already applied keep theirs.
        assertEquals("GBP", FilterDraft.of(ListingFilter(minPrice = 5, currency = "GBP"), "EUR").result?.currency)
        assertNull(FilterDraft.of(ListingFilter(minPrice = 5), "EUR").result?.currency)
        assertEquals(1.5, FilterDraft.of(ListingFilter(), locale = Locale.FRANCE).typing(Field.MaxChurn, "1,5").result?.maxChurn)
    }

    @Test
    fun `a search is priced in the person's currency unless its bounds say otherwise`() {
        assertEquals("EUR", ListingFilter().pricedIn("EUR").currency)
        assertNull(ListingFilter().pricedIn(null).currency)
        assertNull(ListingFilter(minPrice = 1).pricedIn("EUR").currency)
        assertEquals("GBP", ListingFilter(minPrice = 1, currency = "GBP").pricedIn("EUR").currency)
    }

    @Test
    fun `finds categories by name or slug and keeps the chosen ones`() {
        val all = listOf(CategoryPage("food_and_beverage", "Food & beverage"), CategoryPage("legal", "Legal"), CategoryPage("real_estate", "Real estate"))
        fun found(text: String, vararg chosen: String) = CategoryPage.matching(text, all, chosen.toList()).map { it.category }
        assertEquals(3, found(" ").size)
        assertEquals(listOf("food_and_beverage"), found("FOOD"))
        assertEquals(listOf("food_and_beverage"), found("and bev"))
        assertEquals(listOf("legal", "real_estate"), found("real", "legal"))
    }

    @Test
    fun `the price note says which currency the bounds are in`() {
        assertTrue(priceNote("EUR", "EUR").startsWith("In EUR, your display currency"))
        assertTrue(priceNote("GBP", "EUR").startsWith("In GBP, the currency these bounds were typed in."))
        assertTrue(priceNote(null, "EUR").startsWith("In each listing's own currency."))
    }

    @Test
    fun `a category page always offers its category`() {
        assertEquals("Save this search", CategoryViewModel.saveOffer("legal", "Legal", isEmpty = false))
        assertEquals("Alert me about Legal", CategoryViewModel.saveOffer("legal", "Legal", isEmpty = true))
        assertEquals("Alert me about this category", CategoryViewModel.saveOffer("other", "Other", isEmpty = true))
    }
}
