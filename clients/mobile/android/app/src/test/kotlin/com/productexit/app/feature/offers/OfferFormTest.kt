package com.productexit.app.feature.offers

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.TestApi
import com.productexit.app.eventually
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.listing.Draft
import com.productexit.app.feature.listing.Json
import com.productexit.app.feature.listing.MainThread
import com.productexit.app.feature.listing.SendStatus
import com.productexit.app.feature.listing.answer
import com.productexit.app.feature.listing.bodies
import com.productexit.app.feature.listing.fails
import com.productexit.app.feature.listing.held
import com.productexit.app.feature.listing.json
import com.productexit.app.feature.listing.listingApi
import com.productexit.app.feature.listing.listingReply
import com.productexit.app.feature.listing.onMain
import com.productexit.app.feature.listing.pendingOffer
import com.productexit.app.feature.listing.person
import com.productexit.app.feature.listing.put
import com.productexit.app.feature.listing.signedIn
import com.productexit.app.feature.listing.text
import com.productexit.app.feature.listing.viewer
import com.productexit.app.ui.ListingRef
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

/** Ports the iPhone app's `OfferFormTests`. */
class OfferFormTest {
    @get:Rule val main = MainThread()

    private val ref = "20000104-0000-4000-8000-000000000104"
    private val listingPath = "/api/v1/listings/$ref"
    private val offers = "$listingPath/offers"
    private val offerReply = """{"offer":{"id":"o1"}}"""

    private fun TestApi.listing(change: Json.() -> Unit = {}) = answer(listingPath, listingReply("fixed-buyer") { json("viewer", viewer()); change() })

    private suspend fun TestApi.form(asking: Boolean = false, saved: SavedStateHandle = SavedStateHandle(), change: Json.() -> Unit = {}): OfferFormViewModel {
        listing(change)
        val listings = listingApi(api)
        val form = onMain { OfferFormViewModel(asking, { listings.load(ListingRef(ref)) }, OffersApi(api), session.state.person(), Draft(saved), Locale.US) }
        eventually("the listing never loaded") { form.state.value.page is Loadable.Loaded }
        return form
    }

    private suspend fun OfferFormViewModel.submit() = onMain {
        setAcknowledged(true)
        review()
        send()
    }

    private suspend fun OfferFormViewModel.awaitStatus(status: SendStatus) = eventually("${state.value}") { state.value.status == status }

    @Test
    fun `buying at the asking price offers exactly that`() = signedIn {
        answer(offers, offerReply, 201)
        val form = form(asking = true)
        onMain { form.setAmount("1") } // not shown, and not what is sent
        onMain { form.setAcknowledged(true); form.review() }
        assertEquals("Offer the asking price of $132,000?", form.state.value.confirming?.title)
        onMain { form.send() }
        form.awaitStatus(SendStatus.Sent)
        assertEquals("13200000", bodies(offers).single().text("amountCents"))
    }

    @Test
    fun `it sends what the website sends`() = signedIn {
        answer(offers, offerReply, 201)
        val form = form()
        assertEquals("132,000", form.state.value.amountText)
        assertFalse(form.state.value.hasEntries)
        onMain { form.setAmount("120,000"); form.setMessage("  Keen to close this month.  "); form.review() }
        assertEquals("Tick this to send your offer.", form.state.value.problems[OfferField.Acknowledgement])
        assertNull(form.state.value.confirming)
        assertTrue(form.state.value.hasEntries)
        assertEquals("That's $120,000. The asking price is $132,000.", form.state.value.amountHint)
        onMain { form.setAcknowledged(true); form.review() }
        assertEquals(
            "You offer $120,000 (one hundred twenty thousand USD) for Briefwell. The seller can accept, decline or counter it.",
            form.state.value.confirming?.message,
        )
        onMain { form.send() }
        form.awaitStatus(SendStatus.Sent)
        val body = bodies(offers).single()
        assertEquals(setOf("amountCents", "message", "currency"), body.keys)
        assertEquals("12000000", body.text("amountCents"))
        assertEquals("Keen to close this month.", body.text("message"))
        assertEquals("USD", body.text("currency"))
    }

    @Test
    fun `nothing is sent before a yes`() = signedIn {
        val form = form()
        onMain { form.setAcknowledged(true); form.send() }
        assertEquals(SendStatus.Editing, form.state.value.status)
        assertTrue(calls(offers).isEmpty())
    }

    @Test
    fun `a share sale is named only when chosen`() = signedIn {
        answer(offers, offerReply, 201)
        val both = form { json("saleTypesAccepted", """["asset","share"]""") }
        both.submit()
        both.awaitStatus(SendStatus.Sent)
        val chosen = form { json("saleTypesAccepted", """["asset","share"]""") }
        onMain { chosen.setSaleType(SaleType.Share) }
        chosen.submit()
        chosen.awaitStatus(SendStatus.Sent)
        val only = form { json("saleTypesAccepted", """["share"]""") }
        assertTrue("nothing to choose", (only.state.value.page as Loadable.Loaded).value.saleTypes.isEmpty())
        only.submit()
        only.awaitStatus(SendStatus.Sent)
        assertEquals(listOf(null, "share", "share"), bodies(offers).map { it.text("saleType") })
    }

