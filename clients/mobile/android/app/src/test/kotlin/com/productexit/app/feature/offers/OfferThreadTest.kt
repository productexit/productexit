package com.productexit.app.feature.offers

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.TestApi
import com.productexit.app.core.PublicSettings
import com.productexit.app.core.net.WireJson
import com.productexit.app.eventually
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.listing.Draft
import com.productexit.app.feature.listing.Json
import com.productexit.app.feature.listing.MainThread
import com.productexit.app.feature.listing.SendStatus
import com.productexit.app.feature.listing.answer
import com.productexit.app.feature.listing.bodies
import com.productexit.app.feature.listing.changed
import com.productexit.app.feature.listing.done
import com.productexit.app.feature.listing.fails
import com.productexit.app.feature.listing.fixture
import com.productexit.app.feature.listing.held
import com.productexit.app.feature.listing.onMain
import com.productexit.app.feature.listing.person
import com.productexit.app.feature.listing.put
import com.productexit.app.feature.listing.signedIn
import com.productexit.app.feature.listing.text
import com.productexit.app.model.AssetType
import java.util.Locale
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

private const val THREAD = "40000000-0000-4000-8000-000000000002"
private const val OFFER = "9a0bd01b-80e1-4165-8db0-add6c02564a7"
private const val MINE = "/api/v1/me/offers"

/** The buyer's offers, with Formwell's latest proposal changed. */
private fun mine(change: Json.() -> Unit = {}): String {
    val root = WireJson.parseToJsonElement(fixture("offers-countered")).jsonObject
    val list = root.getValue("offers").jsonArray
    return JsonObject(root + ("offers" to JsonArray(list.mapIndexed { i, offer -> if (i == 0) offer.changed(change) else offer }))).toString()
}

/** Ports the iPhone app's `MyOffersTests`, `OfferResponseTests` and `CounterFormTests`. */
class OfferThreadTest {
    @get:Rule val main = MainThread()

    private val accept = "/api/v1/offers/$OFFER/accept"
    private val decline = "/api/v1/offers/$OFFER/decline"
    private val withdraw = "/api/v1/offers/$OFFER/withdraw"
    private val counter = "/api/v1/offers/$OFFER/counter"

    private suspend fun TestApi.thread(id: String = THREAD, change: Json.() -> Unit = {}): OfferThreadViewModel {
        answer(MINE, mine(change))
        val model = onMain { OfferThreadViewModel(id, OffersApi(api), { "buyer" }, session.state.person(), Locale.US) }
        eventually { model.thread.value is Loadable.Loaded }
        return model
    }

    private val OfferThreadViewModel.shown get() = (thread.value as Loadable.Loaded).value!!
    private suspend fun OfferThreadViewModel.run(action: OfferAction) = onMain {
        ask(action)
        confirm(shown)
    }

    @Test
    fun `offers are listed newest first`() = signedIn {
        val root = WireJson.parseToJsonElement(fixture("offers-countered")).jsonObject
        answer(MINE, JsonObject(root + ("offers" to JsonArray(root.getValue("offers").jsonArray.reversed()))).toString())
        assertEquals(listOf("Formwell", "Briefwell", "ShipLog", "Mailglide", "Pingboard"), OffersApi(api).mine().map { it.productName })
    }

    @Test
    fun `a failed refresh keeps the list, and the next person starts afresh`() = signedIn {
        answer(MINE, mine())
        val list = onMain { OffersViewModel(OffersApi(api), session.state.person()) }
        eventually { list.state.value is Loadable.Loaded }
        fails(MINE, 500, message = "Something went wrong.")
        onMain { list.refresh(pulled = true) }
        eventually { (list.state.value as Loadable.Loaded).refreshError == "Something went wrong." }
        assertEquals(5, (list.state.value as Loadable.Loaded).value.size)
        session.signOut()
        eventually { list.state.value == Loadable.Loading }
        signIn("bob")
        eventually { list.state.value is Loadable.Failed }
    }

    @Test
    fun `a listing's latest proposal opens its negotiation`() = signedIn {
        assertEquals("Formwell", thread(OFFER).shown.productName)
        val missing = thread("gone")
        assertNull((missing.thread.value as Loadable.Loaded).value)
    }

