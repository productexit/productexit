package com.productexit.app.feature.saved

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.core.SettingsRepository
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.WireJson
import com.productexit.app.core.session.SessionState
import com.productexit.app.eventually
import com.productexit.app.feature.browse.ListingFilter
import com.productexit.app.feature.common.Loadable
import com.productexit.app.model.ListingSummary
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import mockwebserver3.MockResponse
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

private const val WATCHLIST = "/api/v1/me/watchlist"
private const val SEARCHES = "/api/v1/me/saved-searches"
private const val INVITATIONS = "/api/v1/me/invitations"

@OptIn(ExperimentalCoroutinesApi::class)
class SavedTest {
    /** Stands in for the main thread. Everything here runs on it, as in the app. */
    private val one = Dispatchers.Default.limitedParallelism(1)

    @Before fun setUp() = Dispatchers.setMain(one)
    @After fun tearDown() = Dispatchers.resetMain()

    private inner class World(val t: TestApi) {
        private val scope = CoroutineScope(t.scope.coroutineContext + one)
        private val settings = SettingsRepository(t.api) { t.now }
        private val me = { (t.session.state.value as? SessionState.SignedIn)?.user?.id }
        val watchlist = Watchlist(scope, t.api, settings, { t.now }, me)
        val searches = SavedSearches(scope, t.api, settings, me)
        val invitations = Invitations(scope, t.api, me)

        suspend fun signIn(id: String) {
            t.signIn(id)
            personChanged()
        }

        suspend fun signOut() {
            t.session.signOut()
            eventually { me() == null }
            personChanged()
        }

        fun personChanged() {
            watchlist.personChanged()
            searches.personChanged()
            invitations.personChanged()
        }

        fun watched(vararg cards: Pair<String, String>) =
            t.on(WATCHLIST) { TestApi.json("""{"listings":[${cards.joinToString(",") { card(it.first, it.second) }}]}""") }

        fun watchCalls(id: String) = t.calls("/api/v1/listings/$id/watch").map { it.method }
        suspend fun loadWatchlist() {
            watchlist.load()
            eventually { (watchlist.state.value as? Loadable.Loaded)?.refreshing == false }
        }
    }

    private fun world(signedIn: Boolean = true, test: suspend World.() -> Unit) = TestApi().use { t ->
        t.on("/api/v1/settings") { TestApi.json("""{"freeSavedSearchLimit":3,"freeWatchlistLimit":25}""") }
        t.on(WATCHLIST) { TestApi.json("""{"listings":[]}""") }
        runBlocking(one) {
            val world = World(t)
            if (signedIn) {
                world.signIn("ann")
                eventually { world.watchlist.state.value is Loadable.Loaded }
            }
            world.test()
        }
    }

    private fun card(id: String, status: String = "published") = """{"id":"$id","name":"Acme $id","tagline":"","category":"legal",
        "stage":"post_revenue","listingType":"fixed_price","askingPriceCents":1,"currency":"USD",
        "publishedAt":"2026-12-01T10:00:00.123456Z","ageMonths":1,"status":"$status"}"""

    private fun noContent() = MockResponse(code = 204)

    // Watching

    @Test
    fun `a heart changes at once, and a double tap is one request`() = world {
        val gate = Gate()
        t.on("/api/v1/listings/a/watch") {
            gate.hold()
            noContent()
        }
        watchlist.tap("a", true)
        gate.awaitReached()
        assertEquals(setOf("a"), watchlist.ids.value)
        watchlist.tap("a", true)
        watchlist.tap("a", false)
        gate.open()
        assertEquals(listOf("PUT"), watchCalls("a"))
        assertEquals(setOf("a"), watchlist.ids.value)
    }

    @Test
    fun `watching and unwatching`() = world {
        t.on("/api/v1/listings/a/watch") { noContent() }
        watchlist.set("a", true)
        assertEquals(setOf("a"), watchlist.ids.value)
        watchlist.set("a", false)
        assertEquals(emptySet<String>(), watchlist.ids.value)
        assertEquals(listOf("PUT", "DELETE"), watchCalls("a"))
    }

