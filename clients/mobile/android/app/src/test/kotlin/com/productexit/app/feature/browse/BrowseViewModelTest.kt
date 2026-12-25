package com.productexit.app.feature.browse

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.browse.FilterDraft.Field
import com.productexit.app.feature.common.Loadable
import com.productexit.app.model.AssetType
import com.productexit.app.model.Category
import com.productexit.app.model.ListingPage
import com.productexit.app.model.ListingSummary
import com.productexit.app.model.ListingType
import com.productexit.app.model.Stage
import java.io.IOException
import java.time.Instant
import java.util.Locale
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class BrowseViewModelTest {
    private val main = StandardTestDispatcher()
    private val locale = Locale.getDefault()

    @Before fun setUp() {
        Locale.setDefault(Locale.US)
        Dispatchers.setMain(main)
    }

    @After fun tearDown() {
        Dispatchers.resetMain()
        Locale.setDefault(locale)
    }

    /** Pages of two out of [ids], recording what was asked for. */
    private class FakeListings(var ids: List<String> = listOf("a", "b", "c", "d", "e")) : ListingSource {
        val asked = mutableListOf<Pair<ListingFilter, Int>>()
        val counted = mutableListOf<ListingFilter>()
        var failure: ApiException? = null

        /** How long the answer to each request takes. */
        var wait: (ListingFilter) -> Long = { 0 }
        var total: Int? = null
        var priced: String? = null
        var pricedAsked = 0
        var stacks = listOf("Go", "Swift")
        var stackLoads = 0

        override suspend fun page(filter: ListingFilter, offset: Int): ListingPage {
            asked += filter to offset
            val answer = ids
            delay(wait(filter))
            failure?.let { throw it }
            return ListingPage(answer.drop(offset).take(2).map(::listing), total ?: answer.size, 2, offset)
        }

        override suspend fun count(filter: ListingFilter): Int {
            counted += filter
            delay(wait(filter))
            failure?.let { throw it }
            return total ?: ids.size
        }

        override suspend fun techStacks(): List<String> {
            stackLoads++
            failure?.let { throw it }
            return stacks
        }

        override suspend fun assetTypes(): List<AssetType> {
            failure?.let { throw it }
            return listOf(AssetType.WebApp, AssetType.MobileApp)
        }

        override suspend fun categories() = listOf(CategoryPage("legal", "Law", listings = 2))
        override suspend fun category(slug: String): CategoryPage = throw ApiException.Http(404, "NOT_FOUND", "No.")
        override suspend fun featured(category: String?) = emptyList<ListingSummary>()
        override suspend fun currency() = priced.also { pricedAsked++ }

        private fun listing(id: String) = ListingSummary(
            id = id, name = id, tagline = "", category = Category.Other, stage = Stage.PreRevenue, listingType = ListingType.FixedPrice,
            askingPriceCents = 1, currency = "USD", publishedAt = Instant.EPOCH, ageMonths = 1,
        )
    }

    private val listings = FakeListings()
    private val person = MutableStateFlow<String?>(null)
    private val currency = MutableStateFlow<String?>(null)
    private fun browse(saved: SavedStateHandle = SavedStateHandle()) = BrowseViewModel(listings, person, currency, saved)
    private val BrowseViewModel.search get() = state.value.search
    private fun BrowseViewModel.ids() = search.listings?.map { it.id }
    private val offline = ApiException.Network(IOException())

    @Test
    fun `browse pages to the end, once each`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        assertEquals(listOf("a", "b"), vm.ids())
        vm.loadMore()
        vm.loadMore()
        advanceUntilIdle()
        assertEquals(listOf("a", "b", "c", "d"), vm.ids())
        vm.loadMore()
        advanceUntilIdle()
        vm.loadMore()
        advanceUntilIdle()
        assertEquals(listOf("a", "b", "c", "d", "e"), vm.ids())
        assertEquals(listOf(0, 2, 4), listings.asked.map { it.second })
    }

    @Test
    fun `an empty page ends the list`() = runTest(main) {
        listings.ids = listOf("a", "b")
        listings.total = 9
        val vm = browse()
        advanceUntilIdle()
        vm.loadMore()
        advanceUntilIdle()
        assertEquals(listOf("a", "b"), vm.ids())
        assertNull(vm.search.nextOffset)
    }

    @Test
    fun `a listing that moves to the next page isn't shown twice`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        listings.ids = listOf("new") + listings.ids
        vm.loadMore()
        advanceUntilIdle()
        assertEquals(listOf("a", "b", "c"), vm.ids())
    }

    @Test
    fun `search waits for a pause in typing`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        vm.setQuery("c")
        advanceTimeBy(200)
        vm.setQuery("cr")
        advanceTimeBy(200)
        vm.setQuery(" crm ")
        assertEquals(listOf("a", "b"), vm.ids()) // the old results stay
        advanceUntilIdle()
        assertEquals(listOf("", "crm"), listings.asked.map { it.first.text })
        assertEquals("5 listings for “crm”", vm.search.summary)
    }

    @Test
    fun `a filter change searches at once, with the whole filter`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        val legal = ListingFilter(categories = listOf("legal"), sort = ListingSort.PriceAsc)
        vm.set(legal)
        advanceTimeBy(10)
        assertEquals(legal to 0, listings.asked.last())
        vm.setQuery("x")
        advanceTimeBy(10)
        assertEquals(2, listings.asked.size)
        advanceUntilIdle()
        assertEquals(legal.copy(text = "x") to 0, listings.asked.last())
    }

    @Test
    fun `the newest search wins`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        listings.wait = { if (it.stage == Stage.PreRevenue) 500 else 10 }
        vm.set(ListingFilter(stage = Stage.PreRevenue))
        advanceTimeBy(5)
        vm.set(ListingFilter(stage = Stage.PostRevenue))
        advanceUntilIdle()
        assertEquals(Stage.PostRevenue, vm.search.shown?.stage)
        // Going back to what is on screen drops the search on its way.
        vm.set(ListingFilter(stage = Stage.PreRevenue))
        advanceTimeBy(5)
        vm.set(ListingFilter(stage = Stage.PostRevenue))
        assertEquals(4, listings.asked.size)
        advanceUntilIdle()
        assertEquals(4, listings.asked.size)
        assertFalse(vm.search.loading)
        assertEquals(Stage.PostRevenue, vm.search.shown?.stage)
    }

    @Test
    fun `a next page of the old filter is dropped`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        listings.wait = { if (it.revenueVerified) 10 else 500 }
        vm.loadMore()
        advanceTimeBy(5)
        vm.set(ListingFilter(revenueVerified = true))
        advanceUntilIdle()
        assertEquals(listOf("a", "b"), vm.ids())
    }

    @Test
    fun `a failed first page can be retried`() = runTest(main) {
        listings.failure = offline
        val vm = browse()
        advanceUntilIdle()
        assertNotNull(vm.search.error)
        assertNull(vm.ids())
        listings.failure = null
        vm.retry()
        advanceUntilIdle()
        assertNull(vm.search.error)
        assertEquals(listOf("a", "b"), vm.ids())
    }

    @Test
    fun `a failed refresh keeps what was there, a failed search doesn't`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        listings.failure = offline
        listings.wait = { 100 }
        vm.refresh()
        advanceTimeBy(10)
        assertTrue(vm.search.refreshing)
        advanceUntilIdle()
        assertFalse(vm.search.refreshing)
        assertNotNull(vm.search.error)
        assertEquals(listOf("a", "b"), vm.ids())
        vm.set(ListingFilter(categories = listOf("legal")))
        advanceUntilIdle()
        assertNull(vm.ids())
        assertNull(vm.search.nextOffset)
        assertNull(vm.search.summary)
    }

    @Test
    fun `a failed next page can be retried`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        listings.failure = offline
        vm.loadMore()
        advanceUntilIdle()
        assertNotNull(vm.search.moreError)
        listings.failure = null
        vm.loadMore()
        advanceUntilIdle()
        assertNull(vm.search.moreError)
        assertEquals(4, vm.ids()?.size)
    }

    @Test
    fun `signing in or out reloads the results, without the last person's`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        listings.wait = { 100 }
        person.value = "ann"
        advanceTimeBy(10)
        assertNull(vm.ids())
        advanceUntilIdle()
        person.value = null
        advanceUntilIdle()
        assertEquals(3, listings.asked.size)
    }

    @Test
    fun `the next person doesn't see what the last one looked for`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        vm.setQuery("crm")
        person.value = "ann"
        advanceUntilIdle()
        assertEquals("crm", vm.filter.value.text) // a visitor's search is theirs when they sign in
        vm.openFilters()
        person.value = null
        advanceUntilIdle()
        person.value = "bob"
        advanceUntilIdle()
        assertEquals(ListingFilter(), vm.filter.value)
        assertEquals("", listings.asked.last().first.text)
        assertNull(vm.filters.state.value.draft)
    }

    @Test
    fun `a search is priced in one currency on every page`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        assertNull(vm.search.currency)
        listings.priced = "EUR"
        vm.loadMore()
        advanceUntilIdle()
        assertNull(listings.asked[1].first.currency) // never converted halfway down
        currency.value = "EUR" // they chose it in their account
        advanceUntilIdle()
        assertEquals("EUR", listings.asked[2].first.currency)
        assertEquals("EUR", vm.search.currency)
        assertEquals(ListingFilter(), vm.search.shown) // what was asked for, not what was sent
        val before = listings.pricedAsked
        vm.set(ListingFilter(minPrice = 5, currency = "GBP"))
        advanceUntilIdle()
        assertEquals("GBP", vm.search.currency)
        assertEquals(before, listings.pricedAsked)
    }

    @Test
    fun `the search and the open filters come back after the app was closed`() = runTest(main) {
        val saved = SavedStateHandle()
        val vm = browse(saved)
        vm.set(ListingFilter(text = "crm", categories = listOf("legal")))
        advanceUntilIdle()
        vm.openFilters()
        vm.filters.change { it.typing(Field.MinPrice, "50x") }
        advanceUntilIdle()

        val again = browse(saved)
        advanceUntilIdle()
        assertEquals(ListingFilter(text = "crm", categories = listOf("legal")), again.filter.value)
        assertEquals("50x", again.filters.state.value.draft?.text(Field.MinPrice))
        assertTrue(again.filters.state.value.hasChanges)
    }

    @Test
    fun `filters apply only without a problem`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        vm.openFilters()
        vm.filters.change { it.typing(Field.MinPrice, "9").typing(Field.MaxPrice, "1") }
        assertFalse(vm.applyFilters())
        assertNotNull(vm.filters.state.value.draft)
        vm.filters.change { it.typing(Field.MaxPrice, "10") }
        assertTrue(vm.applyFilters())
        advanceUntilIdle()
        assertNull(vm.filters.state.value.draft)
        assertEquals(10L, listings.asked.last().first.maxPrice)
    }

    @Test
    fun `the count follows the draft`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        vm.openFilters()
        advanceUntilIdle()
        val sheet = vm.filters.state
        assertEquals("Show 5 results", sheet.value.showLabel)
        assertEquals(listOf("Go", "Swift"), sheet.value.techOptions)
        listings.wait = { 100 }
        listings.total = 1
        vm.filters.change { it.choosing { f -> f.copy(categories = listOf("legal")) } }
        advanceTimeBy(50) // a choice counts at once
        assertEquals(2, listings.counted.size)
        assertEquals("Show results", sheet.value.showLabel)
        advanceUntilIdle()
        assertEquals("Show 1 result", sheet.value.showLabel)
        // Typing waits for a pause.
        vm.filters.change { it.typing(Field.MinPrice, "5") }
        advanceTimeBy(300)
        vm.filters.change { it.typing(Field.MinPrice, "50") }
        advanceUntilIdle()
        assertEquals(listOf(null, null, 50L), listings.counted.map { it.minPrice })
        // A range the wrong way round isn't counted.
        vm.filters.change { it.typing(Field.MaxPrice, "1") }
        advanceUntilIdle()
        assertEquals(3, listings.counted.size)
        assertFalse(sheet.value.counting)
        // Each opening counts afresh.
        vm.filters.close()
        vm.openFilters()
        advanceUntilIdle()
        assertEquals(4, listings.counted.size)
        assertEquals(1, listings.stackLoads)
    }

    @Test
    fun `a failed count shows no number, and what is chosen stays offered`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        vm.set(ListingFilter(techStack = listOf("Rust"), assetTypes = listOf("social_channel")))
        advanceUntilIdle()
        listings.failure = offline
        vm.openFilters()
        advanceUntilIdle()
        val sheet = vm.filters.state
        assertEquals("Show results", sheet.value.showLabel)
        assertFalse(sheet.value.counting)
        assertEquals(listOf("Rust"), sheet.value.techOptions)
        assertEquals(listOf("social_channel"), sheet.value.typeOptions)
        listings.failure = null
        vm.filters.change { it }
        advanceUntilIdle()
        assertEquals("Show 5 results", sheet.value.showLabel)
        assertEquals(listOf("Go", "Swift", "Rust"), sheet.value.techOptions)
        // Early-access listings can use other technologies.
        listings.stacks = listOf("Elixir")
        person.value = "ann"
        advanceUntilIdle()
        assertEquals(listOf("Elixir", "Rust"), sheet.value.techOptions)
    }

    @Test
    fun `offers to save once something narrows the results or nothing is for sale`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        assertNull(vm.state.value.saveOffer)
        vm.set(ListingFilter(sort = ListingSort.PriceAsc)) // narrows nothing
        advanceUntilIdle()
        assertNull(vm.state.value.saveOffer)
        vm.set(ListingFilter(stage = Stage.PreRevenue))
        advanceUntilIdle()
        assertEquals("Save this search", vm.state.value.saveOffer)
        listings.ids = emptyList()
        vm.set(ListingFilter())
        advanceUntilIdle()
        assertEquals("Get listing alerts", vm.state.value.saveOffer)
    }

    @Test
    fun `a category that doesn't exist says so`() = runTest(main) {
        val vm = CategoryViewModel("space", listings, person, currency)
        advanceUntilIdle()
        assertTrue((vm.state.value.page as Loadable.Failed).gone)
        assertEquals(listOf("space"), listings.asked.single().first.categories)
    }
}