    @Test
    fun `only the side the offer awaits can answer it`() = signedIn {
        val theirs = thread()
        assertEquals(OfferAction.entries, theirs.actions(theirs.shown, theirs.answer.value))
        val waiting = thread { put("awaiting", "seller") }
        assertEquals(listOf(OfferAction.Withdraw), waiting.actions(waiting.shown, waiting.answer.value))
        waiting.run(OfferAction.Accept)
        assertTrue(calls(accept).isEmpty())
        val unsure = thread { put("awaiting", "referee") }
        assertEquals(listOf(OfferAction.Withdraw), unsure.actions(unsure.shown, unsure.answer.value))
        val decided = thread { put("status", "accepted") }
        assertTrue(decided.actions(decided.shown, decided.answer.value).isEmpty())
    }

    @Test
    fun `each is asked first, with the amount in words`() = signedIn {
        val model = thread()
        assertEquals("Accept $143,000?", model.confirmation(OfferAction.Accept, model.shown).title)
        assertEquals(
            "A deal opens at $143,000 (one hundred forty-three thousand USD). You and the seller then sign the agreements in the deal room.",
            model.confirmation(OfferAction.Accept, model.shown).message,
        )
        assertEquals(
            "You decline the seller's counter-offer of $143,000 (one hundred forty-three thousand USD). This ends the negotiation.",
            model.confirmation(OfferAction.Decline, model.shown).message,
        )
        eventually { model.feeLine.value == "Escrow.com fee: paid by the buyer." }
    }

    @Test
    fun `accepting opens the deal`() = signedIn {
        val model = thread()
        answer(accept, """{"dealId":"986a1243"}""", 201)
        model.run(OfferAction.Accept)
        eventually { model.answer.value.result != null }
        assertEquals("You accepted $143,000. Your deal room is open.", model.answer.value.result)
        assertEquals("986a1243", model.answer.value.openedDeal)
        assertEquals("a buyer signs nothing here", "{}", calls(accept).single().body)
        onMain { model.dealShown() }
        assertNull(model.answer.value.openedDeal)
    }

    @Test
    fun `a second tap does nothing`() = signedIn {
        val model = thread()
        val gate = held(decline) { mockwebserver3.MockResponse(code = 204) }
        model.run(OfferAction.Decline)
        gate.awaitReached()
        model.run(OfferAction.Decline)
        model.run(OfferAction.Accept)
        gate.open()
        eventually { model.answer.value.result == "You declined the seller's counter-offer." }
        assertEquals(1, calls(decline).size)
        assertTrue(calls(accept).isEmpty())
    }

    @Test
    fun `a yes to one price is never sent as a yes to another`() = signedIn {
        val model = thread()
        val shown = model.shown
        onMain { model.ask(OfferAction.Accept) }
        answer(MINE, mine { put("id", "newer"); put("amountCents", 15_000_000) })
        onMain { model.refresh() }
        eventually { model.shown.id == "newer" }
        onMain { model.confirm(shown) }
        assertEquals("This negotiation has changed. Look at where it stands now.", model.answer.value.notice)
        assertTrue(calls(accept).isEmpty())
    }

    @Test
    fun `a lost accept finds the deal`() = signedIn {
        val model = thread()
        fails(accept, 502)
        answer(MINE, mine { put("status", "accepted"); put("dealId", "d9") })
        model.run(OfferAction.Accept)
        eventually { model.answer.value.openedDeal == "d9" }
        assertEquals(1, calls(accept).size)
    }

    @Test
    fun `a lost answer counts only when the server shows what it would have done`() = signedIn {
        val changed = "This negotiation has changed. Look at where it stands now."
        val cases = listOf<Triple<OfferAction, String, Json.() -> Unit>>(
            Triple(OfferAction.Withdraw, withdraw) { put("status", "accepted"); put("dealId", "d9") },
            Triple(OfferAction.Withdraw, withdraw) { put("id", "n2"); put("amountCents", 14_400_000) },
            Triple(OfferAction.Withdraw, withdraw) { put("status", "expired") },
            Triple(OfferAction.Decline, decline) { put("status", "withdrawn") },
            Triple(OfferAction.Decline, decline) { put("threadId", "other"); put("id", "other"); put("history", 0); set("history", JsonArray(emptyList())) },
        )
        for ((action, path, now) in cases) {
            val model = thread()
            fails(path, 502)
            answer(MINE, mine(now))
            model.run(action)
            eventually("$action: ${model.answer.value}") { model.answer.value.notice == changed }
            assertNull(model.answer.value.result)
        }
        val model = thread()
        answer(MINE, mine { put("status", "withdrawn") })
        model.run(OfferAction.Withdraw)
        eventually { model.answer.value.result == "You withdrew your offer." }
    }