    @Test
    fun `a refusal puts the heart back and says why`() = world {
        watchlist.tap("a", true)
        eventually { watchlist.problem.value != null }
        assertEquals(WatchProblem("Couldn't watch this listing", "No."), watchlist.problem.value)
        assertEquals(emptySet<String>(), watchlist.ids.value)
        watchlist.clearProblem()

        watched("a" to "published")
        loadWatchlist()
        t.on("/api/v1/listings/a/watch") { TestApi.error(403, "FORBIDDEN") }
        watchlist.tap("a", false)
        eventually { watchlist.problem.value != null }
        assertEquals("Couldn't stop watching this listing", watchlist.problem.value?.title)
        assertEquals(setOf("a"), watchlist.ids.value)
    }

    @Test
    fun `over the free limit it says so, and never offers an upgrade`() = world {
        t.on("/api/v1/listings/a/watch") { TestApi.error(403, "MEMBERSHIP_REQUIRED", "Upgrade to Pro for more.") }
        watchlist.tap("a", true)
        eventually { watchlist.problem.value != null }
        assertEquals(
            WatchProblem("This needs a Pro membership.", "The free plan watches up to 25 listings. Remove one to watch another."),
            watchlist.problem.value,
        )
        // The listing page shows the error itself.
        val error = runCatching { watchlist.set("a", true) }.exceptionOrNull() as ApiException
        assertEquals("This needs a Pro membership. The free plan watches up to 25 listings. Remove one to watch another.", error.message)
        assertEquals(emptySet<String>(), watchlist.ids.value)
    }

    @Test
    fun `without the limit it still says it needs Pro`() = world {
        t.on("/api/v1/settings") { TestApi.error(500, "INTERNAL") }
        t.on("/api/v1/listings/a/watch") { TestApi.error(403, "MEMBERSHIP_REQUIRED", "Upgrade to Pro.") }
        watchlist.tap("a", true)
        eventually { watchlist.problem.value != null }
        assertEquals("Remove one to watch another.", watchlist.problem.value?.message)
    }

    @Test
    fun `a lost answer asks the server what it did`() = world {
        t.on("/api/v1/listings/a/watch") { TestApi.error(502, "BAD_GATEWAY") }
        watched("a" to "published")
        watchlist.tap("a", true)
        eventually { watchlist.problem.value != null && watchlist.ids.value == setOf("a") }
        assertEquals(1, watchCalls("a").size)
    }

    @Test
    fun `listings no longer for sale stay, labelled`() {
        fun listing(status: String) = WireJson.decodeFromString<ListingSummary>(card("a", status))
        val statuses = listOf("published", "sold", "withdrawn", "under_offer", "ended", "removed", "paused_forever").map(::listing)
        assertEquals(
            listOf(null, "Sold", "Withdrawn", "Under offer", "Auction ended", "No longer listed", "No longer listed"),
            statuses.map { it.watchLabel },
        )
        assertEquals(listOf(false, true, true, false, false, true, false), statuses.map { it.isGone })
    }

    @Test
    fun `the list loads once, and again after a heart changed or a minute passed`() = world {
        fun loads() = t.calls(WATCHLIST).size
        watchlist.loadIfStale()
        watchlist.freshen()
        assertEquals(1, loads())
        t.on("/api/v1/listings/a/watch") { noContent() }
        watchlist.set("a", true)
        watchlist.freshen() // the tap already says what the heart shows
        assertEquals(1, loads())
        watched("a" to "published")
        watchlist.loadIfStale()
        eventually { loads() == 2 && (watchlist.state.value as Loadable.Loaded).value.size == 1 }
        t.now += 61_000
        watched("a" to "published", "b" to "published") // watched on the website
        watchlist.freshen()
        eventually { watchlist.ids.value == setOf("a", "b") }
    }

