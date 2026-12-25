package com.productexit.app.feature.pages

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.eventually
import com.productexit.app.feature.blocks.BlocksRepository
import com.productexit.app.feature.blocks.done
import com.productexit.app.feature.blocks.onMain
import com.productexit.app.feature.blocks.switchTo
import com.productexit.app.feature.common.Loadable
import java.time.ZoneOffset
import java.util.Locale
import kotlinx.coroutines.async
import kotlinx.coroutines.yield
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val PROFILE = "/api/v1/profiles/p1"
private const val REVIEWS = "/api/v1/profiles/p1/reviews"
private const val BLOCKS = "/api/v1/me/blocks"
private const val REPLY = "/api/v1/reviews/a/reply"
private const val REPORT = "/api/v1/reviews/a/report"
private const val SOLD = "/api/v1/sold"

private fun review(id: String, published: Boolean = true, hidden: Boolean = false, reply: String? = null) = """
    {"id":"$id","dealId":"d-$id","reviewerId":"r-$id","reviewerName":"Rev $id","reviewerAvatarUrl":"","reviewerRole":"buyer","revieweeId":"p1",
     "rating":5,"accuracy":4,"communication":5,"handover":3,"body":"Good.","createdAt":"2026-11-01T00:00:00Z",
     "publishedAt":${if (published) "\"2026-11-02T00:00:00Z\"" else "null"},"hidden":$hidden,"listingName":"a SaaS business in analytics",
     "reply":${reply?.let { """{"body":"$it","createdAt":"2026-11-03T00:00:00Z"}""" } ?: "null"}}
"""

private fun profile(vararg reviews: String, count: Int = reviews.size, buyer: String = "null", average: String = "4.75", names: String = "Sam|Lee|Founder"): MockResponse {
    val (first, last, headline) = names.split("|")
    return TestApi.json(
        """{"profile":{"id":"p1","displayName":"sam","firstName":"$first","lastName":"$last","headline":"$headline","about":"Hi.",
            "expertise":["Growth"],"avatarUrl":"","backgroundClear":true,"identityVerified":false,"memberSince":"2024-06-15T12:00:00Z",
            "buyer":$buyer,"track":{"dealsAsBuyer":1,"dealsAsSeller":2,"volumeBand":"${'$'}100k–${'$'}500k","ratingAverage":$average,
            "ratingCount":$count,"accuracyAverage":null,"medianResponseSeconds":5400,
            "recentDeals":[{"listingName":"a SaaS business in analytics","role":"seller","completedAt":"2026-11-01T00:00:00Z"}]},
            "reviews":[${reviews.joinToString(",")}]}}""",
    )
}

private fun page(vararg reviews: String, next: String = "null") = TestApi.json("""{"reviews":[${reviews.joinToString(",")}],"nextCursor":$next}""")

private const val BUYER = """
    {"buyerType":"search_fund","companyName":"Acme Capital","about":"","budgetMinCents":5000000,"budgetMaxCents":null,"currency":"USD",
     "categories":["food_and_beverage","developer_tools","pets_and_vets"],"businessModels":["subscription","seat_based"],
     "linkedinUrl":"https://linkedin.com/in/sam","websiteUrl":"javascript:alert(1)","proofOfFunds":true,"proofTier":"250k_1m"}
"""

class PagesTest {
    // Each model starts loading by itself. [yield] lets that begin first, so that the test's own load is the newest.

    private suspend fun TestApi.profile(saved: SavedStateHandle = SavedStateHandle()): ProfileViewModel {
        if (seen.none { it.path == BLOCKS }) on(BLOCKS) { json("""{"blocks":[]}""") }
        return ProfileViewModel("p1", ProfilesApi(api), BlocksRepository(api, session), session, saved).also { yield() }
    }

    private fun json(body: String) = TestApi.json(body)
    private val ProfileViewModel.now get() = state.value
    private val ProfileViewModel.person get() = (now.profile as Loadable.Loaded).value
    private val ProfileViewModel.ids get() = now.reviews.map { it.id }

