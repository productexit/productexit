package com.productexit.app.feature.offers

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.eventually
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.listing.Draft
import com.productexit.app.feature.listing.Json
import com.productexit.app.feature.listing.MainThread
import com.productexit.app.feature.listing.answer
import com.productexit.app.feature.listing.bodies
import com.productexit.app.feature.listing.captured
import com.productexit.app.feature.listing.denver
import com.productexit.app.feature.listing.edit
import com.productexit.app.feature.listing.fails
import com.productexit.app.feature.listing.followAuction
import com.productexit.app.feature.listing.held
import com.productexit.app.feature.listing.items
import com.productexit.app.feature.listing.listing
import com.productexit.app.feature.listing.listingApi
import com.productexit.app.feature.listing.listingReply
import com.productexit.app.feature.listing.onMain
import com.productexit.app.feature.listing.person
import com.productexit.app.feature.listing.put
import com.productexit.app.feature.listing.signedIn
import com.productexit.app.feature.listing.text
import com.productexit.app.ui.ListingRef
import java.time.Duration
import java.time.Instant
import java.util.Locale
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import com.productexit.app.core.net.WireJson
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

private const val REF = "20000103-0000-4000-8000-000000000103"
private const val LISTING = "/api/v1/listings/$REF"
private const val BIDS = "$LISTING/bids"

private fun auction(change: Json.() -> Unit = {}) = listingReply("auction-anon") { edit("auction", change) }

/** The auction with the viewer's own bid at the top. */
private fun withBid(cents: Long, status: String = "leading", minimum: Long = 5_826_300, endsAt: Instant? = null) = auction {
    val mine: JsonElement = WireJson.parseToJsonElement("""{"alias":"Bidder 3","amountCents":$cents,"createdAt":"2026-12-21T09:31:00-07:00","isViewer":true}""")
    set("bids", JsonArray(listOf(mine) + items("bids")))
    put("currentBidCents", cents)
    put("bidCount", 4)
    put("viewerStatus", status)
    put("minNextBidCents", minimum)
    endsAt?.let { put("endsAt", it.toString()) }
}

/** Ports the iPhone app's `BiddingTests`. */
class BidTest {
    @get:Rule val main = MainThread()

    private suspend fun TestApi.bidding(
        reply: String = auction(), now: Instant = captured, saved: SavedStateHandle = SavedStateHandle(),
    ): BidViewModel {
        answer(LISTING, reply)
        answer(BIDS, """{"listing":{}}""", 201)
        val listings = listingApi(api)
        val model = onMain {
            BidViewModel({ listings.load(ListingRef(REF)) }, listings::bid, session.state.person(), Draft(saved), { now }, Locale.US, denver)
        }
        eventually { model.page.value is Loadable.Loaded }
        return model
    }

    private suspend fun BidViewModel.ask(amount: String = "", acknowledge: Boolean = true) = onMain {
        setAmount(amount)
        setAcknowledged(acknowledge)
        review()
    }

    private suspend fun BidViewModel.bid(amount: String = "") {
        ask(amount)
        onMain { confirm() }
        eventually("${state.value}") { !state.value.placing }
    }

    private val BidViewModel.listing get() = (page.value as Loadable.Loaded).value
    private val BidViewModel.minimum get() = view(listing, captured).minimum

    @Test
    fun `an empty field bids the server's minimum`() = signedIn {
        val model = bidding()
        assertEquals("Minimum bid $57,120", model.minimum)
        model.ask()
        assertEquals("Place a bid of $57,120?", model.state.value.confirming?.title)
        assertEquals(
            "Bids are binding. A bid in the last 10 minutes extends the auction so everyone can respond.", model.state.value.confirming?.message,
        )
        // Staff can raise the step in the settings: the app never works the minimum out itself.
        assertEquals("60,000", AuctionView(bidding(auction { put("minNextBidCents", 6_000_000) }).listing, captured, Locale.US, denver).placeholder)
    }

    @Test
    fun `amounts are whole units, at least the minimum, and checked on the field`() = signedIn {
        val model = bidding()
        for (text in listOf("57,120.50", "abc", "-60000", "1e9", "99999999999999999999")) {
            model.ask(text)
            assertEquals(text, "Enter a whole amount, like 57,120.", model.state.value.amountProblem)
            assertNull(model.state.value.confirming)
        }
        model.ask("57,000")
        assertEquals("Bids must be at least $57,120.", model.state.value.amountProblem)
        onMain { model.setAmount("57,1") }
        assertNull(model.state.value.amountProblem)
        model.ask(" 60000 ")
        assertEquals("Place a bid of $60,000?", model.state.value.confirming?.title)
        model.ask("60,000", acknowledge = false)
        assertEquals("Tick the box to confirm before bidding.", model.state.value.acknowledgementProblem)
        assertTrue(calls(BIDS).isEmpty())
    }