    @Test
    fun `a failed load is tried again, and a failed refresh keeps the list`() = world(signedIn = false) {
        t.on(WATCHLIST) { TestApi.error(500, "INTERNAL", "Try again later.") }
        signIn("ann")
        eventually { watchlist.state.value == Loadable.Failed("Try again later.") }
        watched("a" to "published")
        watchlist.freshen()
        eventually { watchlist.ids.value == setOf("a") }
        t.on(WATCHLIST) { TestApi.error(500, "INTERNAL", "Try again later.") }
        watchlist.load()
        eventually { (watchlist.state.value as? Loadable.Loaded)?.refreshError == "Try again later." }
        assertEquals(setOf("a"), watchlist.ids.value)
    }

    @Test
    fun `nothing of one person's is shown to the next`() = world {
        watched("a" to "published")
        loadWatchlist()
        val gate = Gate()
        t.on("/api/v1/listings/b/watch") {
            gate.hold()
            noContent()
        }
        val answer = t.scope.async(one) { runCatching { watchlist.set("b", true) } }
        gate.awaitReached()
        watched("c" to "published")
        signOut()
        assertEquals(emptySet<String>(), watchlist.ids.value)
        signIn("bob")
        gate.open()
        answer.await()
        eventually { watchlist.ids.value == setOf("c") }
        assertNull(watchlist.problem.value)
    }

    @Test
    fun `signed out nothing is asked`() = world(signedIn = false) {
        watchlist.freshen()
        watchlist.load()
        assertTrue(runCatching { watchlist.set("a", true) }.exceptionOrNull() is ApiException.SignedOut)
        assertTrue(t.calls(WATCHLIST).isEmpty() && watchCalls("a").isEmpty())
    }

    // Saved searches

    private fun search(id: String, name: String = "Dev tools", frequency: String = "daily", paused: Boolean = false) =
        """{"id":"$id","name":"$name","query":{},"alertFrequency":"$frequency","lastAlertedAt":null,"createdAt":"2026-12-19T11:24:48.938114-07:00","paused":$paused}"""

    private fun World.searches(vararg rows: String, onPost: () -> MockResponse = { TestApi.error(500, "INTERNAL") }) = t.on(SEARCHES) {
        if (it.method == "POST") onPost() else TestApi.json("""{"searches":[${rows.joinToString(",")}]}""")
    }

    private fun World.savedIds() = (searches.searches.value as? Loadable.Loaded)?.value?.map { it.id }
    private suspend fun World.loadSearches() {
        searches.load()
        eventually { savedIds() != null }
    }

    private fun World.newForm(filter: ListingFilter = ListingFilter(), saved: SavedStateHandle = SavedStateHandle()) =
        SearchFormViewModel(searches, "ann", "All listings", AlertFrequency.Daily, filter, null, saved)

    private suspend fun SearchFormViewModel.saveAndWait(): SearchFormState {
        save()
        eventually { !state.value.working }
        return state.value
    }

    @Test
    fun `saving sends the name, the filter and how often, once`() = world {
        searches(search("s0")) { TestApi.json("""{"search":${search("s1", "My search")}}""", 201) }
        loadSearches()
        val form = newForm(ListingFilter(categories = listOf("legal"), maxPrice = 5, currency = "EUR"))
        form.setName("  My search ")
        assertTrue(form.state.value.hasChanges)
        form.save()
        val state = form.saveAndWait()
        assertTrue(state.saved && !state.hasChanges)
        assertEquals(
            """{"name":"My search","query":{"category":["legal"],"maxPriceCents":500,"currency":"EUR"},"alertFrequency":"daily"}""",
            t.calls(SEARCHES).single { it.method == "POST" }.body,
        )
        assertEquals(listOf("s1", "s0"), savedIds())
    }

    @Test
    fun `what needs Pro is said without an offer`() = world {
        searches { TestApi.error(403, "MEMBERSHIP_REQUIRED", "Upgrade to Pro.") }
        val form = newForm()
        assertEquals(
            SaveResult.Refused(notice = "This needs a Pro membership. The free plan keeps 3 saved searches. Delete one to save another."),
            form.saveAndWait().problems,
        )
        form.setFrequency(AlertFrequency.Instant)
        assertEquals(SaveResult.Refused(frequency = "This needs a Pro membership. Choose daily or weekly alerts."), form.saveAndWait().problems)
    }

