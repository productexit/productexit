package com.productexit.app.feature.offers

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.WireJson
import com.productexit.app.feature.listing.captured
import com.productexit.app.feature.listing.fixture
import com.productexit.app.feature.listing.words
import java.time.Instant
import java.util.Locale
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

fun threads(name: String): List<OfferThread> =
    WireJson.decodeFromJsonElement(ListSerializer(OfferThread.serializer()), WireJson.parseToJsonElement(fixture(name)).jsonObject.getValue("offers"))

class OfferWordsTest {
    @Test
    fun `amounts are read exactly, in the person's language`() {
        fun cents(text: String, currency: String = "USD", locale: Locale = Locale.US) = AmountText.cents(text, currency, locale)
        assertEquals(12_000_000L, cents("120,000"))
        assertEquals(12_000_050L, cents(" 120000.5 "))
        assertEquals(12_000_005L, cents("120 000.05"))
        assertEquals(10L, cents("0.10")) // not 9, as a double would make it
        assertEquals(5_000L, cents("5,000", "JPY"))
        assertEquals(25_050L, cents("250,50", locale = Locale.GERMANY))
        assertEquals(12_000_000L, cents("120.000", locale = Locale.GERMANY))
        assertEquals("Indian grouping", 12_00_000_00L, cents("12,00,000"))
        for (bad in listOf("", "abc", "-5", "1.234", "1.2.3", "250,50", "1,5", "1e9", ".5", "99999999999999999999")) {
            assertNull(bad, cents(bad))
        }
        assertNull("yen have no minor units", cents("5.5", "JPY"))
    }

    @Test
    fun `an amount to edit is written as it is read`() {
        assertEquals("132,000", AmountText.text(13_200_000, "USD", Locale.US))
        assertEquals("132,000.50", AmountText.text(13_200_050, "USD", Locale.US))
        assertEquals("never below the minimum", "58,263", AmountText.wholeUnits(5_826_201, "USD", Locale.US))
        assertNull("a bid has no cents", AmountText.wholeCents("57,120.50", "USD", Locale.US))
    }

    @Test
    fun `amounts in words`() {
        assertEquals("$120,000 (one hundred twenty thousand USD)", amountInWords(12_000_000, "USD", Locale.US))
        assertEquals("$143,000.50 (one hundred forty-three thousand and 50/100 USD)", amountInWords(14_300_050, "USD", Locale.US))
        assertEquals("one million two hundred three thousand four", spell(1_203_004))
        assertEquals("nineteen", spell(19))
        assertEquals("ninety", spell(90))
        assertEquals("one hundred million", spell(100_000_000))
        assertEquals("zero", spell(0))
    }

    @Test
    fun `status labels are the website's`() {
        assertEquals("With the seller", buyerOfferLabel(OfferStatus.Pending, OfferSide.Seller, false))
        assertEquals("Seller countered: your move", buyerOfferLabel(OfferStatus.Pending, OfferSide.Buyer, false))
        assertEquals("Paused: the seller is in exclusive talks", buyerOfferLabel(OfferStatus.Pending, OfferSide.Buyer, true))
        assertEquals("Expired", buyerOfferLabel(OfferStatus.Expired, OfferSide.Unknown, false))
    }

    @Test
    fun `a negotiation in words`() {
        val formwell = OfferThreadSummary(threads("offers-countered").first(), captured, words)
        assertEquals("Formwell", formwell.title)
        assertEquals("Seller countered: your move · Dec 21", formwell.status)
        assertEquals("$143,000", formwell.amount)
        assertEquals(
            listOf(
                "You offered $140,000 · Dec 19",
                "The seller offered $145,000 · 14-day inspection · 30 days of support · Today, 10:19 am",
                "You offered $142,000 · Today, 10:19 am",
                "The seller offered $143,000 · Today, 10:19 am",
            ),
            formwell.history.map { it.line },
        )
        assertEquals("“Meet in the middle?”", formwell.history[1].message)
        assertEquals("Includes the domain.", formwell.history[1].termsNote)
        assertEquals("Your answer is due by Dec 24.", formwell.due)
        val shipLog = OfferThreadSummary(threads("offers-countered").first { it.productName == "ShipLog" }, captured, words)
        assertEquals("Accepted · Dec 9", shipLog.status)
        assertNull(shipLog.due)
    }

    @Test
    fun `dates name the year only when it isn't this one`() {
        assertEquals("Yesterday", words.activity(Instant.parse("2026-12-21T06:59:00Z"), captured)) // 11:59 pm in Denver
        assertEquals("Dec 3, 2025", words.activity(Instant.parse("2025-12-03T18:00:00Z"), captured))
    }

    @Test
    fun `a refusal lands on the field it is about`() {
        fun field(code: String, message: String) = offerField(ApiException.Http(400, code, message))
        assertEquals(OfferField.Inspection, field("VALIDATION_FAILED", "The inspection period must be 7 to 30 days."))
        assertEquals(OfferField.Support, field("VALIDATION_FAILED", "Post-sale support must be 0 to 365 days."))
        assertEquals(OfferField.TermsNote, field("VALIDATION_FAILED", "Terms note must be at most 2000 characters."))
        assertEquals(OfferField.Expiry, field("VALIDATION_FAILED", "An offer can stay open for 1 to 30 days."))
        assertEquals(OfferField.Amount, field("VALIDATION_FAILED", "The amount must be between $1 and $100,000,000."))
        assertEquals(OfferField.Amount, field("CURRENCY_MISMATCH", "Offers and bids are in the listing's currency, USD."))
        assertEquals(OfferField.Message, field("OBJECTIONABLE_CONTENT", "Remove the offensive language and try again."))
        assertEquals(OfferField.SaleType, field("CONFLICT", "This seller doesn't accept a share sale."))
        assertEquals(OfferField.Form, field("CONFLICT", "This negotiation has reached its limit of 10 rounds."))
    }

    @Test
    fun `requirements name only what the app can open`() {
        val both = Requirements.of(ApiException.Http(403, "BUYER_REQUIREMENTS_NOT_MET", "Needs both.", listOf("proof_of_funds", "identity", "blood")))
        assertEquals(listOf(RequirementAction.VerifyIdentity, RequirementAction.AddProofOfFunds), both?.actions)
        assertNull(both?.afterwards)
        val identity = Requirements.of(ApiException.Http(403, "IDENTITY_REQUIRED", "Verify first."))
        assertEquals("Then try again.", identity?.afterwards)
        assertNull(Requirements.of(ApiException.Http(403, "USER_BLOCKED", "No.")))
    }

    @Test
    fun `the seller's own success fee is never quoted`() {
        assertEquals("Escrow.com fee: split between buyer and seller.", escrowFeeLine("split"))
        assertNull(escrowFeeLine("somebody"))
        assertNull(escrowFeeLine(null))
    }
}