    @Test
    fun `an answer that did nothing can be tried again`() = signedIn {
        val model = thread()
        fails(withdraw, 500)
        model.run(OfferAction.Withdraw)
        eventually { model.answer.value.notice == "That didn't go through. You can try again." }
        done(withdraw)
        model.run(OfferAction.Withdraw)
        eventually { model.answer.value.result != null }
        assertEquals(2, calls(withdraw).size)
    }

    @Test
    fun `when nobody can tell, nothing more is sent until it is checked`() = signedIn {
        val model = thread()
        fails(withdraw, 504)
        fails(MINE, 503)
        model.run(OfferAction.Withdraw)
        eventually { model.answer.value.unconfirmed == OfferAction.Withdraw && model.answer.value.working == null }
        assertTrue(model.actions(model.shown, model.answer.value).isEmpty())
        model.run(OfferAction.Withdraw)
        assertEquals(1, calls(withdraw).size)
        answer(MINE, mine { put("status", "withdrawn") })
        onMain { model.checkAgain(model.shown) }
        eventually { model.answer.value.result == "You withdrew your offer." }
        assertEquals(1, calls(withdraw).size)
    }

    @Test
    fun `a refusal shows the server's words`() = signedIn {
        val model = thread()
        fails(accept, 403, "IDENTITY_REQUIRED", "Verify your identity to sign a deal of $50,000 or more.")
        model.run(OfferAction.Accept)
        eventually { model.answer.value.requirements != null }
        assertNull(model.answer.value.notice)
        fails(accept, 409, "CONFLICT", "This offer has expired.")
        model.run(OfferAction.Accept)
        eventually { model.answer.value.notice == "This offer has expired." }
        assertNull(model.answer.value.requirements)
    }

    // Countering

    private suspend fun TestApi.counter(saved: SavedStateHandle = SavedStateHandle(), minDays: Int = 1, change: Json.() -> Unit = {}): CounterViewModel {
        answer(MINE, mine(change))
        val model = onMain {
            CounterViewModel(THREAD, OffersApi(api), { PublicSettings(minInspectionDays = minDays) }, session.state.person(), Draft(saved), Locale.US)
        }
        eventually { model.state.value.offer !is Loadable.Loading }
        return model
    }

    private suspend fun CounterViewModel.submit() = onMain {
        review()
        send()
    }

    @Test
    fun `a counter carries the terms as the API names them`() = signedIn {
        answer(counter, """{"offer":{"id":"n1"}}""", 201)
        val form = counter()
        assertEquals("143,000", form.state.value.fields.amount)
        onMain {
            form.edit(OfferField.Amount) { copy(amount = "140,000", inspection = "14", support = "30", message = " Meet in the middle? ", termsNote = "Includes the domain.", expires = "5") }
            form.review()
        }
        assertEquals("Counter with $140,000?", form.state.value.confirming?.title)
        assertEquals(
            "You propose $140,000 (one hundred forty thousand USD) instead of $143,000. It stays open for 5 days.",
            form.state.value.confirming?.message,
        )
        onMain { form.send(); form.send() }
        eventually { form.state.value.status == SendStatus.Sent }
        val body = bodies(counter).single()
        assertEquals(
            listOf("14000000", "14", "30", "Meet in the middle?", "Includes the domain.", "5"),
            listOf("amountCents", "inspectionDays", "supportDays", "message", "termsNote", "expiresInDays").map(body::text),
        )
    }

    @Test
    fun `blank terms are left out`() = signedIn {
        answer(counter, """{"offer":{"id":"n1"}}""", 201)
        val form = counter()
        form.submit()
        eventually { form.state.value.status == SendStatus.Sent }
        assertEquals(setOf("amountCents", "message", "termsNote", "expiresInDays"), bodies(counter).single().keys)
    }