    @Test
    fun `a profile reads as on the website`() = onMain(user = null) { t ->
        t.on(PROFILE) { profile(review("a"), buyer = BUYER) }
        val vm = t.profile()
        vm.load()
        val person = vm.person
        assertEquals("Sam Lee", person.name)
        assertEquals("Founder · member since 2024", person.subtitle(ZoneOffset.UTC))
        assertEquals("4.8 (1 review)", person.track.rating(Locale.US))
        assertEquals("$100k–$500k total", person.track.volume)
        assertEquals("about 2 hours (median, 90 days)", person.track.responseTime)
        assertEquals(listOf("Sold a SaaS business in analytics"), person.track.recentDeals.map { it.line })
        val buyer = person.buyer!!
        assertEquals("Search fund · Acme Capital", buyer.kindLine)
        assertEquals("Budget from $50,000", buyer.budget(Locale.US))
        assertEquals(listOf("Food & beverage", "Developer tools", "Pets & vets"), buyer.categoryLabels)
        assertEquals("Subscription, Seat-based", buyer.businessModelsText)
        assertEquals("Proof of funds $250k–$1m", buyer.proofText)
        assertEquals(listOf("LinkedIn"), buyer.links.map { it.first })
        val review = vm.now.reviews.single()
        assertEquals("Buyer of a SaaS business in analytics", review.context)
        assertEquals("Listing accuracy 4/5 · Communication 5/5 · Handover 3/5", review.scores)
        assertFalse(vm.isMine(vm.now) || vm.now.hasMore)
        assertTrue(t.calls(BLOCKS).isEmpty())
    }

    @Test
    fun `ratings round as on the website, and nobody is nameless`() = onMain(user = null) { t ->
        t.on(PROFILE) { profile(review("a"), review("b"), average = "4.25") }
        val vm = t.profile()
        vm.load()
        assertEquals("4.3 (2 reviews)", vm.person.track.rating(Locale.US))
        assertEquals(4, vm.person.track.stars)
        assertEquals("4.3 out of 5", vm.person.track.starsLabel)
        t.on(PROFILE) { profile(review("a"), average = "4.5", names = "| |") }
        vm.load()
        assertEquals(5, vm.person.track.stars)
        assertEquals("sam", vm.person.name)
        assertEquals("member since 2024", vm.person.subtitle(ZoneOffset.UTC))
        t.on(PROFILE) { profile(average = "null") }
        vm.load()
        assertEquals("No reviews yet", vm.person.track.rating())
        assertNull(vm.person.track.stars)
    }

    @Test
    fun `reviews page to the end, and hidden or unpublished ones never appear`() = onMain(user = null) { t ->
        t.on(PROFILE) { profile(review("a"), review("h", hidden = true), review("u", published = false), count = 3) }
        t.on(REVIEWS) {
            if ("cursor=c2" in it.query.orEmpty()) page(review("c")) else page(review("a"), review("h2", hidden = true), review("b"), next = "\"c2\"")
        }
        val vm = t.profile()
        vm.load()
        assertEquals(listOf("a"), vm.ids)
        vm.loadMoreNow()
        assertEquals(listOf("a", "b"), vm.ids)
        assertTrue(vm.now.hasMore)
        vm.loadMoreNow()
        assertEquals(listOf("a", "b", "c"), vm.ids)
        assertFalse(vm.now.hasMore)
        assertEquals(listOf("limit=50", "limit=50&cursor=c2"), t.calls(REVIEWS).map { it.query })
    }

    @Test
    fun `more reviews that fail can be tried again`() = onMain(user = null) { t ->
        t.on(PROFILE) { profile(review("a"), count = 2) }
        t.on(REVIEWS) { TestApi.error(500, "INTERNAL", "Down.") }
        val vm = t.profile()
        vm.load()
        vm.loadMoreNow()
        assertEquals("Couldn't load more reviews. Down.", vm.now.moreError)
        assertTrue(vm.now.hasMore && !vm.now.loadingMore)
    }

    @Test
    fun `a profile that is gone says so, and a failed refresh keeps what was there`() = onMain(user = null) { t ->
        t.on(PROFILE) { TestApi.error(500, "INTERNAL", "Down.") }
        val vm = t.profile()
        vm.load()
        assertEquals(Loadable.Failed("Down."), vm.now.profile)
        t.on(PROFILE) { profile(review("a")) }
        vm.load()
        t.on(PROFILE) { TestApi.error(500, "INTERNAL", "Down.") }
        vm.load()
        assertEquals("Down.", (vm.now.profile as Loadable.Loaded).refreshError)
        t.on(PROFILE) { TestApi.error(404, "NOT_FOUND") }
        vm.load()
        assertEquals(Loadable.Failed("This account may have been removed.", gone = true), vm.now.profile)
    }