    @Test
    fun `the fields are checked before sending`() = signedIn {
        val form = form()
        onMain { form.setAcknowledged(true); form.setAmount(""); form.review() }
        assertEquals("Enter an amount in USD.", form.state.value.problems[OfferField.Amount])
        onMain { form.setAmount("0.99"); form.review() }
        assertEquals("Offer at least $1.", form.state.value.problems[OfferField.Amount])
        onMain { form.setAmount("1,000"); form.setMessage("é".repeat(2001)); form.review() }
        assertEquals(mapOf(OfferField.Message to "Use at most 2,000 characters."), form.state.value.problems.fields)
        onMain { form.setMessage("a") }
        assertTrue("typing clears it", form.state.value.problems.fields.isEmpty())
        assertTrue(calls(offers).isEmpty())
    }

    @Test
    fun `a double tap sends one offer`() = signedIn {
        val gate = held(offers) { TestApi.json(offerReply, 201) }
        val form = form()
        form.submit()
        gate.awaitReached()
        onMain { form.send(); form.review(); form.send() }
        gate.open()
        form.awaitStatus(SendStatus.Sent)
        onMain { form.review(); form.send() }
        assertEquals(1, calls(offers).size)
    }

    @Test
    fun `a lost answer reads the listing again, and never sends twice`() = signedIn {
        val form = form()
        fails(offers, 502)
        listing { json("viewer", viewer(pendingOffer("o1", 13_200_000, "seller"))) }
        form.submit()
        form.awaitStatus(SendStatus.Sent)
        assertEquals(1, calls(offers).size)
    }

    @Test
    fun `an offer that never arrived can be sent again`() = signedIn {
        val form = form()
        fails(offers, 500)
        form.submit()
        eventually { form.state.value.problems.notice == "Your offer didn't reach the seller. You can send it again." }
        assertEquals(SendStatus.Editing, form.state.value.status)
        answer(offers, offerReply, 201)
        form.submit()
        form.awaitStatus(SendStatus.Sent)
        assertEquals(2, calls(offers).size)
    }

    @Test
    fun `while nobody can tell, nothing is sent until it is checked`() = signedIn {
        val form = form()
        fails(offers, 504)
        fails(listingPath, 503)
        form.submit()
        form.awaitStatus(SendStatus.Unconfirmed)
        assertEquals("We couldn't tell whether your offer reached the seller. Check again before sending another.", form.state.value.problems.notice)
        form.submit()
        assertEquals(1, calls(offers).size)
        listing { json("viewer", viewer(pendingOffer("o1", 13_200_000, "seller"))) }
        onMain { form.checkAgain() }
        form.awaitStatus(SendStatus.Sent)
        assertEquals(1, calls(offers).size)
    }

    @Test
    fun `a refusal is shown and the listing is read again`() = signedIn {
        val form = form()
        on(offers) { TestApi.error(409, "CONFLICT", "This listing isn't taking offers.") }
        listing { put("status", "under_offer") }
        form.submit()
        eventually { (form.state.value.page as Loadable.Loaded).value.closed == "Under offer. A deal is in progress." }
        assertEquals("This listing isn't taking offers.", form.state.value.problems.notice)
    }

    @Test
    fun `what a seller asks for says how to get it`() = signedIn {
        val form = form()
        on(offers) {
            TestApi.json("""{"error":{"code":"BUYER_REQUIREMENTS_NOT_MET","message":"This seller requires proof of funds.","missing":["proof_of_funds"]}}""", 403)
        }
        form.submit()
        eventually { form.state.value.problems.requirements != null }
        assertEquals(listOf(RequirementAction.AddProofOfFunds), form.state.value.problems.requirements?.actions)
        assertNull(form.state.value.problems.notice)
        assertEquals(SendStatus.Editing, form.state.value.status)
    }

    @Test
    fun `an offer already made closes the form`() = signedIn {
        val form = form { json("viewer", viewer(pendingOffer("o1", 12_000_000, "seller"))) }
        assertEquals("Your offer of $120,000 is with the seller.", (form.state.value.page as Loadable.Loaded).value.closed)
    }

    @Test
    fun `what was typed survives the app being ended`() = signedIn {
        val saved = SavedStateHandle()
        val first = form(saved = saved)
        onMain { first.setAmount("125,000"); first.setMessage("Hello") }
        val again = form(saved = SavedStateHandle(saved.keys().associateWith { saved.get<Any>(it) }))
        assertEquals("125,000", again.state.value.amountText)
        assertEquals("Hello", again.state.value.message)
        assertFalse("agreeing is asked for again", again.state.value.acknowledged)
    }

    @Test
    fun `nothing of the last person stays`() = signedIn {
        val form = form()
        onMain { form.setAmount("125,000"); form.setMessage("Hello"); form.setAcknowledged(true) }
        session.signOut()
        signIn("bob")
        eventually { form.state.value.page is Loadable.Loaded && form.state.value.amountText == "132,000" }
        assertEquals("", form.state.value.message)
        assertFalse(form.state.value.acknowledged)
    }

    @Test
    fun `an unfinished buyer profile is pointed out before the first offer`() = signedIn {
        answer("/api/v1/me/buyer-profile", """{"profile":{"completeness":40,"offerCount":0}}""")
        val nudged = form()
        eventually { nudged.state.value.nudge != null }
        assertEquals(
            "Your buyer profile is 40% complete. Finish it so sellers know who you are before your first offer.", nudged.state.value.nudge,
        )
        for (profile in listOf("""{"completeness":40,"offerCount":1}""", """{"completeness":100,"offerCount":0}""")) {
            answer("/api/v1/me/buyer-profile", """{"profile":$profile}""")
            assertNull(OffersApi(api).firstOfferNudge())
        }
    }
}