    @Test
    fun `the name is checked before sending`() = world {
        searches { TestApi.error(400, "VALIDATION_FAILED", "Name must be at most 100 characters.") }
        val form = newForm()
        form.setName("  ")
        assertEquals("Enter a name.", form.saveAndWait().problems.name)
        form.setName("é".repeat(101))
        assertEquals("Use at most 100 characters.", form.saveAndWait().problems.name)
        assertTrue(t.calls(SEARCHES).isEmpty())
        form.setName("Fine")
        assertEquals("Name must be at most 100 characters.", form.saveAndWait().problems.name)
    }

    @Test
    fun `a lost answer to a new search says it may be saved and reads the list`() = world {
        searches(search("s1")) { TestApi.error(502, "BAD_GATEWAY", "Try again.") }
        val state = newForm().saveAndWait()
        assertFalse(state.saved)
        assertTrue(state.problems.notice!!.contains("It may have been saved"))
        eventually { savedIds() == listOf("s1") }
        assertEquals(1, t.calls(SEARCHES).count { it.method == "POST" })
    }

    @Test
    fun `editing sends only what changed`() = world {
        val old = WireJson.decodeFromString<SavedSearch>(search("s1", "Old"))
        t.on("$SEARCHES/s1") { TestApi.json("""{"search":${search("s1", "Old", "weekly")}}""") }
        fun form() = SearchFormViewModel(searches, "ann", old.name, old.alertFrequency, null, old, SavedStateHandle())
        assertTrue(form().saveAndWait().saved)
        assertTrue(t.calls("$SEARCHES/s1").isEmpty())
        val form = form()
        form.setFrequency(AlertFrequency.Weekly)
        assertTrue(form.saveAndWait().saved)
        assertEquals("""{"alertFrequency":"weekly"}""", t.calls("$SEARCHES/s1").single().body)
        t.on("$SEARCHES/s1") { TestApi.error(404, "NOT_FOUND") }
        val gone = form()
        gone.setName("New")
        assertEquals("This search was deleted, perhaps on another device.", gone.saveAndWait().problems.notice)
    }

    @Test
    fun `what was typed comes back after the app was closed`() = world {
        val saved = SavedStateHandle()
        newForm(saved = saved).apply {
            setName("Mine")
            setFrequency(AlertFrequency.Weekly)
        }
        val state = newForm(saved = saved).state.value
        assertEquals("Mine" to AlertFrequency.Weekly, state.name to state.frequency)
        assertTrue(state.hasChanges)
    }

    @Test
    fun `a form started for someone else sends nothing`() = world {
        val form = newForm()
        signOut()
        assertEquals("Your sign-in changed. Close this and try again.", form.saveAndWait().problems.notice)
        assertTrue(t.calls(SEARCHES).isEmpty())
    }

    @Test
    fun `a row goes only once the server agrees, and a double tap is one request`() = world {
        searches(search("s1"), search("s2"))
        loadSearches()
        t.on("$SEARCHES/s1") { TestApi.error(409, "CONFLICT", "Not now.") }
        searches.delete("s1")
        searches.delete("s1")
        eventually { searches.work.value.problems["s1"] == "Not now." }
        assertEquals(1, t.calls("$SEARCHES/s1").size)
        assertEquals(listOf("s1", "s2"), savedIds())
        t.on("$SEARCHES/s1") { TestApi.error(404, "NOT_FOUND") } // deleted on another device
        searches(search("s2"))
        searches.delete("s1")
        eventually { savedIds() == listOf("s2") && searches.work.value == SearchesWork(limit = 3) }
    }