    @Test
    fun `whether they blocked this person is only ever the signed-in person's`() = onMain(user = "u9") { t ->
        t.on(PROFILE) { profile() }
        t.on(BLOCKS) { TestApi.error(500, "INTERNAL", "Down.") }
        val vm = ProfileViewModel("p1", ProfilesApi(t.api), BlocksRepository(t.api, t.session), t.session, SavedStateHandle())
        eventually { vm.now.blocksError == "We couldn't check whether you blocked this person. Down." }
        t.on(BLOCKS) { json("""{"blocks":[{"userId":"p1","displayName":"Sam","avatarUrl":"","createdAt":"2026-12-19T11:24:48Z"}]}""") }
        vm.loadBlocks()
        eventually { vm.now.blocked == true && vm.now.blocksError == null }
        t.on(BLOCKS) { json("""{"blocks":[]}""") }
        t.switchTo("u8")
        eventually { vm.now.me == "u8" && vm.now.blocked == false }
        val asked = t.calls(BLOCKS).size
        t.switchTo("p1") // Their own profile.
        eventually { vm.now.me == "p1" }
        vm.loadBlocks()
        assertEquals(asked, t.calls(BLOCKS).size)
    }

    @Test
    fun `only the person reviewed can answer`() = onMain(user = "u9") { t ->
        t.on(PROFILE) { profile(review("a")) }
        val vm = t.profile()
        vm.load()
        val review = vm.now.reviews.single()
        assertFalse(vm.canReply(vm.now, review) || vm.canReport(vm.now, review))
        vm.answer(review, AnswerKind.Reply)
        vm.edit("Thanks")
        assertFalse(vm.submitNow())
        assertTrue(t.calls(REPLY).isEmpty())
    }

    @Test
    fun `a reply is posted once, however often it is tapped`() = onMain(user = "p1") { t ->
        val gate = Gate()
        t.on(PROFILE) { profile(review("a")) }
        t.on(REPLY) { gate.hold(); json("""{"review":${review("a", reply = "Thanks!")}}""") }
        val vm = t.profile()
        vm.load()
        vm.answer(vm.now.reviews.single(), AnswerKind.Reply)
        assertFalse(vm.submitNow())
        assertEquals("Write something first.", vm.now.answer?.problem)
        vm.edit("  Thanks!  ")
        val first = async { vm.submitNow() }
        gate.awaitReached()
        assertFalse(vm.submitNow())
        gate.open()
        assertTrue(first.await())
        assertEquals("""{"body":"Thanks!"}""", t.calls(REPLY).single().body)
        val shown = vm.now.reviews.single()
        assertEquals("Thanks!", shown.reply?.body)
        assertFalse(vm.canReply(vm.now, shown))
        assertNull(vm.now.answer)
    }

    @Test
    fun `after a lost answer the reply is read back, never resent`() = onMain(user = "p1") { t ->
        t.on(PROFILE) { profile(review("a")) }
        val vm = t.profile()
        vm.load()
        vm.answer(vm.now.reviews.single(), AnswerKind.Reply)
        vm.edit("Thanks!")
        t.on(REPLY) { MockResponse(code = 504) }
        assertFalse(vm.submitNow())
        assertEquals(ProfileViewModel.UNCONFIRMED, vm.now.answer?.problem)
        assertEquals("Thanks!", vm.now.answer?.text)
        assertEquals(1, t.calls(REPLY).size)
        t.on(REPLY) { TestApi.error(409, "CONFLICT", "You already replied to this review.") }
        t.on(PROFILE) { profile(review("a", reply = "Thanks!")) }
        assertFalse(vm.submitNow())
        assertEquals("Thanks!", vm.now.reviews.single().reply?.body)
        assertNull(vm.now.answer)
    }

    @Test
    fun `a report is sent once, and a refusal says why`() = onMain(user = "p1") { t ->
        t.on(PROFILE) { profile(review("a")) }
        t.on(REPORT) { TestApi.error(400, "OBJECTIONABLE_CONTENT", "Remove the offensive language and try again.") }
        val vm = t.profile()
        vm.load()
        val review = vm.now.reviews.single()
        vm.answer(review, AnswerKind.Report)
        vm.edit(" It names the wrong business. ")
        assertFalse(vm.submitNow())
        assertEquals("Remove the offensive language and try again.", vm.now.answer?.problem)
        t.on(REPORT) { done }
        assertTrue(vm.submitNow())
        assertEquals("""{"reason":"It names the wrong business."}""", t.calls(REPORT).last().body)
        assertEquals(setOf("a"), vm.now.reported)
        assertFalse(vm.canReport(vm.now, review))
    }