    @Test
    fun `a bid is sent once in the listing's currency, and the listing says what came of it`() = signedIn {
        val model = bidding()
        val gate = held(BIDS) { TestApi.json("{}", 201) }
        answer(LISTING, withBid(5_712_000))
        model.ask("57,120")
        onMain { model.confirm() }
        gate.awaitReached()
        onMain { model.review(); model.confirm() }
        gate.open()
        eventually { model.state.value.result != null }
        assertEquals("Your bid of $57,120 is the highest.", model.state.value.result)
        assertEquals("", model.state.value.amountText)
        assertEquals("Minimum bid $58,263", model.minimum)
        val body = bodies(BIDS).single()
        assertEquals("5712000", body.text("amountCents"))
        assertEquals("USD", body.text("currency"))
        assertTrue("never a visit", calls(LISTING).all { "view=0" in it.query.orEmpty() })
    }

    @Test
    fun `the amount they said yes to is what is sent`() = signedIn {
        val model = bidding()
        model.ask("57,120")
        answer(LISTING, auction { put("minNextBidCents", 6_000_000) }) // outbid while the question was open
        onMain { model.refresh() }
        eventually { model.minimum == "Minimum bid $60,000" }
        onMain { model.setAmount("70,000"); model.confirm() }
        eventually { !model.state.value.placing && calls(BIDS).isNotEmpty() }
        assertEquals("5712000", bodies(BIDS).single().text("amountCents"))
    }

    @Test
    fun `a lost answer is looked for on the listing, and never sent again`() = signedIn {
        val model = bidding()
        fails(BIDS, 502)
        answer(LISTING, withBid(5_712_000))
        model.bid()
        assertEquals("Your bid of $57,120 is the highest.", model.state.value.result)
        assertNull(model.state.value.notice)
        assertEquals(1, calls(BIDS).size)

        val missing = bidding()
        fails(BIDS, 502)
        missing.bid()
        assertEquals("Your bid of $57,120 didn't go through. Try again.", missing.state.value.notice)
        assertNull(missing.state.value.result)
    }

    @Test
    fun `a lost answer that can't be checked is settled by the next read`() = signedIn {
        val model = bidding()
        fails(BIDS, 502)
        fails(LISTING, 503)
        model.bid()
        assertEquals(
            "We couldn't tell whether your bid of $57,120 went through. We'll check when the connection is back.", model.state.value.notice,
        )
        assertEquals("the page still shows the listing", "Minimum bid $57,120", model.minimum)
        answer(LISTING, withBid(5_712_000, status = "outbid", minimum = 6_000_000))
        onMain { model.refresh() }
        eventually { model.state.value.result == "Your bid of $57,120 was placed, but someone has since bid more." }
        assertNull(model.state.value.notice)
        assertEquals(1, calls(BIDS).size)
    }

    @Test
    fun `a read from before the bid is no answer about it`() = signedIn {
        val model = bidding()
        // A read that began before the bid, still on its way when the bid's own answer was lost.
        val old = Gate()
        var first = true
        on(LISTING) {
            if (first) {
                first = false
                old.hold()
                TestApi.json(auction())
            } else {
                TestApi.error(503, "UNKNOWN")
            }
        }
        fails(BIDS, 502)
        onMain { model.refresh() }
        old.awaitReached()
        model.bid()
        val unsure = model.state.value.notice
        assertTrue(unsure!!.startsWith("We couldn't tell"))
        old.open()
        kotlinx.coroutines.delay(100)
        assertEquals(unsure, model.state.value.notice)
    }

    @Test
    fun `a second try of a bid that landed says so`() = signedIn {
        val model = bidding(withBid(5_712_000, minimum = 5_712_000))
        fails(BIDS, 400, "BID_TOO_LOW", "Bids must be at least $58,263.")
        model.bid("57,120")
        assertEquals("Your bid of $57,120 was already placed. It's the highest.", model.state.value.result)
        assertNull(model.state.value.amountProblem)
    }