    @Test
    fun `each term is checked on its field`() = signedIn {
        val cases = listOf<Triple<CounterFields.() -> CounterFields, String, OfferField?>>(
            Triple({ copy(inspection = "0") }, "0", OfferField.Inspection),
            Triple({ copy(inspection = "31") }, "31", OfferField.Inspection),
            Triple({ copy(inspection = "7.5") }, "7.5", OfferField.Inspection),
            Triple({ copy(inspection = "30") }, "30", null),
            Triple({ copy(support = "-1") }, "-1", OfferField.Support),
            Triple({ copy(support = "366") }, "366", OfferField.Support),
            Triple({ copy(support = "0") }, "0", null),
            Triple({ copy(expires = "") }, "", OfferField.Expiry),
            Triple({ copy(expires = "31") }, "31", OfferField.Expiry),
            Triple({ copy(amount = "0.99") }, "0.99", OfferField.Amount),
            Triple({ copy(message = "a".repeat(2001)) }, "message", OfferField.Message),
            Triple({ copy(termsNote = "a".repeat(2001)) }, "terms", OfferField.TermsNote),
        )
        val form = counter()
        for ((change, name, problem) in cases) {
            onMain { form.edit(OfferField.Form) { CounterFields(amount = "143,000").change() }; form.review() }
            assertEquals(name, setOfNotNull(problem), form.state.value.problems.fields.keys)
            assertEquals(name, problem == null, form.state.value.confirming != null)
        }
        assertTrue(calls(counter).isEmpty())
    }

    @Test
    fun `the shortest inspection is the platform's, and 14 days for a channel`() = signedIn {
        assertEquals(7, shortestInspection(7, AssetType.WebApp))
        assertEquals(14, shortestInspection(7, AssetType.SocialChannel))
        assertEquals(21, shortestInspection(21, AssetType.SocialChannel))
        val form = counter(minDays = 7)
        assertEquals("7 to 30. Blank keeps the listing's own.", form.state.value.inspectionHint)
        onMain { form.edit(OfferField.Inspection) { copy(inspection = "6") }; form.review() }
        assertEquals("Enter 7 to 30 days, or leave it blank.", form.state.value.problems[OfferField.Inspection])
        assertEquals(14, counter(minDays = 7) { put("assetType", "social_channel") }.state.value.minInspectionDays)
    }

    @Test
    fun `a lost counter is checked before another can be sent`() = signedIn {
        fails(counter, 502)
        val arrived = counter()
        answer(MINE, mine { put("id", "n1"); put("awaiting", "seller") })
        arrived.submit()
        eventually { arrived.state.value.status == SendStatus.Sent }

        val lost = counter()
        lost.submit()
        eventually { lost.state.value.problems.notice == "Your counter-offer didn't reach the seller. You can send it again." }

        val unsure = counter()
        fails(MINE, 503)
        onMain { unsure.edit(OfferField.Amount) { copy(amount = "140,000") } }
        unsure.submit()
        eventually { unsure.state.value.status == SendStatus.Unconfirmed }
        unsure.submit()
        // What was sent is looked for, whatever has been typed since.
        onMain { unsure.edit(OfferField.Amount) { copy(amount = "150,000") } }
        answer(MINE, mine { put("id", "n1"); put("awaiting", "seller"); put("amountCents", 14_000_000) })
        onMain { unsure.checkAgain() }
        eventually { unsure.state.value.status == SendStatus.Sent }
        assertEquals(3, calls(counter).size)
    }

    @Test
    fun `a negotiation that moved on closes the form`() = signedIn {
        val decided = counter { put("status", "expired") }
        assertTrue((decided.state.value.offer as Loadable.Failed).gone)
        val moved = counter()
        fails(counter, 409, "CONFLICT", "This offer has expired.")
        answer(MINE, mine { put("status", "expired") })
        moved.submit()
        eventually { moved.state.value.offer is Loadable.Failed }
        assertTrue((moved.state.value.offer as Loadable.Failed).message.startsWith("This offer has expired."))
    }

    @Test
    fun `a counter typed for an older price isn't kept for a newer one`() = signedIn {
        val saved = SavedStateHandle()
        val first = counter(saved)
        onMain { first.edit(OfferField.Amount) { copy(amount = "140,000", message = "Hello") } }
        assertEquals("140,000", counter(saved).state.value.fields.amount)
        val newer = counter(saved) { put("id", "n5"); put("amountCents", 14_100_000) }
        assertEquals("141,000", newer.state.value.fields.amount)
        assertEquals("", newer.state.value.fields.message)
        assertNotNull(newer.state.value.offer)
    }
}