    @Test
    fun `a paused search says why`() {
        val paused = WireJson.decodeFromString<SavedSearch>(search("s1", paused = true))
        assertEquals(
            "Paused. The free plan sends alerts for 3 saved searches, and this one is over that, so it sends no alerts. Delete an older one to start it again.",
            paused.pausedReason(3),
        )
        assertTrue(paused.pausedReason(null)!!.startsWith("Paused. This search is over the free plan's limit, so it sends no alerts."))
        assertNull(paused.copy(paused = false).pausedReason(3))
        val now = Instant.parse("2026-12-20T12:00:00Z")
        assertEquals("Daily digest · No alerts sent yet", paused.alerts(now))
        assertEquals("Daily digest · Last alert 3 days ago", paused.copy(lastAlertedAt = now.minusSeconds(3 * 86_400)).alerts(now))
        val odd = WireJson.decodeFromString<SavedSearch>(search("s1", frequency = "hourly"))
        assertEquals("No alerts sent yet", odd.alerts(now))
        // As the edit form's route carries it.
        val sent = paused.copy(lastAlertedAt = now)
        assertEquals(sent, WireJson.decodeFromString<SavedSearch>(WireJson.encodeToString(sent)))
    }

    // Invitations

    private fun invitation(id: String, reason: String? = null) =
        """{"id":"$id","createdAt":"2026-12-19T11:24:48.938114-07:00","declinedAt":${reason?.let { "\"2026-12-20T10:00:00Z\"" }},
            "declineReason":${reason?.let { "\"$it\"" }},"listing":${card("a")}}"""

    private suspend fun World.loadInvitations(vararg rows: String) {
        t.on(INVITATIONS) { TestApi.json("""{"invitations":[${rows.joinToString(",")}]}""") }
        invitations.load()
        eventually { invited() != null }
    }

    private fun World.invited() = (invitations.invitations.value as? Loadable.Loaded)?.value

    @Test
    fun `declining sends the reason once, and the card says so`() = world {
        loadInvitations(invitation("i1"), invitation("i2", "tech"), invitation("i3", "teleport"))
        assertEquals(
            listOf(null, "Not interested: the technology doesn’t fit.", "Not interested: another reason."),
            invited()?.map { it.declinedText },
        )
        t.on("$INVITATIONS/i1/decline") { noContent() }
        invitations.decline("i1", DeclineReason.NotBuying)
        invitations.decline("i1", DeclineReason.Price)
        eventually { invited()!![0].declinedText == "Not interested: I’m not buying right now." }
        invitations.decline("i1", DeclineReason.Other)
        assertEquals(listOf("""{"reason":"not_buying"}"""), t.calls("$INVITATIONS/i1/decline").map { it.body })
        assertTrue(invitations.work.value.declining.isEmpty())
    }

    @Test
    fun `a refusal stays on the card, and a lost answer is looked up`() = world {
        loadInvitations(invitation("i1"))
        t.on("$INVITATIONS/i1/decline") { TestApi.error(404, "NOT_FOUND", "Invitation not found.") }
        invitations.decline("i1", DeclineReason.Price)
        eventually { invitations.work.value.problems["i1"] == "Invitation not found." }
        assertFalse(invited()!![0].isDeclined)
        t.on("$INVITATIONS/i1/decline") { TestApi.error(502, "BAD_GATEWAY") }
        t.on(INVITATIONS) { TestApi.json("""{"invitations":[${invitation("i1", "price")}]}""") }
        invitations.decline("i1", DeclineReason.Price)
        eventually { invited()!![0].isDeclined }
        assertEquals(2, t.calls("$INVITATIONS/i1/decline").size)
    }

    @Test
    fun `says whether sellers can invite them`() = world {
        fun profile(saved: Boolean, open: Boolean) =
            t.on("/api/v1/me/buyer-profile") { TestApi.json("""{"profile":{"saved":$saved,"openToInvitations":$open}}""") }
        loadInvitations()
        for ((saved, open, expected) in listOf(
            Triple(false, true, Invitable.NoProfile), Triple(true, false, Invitable.TurnedOff), Triple(true, true, Invitable.Yes),
        )) {
            profile(saved, open)
            invitations.loadIfStale()
            eventually("$expected") { invitations.work.value.invitable == expected }
        }
    }
}