    @Test
    fun `outbid while typing shows the new minimum and keeps the amount`() = signedIn {
        val model = bidding()
        fails(BIDS, 400, "BID_TOO_LOW", "Bids must be at least $59,000.")
        model.ask("57,120")
        answer(LISTING, auction { put("currentBidCents", 5_780_000); put("minNextBidCents", 5_900_000) })
        onMain { model.confirm() }
        eventually { model.state.value.amountProblem == "Bids must be at least $59,000." }
        assertEquals("Minimum bid $59,000", model.minimum)
        assertEquals("57,120", model.state.value.amountText)
    }

    @Test
    fun `a bid near the end shows the new end`() = signedIn {
        val model = bidding(auction { put("endsAt", (captured + Duration.ofMinutes(5)).toString()) })
        answer(LISTING, withBid(5_712_000, endsAt = captured + Duration.ofMinutes(10)))
        model.bid()
        assertEquals("Your bid of $57,120 is the highest. The auction now ends December 21, 2026 at 9:40 AM.", model.state.value.result)
        assertEquals("10m 0s", model.view(model.listing, captured).clock)
    }

    @Test
    fun `refusals show the server's words where they belong`() = signedIn {
        val cases = listOf(
            Triple("CURRENCY_MISMATCH", 422, true), Triple("VALIDATION_FAILED", 400, true), Triple("USER_BLOCKED", 403, false),
            Triple("SANCTIONS_CHECK_FAILED", 403, false), Triple("CONFLICT", 409, false),
        )
        for ((code, status, onField) in cases) {
            val model = bidding()
            fails(BIDS, status, code, "Said for $code.")
            model.bid()
            assertEquals(code, if (onField) "Said for $code." else null, model.state.value.amountProblem)
            assertEquals(code, if (onField) null else "Said for $code.", model.state.value.notice)
        }
        val model = bidding()
        fails(BIDS, 403, "IDENTITY_REQUIRED", "Verify your identity to bid this much.")
        model.bid()
        assertEquals(listOf(RequirementAction.VerifyIdentity), model.state.value.requirements?.actions)
        assertNull(model.state.value.notice)
    }

    @Test
    fun `nothing is sent once this phone's clock says it ended`() = signedIn {
        val model = bidding(now = Instant.parse("2027-01-01T00:00:00Z"))
        model.ask()
        assertEquals("This auction has ended.", model.state.value.notice)
        val view = model.view(model.listing, Instant.parse("2027-01-01T00:00:00Z"))
        assertFalse(view.isLive)
        assertEquals("the server still takes bids", "This auction is closing.", view.endedText)
        val over = bidding(auction { put("open", false); put("viewerStatus", "leading") })
        assertEquals("Your bid was the highest.", over.view(over.listing, captured).standing)
        assertEquals("This auction has ended.", over.view(over.listing, captured).endedText)
        assertTrue(calls(BIDS).isEmpty())
    }

    @Test
    fun `nothing of the last person's bid stays`() = signedIn {
        val model = bidding()
        fails(BIDS, 502)
        fails(LISTING, 503)
        model.bid("58,000")
        answer(LISTING, withBid(5_800_000))
        session.signOut()
        signIn("bob")
        eventually { model.page.value is Loadable.Loaded }
        assertEquals(BidState(), model.state.value)
    }

    @Test
    fun `the clock in short and aloud`() {
        fun clock(left: Duration) = AuctionView.clockText(left)
        assertEquals("1d 3h", clock(Duration.ofHours(27)))
        assertEquals("4h 12m", clock(Duration.ofMinutes(252)))
        assertEquals("9m 5s", clock(Duration.ofSeconds(545)))
        val view = AuctionView(listing("auction-anon"), captured, Locale.US, denver)
        assertEquals("1 day 23 hours left", view.spokenClock)
        assertEquals("Ends December 23, 2026 at 9:24 AM", view.ends)
    }

    @Test
    fun `the listing is read every 15 seconds, and at its end`() = runTest {
        val end = captured + Duration.ofSeconds(20)
        var now = listing("auction-anon") { edit("auction") { put("endsAt", end.toString()) } }
        val reads = mutableListOf<Long>()
        followAuction({ now }, { captured + Duration.ofMillis(currentTime) }) {
            reads += currentTime
            // A last bid moved the end on, and then it was over.
            if (reads.size == 2) now = listing("auction-anon") { edit("auction") { put("endsAt", (end + Duration.ofMinutes(10)).toString()) } }
            if (reads.size == 3) now = listing("auction-anon") { edit("auction") { put("open", false) } }
        }
        assertEquals(listOf(15_000L, 20_001L, 35_001L), reads)
    }
}
