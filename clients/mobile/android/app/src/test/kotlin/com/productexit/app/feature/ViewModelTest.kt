package com.productexit.app.feature

import com.productexit.app.TestApi
import com.productexit.app.core.net.ApiException
import com.productexit.app.eventually
import com.productexit.app.feature.browse.BrowseViewModel
import com.productexit.app.feature.browse.ListingSource
import com.productexit.app.feature.signin.SignInStep
import com.productexit.app.feature.signin.SignInViewModel
import com.productexit.app.model.Category
import com.productexit.app.model.ListingPage
import com.productexit.app.model.ListingSummary
import com.productexit.app.model.ListingType
import com.productexit.app.model.Stage
import java.io.IOException
import java.time.Instant
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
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
class ViewModelTest {
    private val main = StandardTestDispatcher()

    @Before fun setUp() = Dispatchers.setMain(main)
    @After fun tearDown() = Dispatchers.resetMain()

    /** Pages of two out of [ids], recording what was asked for. */
    private class FakeListings(var ids: List<String> = listOf("a", "b", "c", "d", "e")) : ListingSource {
        val asked = mutableListOf<Pair<String, Int>>()
        var failure: ApiException? = null
        override suspend fun search(query: String, offset: Int): ListingPage {
            asked += query to offset
            failure?.let { throw it }
            return ListingPage(ids.drop(offset).take(2).map(::listing), ids.size, 2, offset)
        }

        private fun listing(id: String) = ListingSummary(
            id = id, name = id, tagline = "", category = Category.Other, stage = Stage.PreRevenue, listingType = ListingType.FixedPrice,
            askingPriceCents = 1, currency = "USD", publishedAt = Instant.EPOCH, ageMonths = 1,
        )
    }

    private val listings = FakeListings()
    private val user = MutableStateFlow<String?>(null)
    private fun browse() = BrowseViewModel(listings, user)
    private fun BrowseViewModel.ids() = state.value.listings?.map { it.id }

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
        vm.setQuery("crm")
        advanceUntilIdle()
        assertEquals(listOf("" to 0, "crm" to 0), listings.asked)
    }

    @Test
    fun `a failed first page can be retried`() = runTest(main) {
        listings.failure = ApiException.Network(IOException())
        val vm = browse()
        advanceUntilIdle()
        assertNotNull(vm.state.value.error)
        assertNull(vm.ids())
        listings.failure = null
        vm.retry()
        advanceUntilIdle()
        assertNull(vm.state.value.error)
        assertEquals(listOf("a", "b"), vm.ids())
    }

    @Test
    fun `a failed refresh keeps what was there`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        listings.failure = ApiException.Network(IOException())
        vm.refresh()
        assertTrue(vm.state.value.refreshing)
        advanceUntilIdle()
        assertFalse(vm.state.value.refreshing)
        assertNotNull(vm.state.value.error)
        assertEquals(listOf("a", "b"), vm.ids())
    }

    @Test
    fun `a failed next page can be retried`() = runTest(main) {
        val vm = browse()
        advanceUntilIdle()
        listings.failure = ApiException.Network(IOException())
        vm.loadMore()
        advanceUntilIdle()
        assertNotNull(vm.state.value.moreError)
        listings.failure = null
        vm.loadMore()
        advanceUntilIdle()
        assertNull(vm.state.value.moreError)
        assertEquals(4, vm.ids()?.size)
    }

    @Test
    fun `signing in or out reloads the results`() = runTest(main) {
        browse()
        advanceUntilIdle()
        user.value = "ann"
        advanceUntilIdle()
        user.value = null
        advanceUntilIdle()
        assertEquals(3, listings.asked.size)
    }

    @Test
    fun `an expired two-factor step goes back to the password`() = TestApi().use { t ->
        Dispatchers.setMain(Dispatchers.Default)
        val vm = SignInViewModel(t.session)
        t.on(TestApi.LOGIN) { TestApi.json("""{"mfaRequired":true,"mfaToken":"m1"}""") }
        t.on(TestApi.MFA) { TestApi.error(401, "MFA_INVALID_CODE", "Wrong code.") }
        runBlocking {
            vm.submitPassword(" ann@example.com ", " secret ")
            eventually { vm.state.value.step == SignInStep.SecondFactor }
            assertEquals("""{"email":"ann@example.com","password":" secret "}""", t.calls(TestApi.LOGIN).single().body)

            vm.submitCode("123 456")
            eventually { vm.state.value.error == "Wrong code." }
            assertEquals(SignInStep.SecondFactor, vm.state.value.step)
            assertEquals("""{"mfaToken":"m1","code":"123456"}""", t.calls(TestApi.MFA).single().body)

            t.on(TestApi.MFA) { TestApi.error(401, "MFA_CHALLENGE_EXPIRED", "Start again.") }
            vm.submitCode("123456")
            eventually { vm.state.value.error == "Start again." }
            assertEquals(SignInStep.Password, vm.state.value.step)
        }
    }
}