    @Test
    fun `an answer being written survives the process ending, and not the person leaving`() = onMain(user = "p1") { t ->
        t.on(PROFILE) { profile(review("a")) }
        val saved = SavedStateHandle()
        val vm = t.profile(saved)
        vm.load()
        vm.answer(vm.now.reviews.single(), AnswerKind.Reply)
        vm.edit("Half a rep")
        eventually { saved.get<String>("form.owner") == "p1" }
        assertEquals("Half a rep", t.profile(saved).now.answer?.text)
        t.switchTo("u2")
        eventually { vm.now.answer == null }
        assertNull(t.profile(saved).now.answer)
    }

    // Sold

    private fun aggregates(sample: Int) = json(
        """{"categories":[{"category":"analytics","label":"Analytics","sampleSize":$sample,"medianMultipleX100":null,"medianDaysToSell":null}],"minSample":5}""",
    )

    private fun sales(vararg rows: String) = json("""{"sales":[${rows.joinToString(",")}]}""")

    private suspend fun TestApi.sold(): SoldViewModel {
        on("$SOLD/aggregates") { aggregates(2) }
        on("$SOLD/stories") { json("""{"stories":[$STORY]}""") }
        return SoldViewModel(SoldApi(api)).also { yield() }
    }

    private val SoldViewModel.ids get() = (state.value.sales as? Loadable.Loaded)?.value?.map { it.id }

    @Test
    fun `sales filter by category, and an old category's answer is dropped`() = onMain(user = null) { t ->
        t.on(SOLD) { sales(sale("d1"), sale("d2")) }
        val vm = t.sold()
        vm.load()
        assertEquals(listOf("d1", "d2"), vm.ids)
        assertNull(t.calls(SOLD).first().query)
        assertFalse(vm.state.value.isNothingSold)
        val gate = Gate()
        t.on(SOLD) {
            if (it.query == "category=analytics") {
                gate.hold()
                sales(sale("old"))
            } else {
                sales(sale("crm1", category = "crm"))
            }
        }
        val slow = async { vm.show("analytics") }
        gate.awaitReached()
        assertEquals("Analytics", vm.state.value.categoryLabel)
        vm.show("crm")
        gate.open()
        slow.await()
        assertEquals(listOf("crm1"), vm.ids)
        assertEquals("crm", vm.state.value.category)
    }

    @Test
    fun `one part of the sold page failing leaves the others`() = onMain(user = null) { t ->
        t.on(SOLD) { TestApi.error(500, "INTERNAL", "Down.") }
        val vm = t.sold()
        vm.load()
        assertEquals(Loadable.Failed("Down."), vm.state.value.sales)
        assertEquals(1, vm.state.value.stories.size)
        t.on(SOLD) { sales() }
        t.on("$SOLD/aggregates") { json("""{"categories":[],"minSample":5}""") }
        t.on("$SOLD/stories") { json("""{"stories":[]}""") }
        vm.load()
        assertTrue(vm.state.value.isNothingSold)
    }

    // Pages that load one thing

    @Test
    fun `a sale, a story and the guides`() = onMain(user = null) { t ->
        t.on("$SOLD/d1") { json("""{"sale":${sale()}}""") }
        t.on("$SOLD/stories/s1") { json("""{"story":$STORY}""") }
        t.on("/api/v1/guides") { json("""{"guides":[$GUIDE]}""") }
        t.on("/api/v1/guides/how-to-value-a-saas") { json("""{"guide":${GUIDE.dropLast(1)},"body":"## Start\n\nText."}}""") }
        val sold = SoldApi(t.api)
        assertEquals("d1", sold.sale("d1").id)
        assertEquals("d1", sold.story("s1").sale.id)
        val guides = GuidesApi(t.api)
        assertEquals("## Start\n\nText.", guides.guide(guides.list().single().slug).body)
    }

    @Test
    fun `a page taken down while open says so`() = onMain(user = null) { t ->
        t.on("$SOLD/d1") { json("""{"sale":${sale()}}""") }
        val vm = PageViewModel("It's gone.") { SoldApi(t.api).sale("d1") }
        yield()
        vm.load()
        t.on("$SOLD/d1") { TestApi.error(500, "INTERNAL", "Down.") }
        vm.load()
        assertEquals("Down.", (vm.state.value as Loadable.Loaded).refreshError)
        t.on("$SOLD/d1") { TestApi.error(404, "NOT_FOUND") }
        vm.load()
        assertEquals(Loadable.Failed("It's gone.", gone = true), vm.state.value)
    }
}
