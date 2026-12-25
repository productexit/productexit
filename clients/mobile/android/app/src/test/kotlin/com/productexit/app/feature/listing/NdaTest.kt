package com.productexit.app.feature.listing

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.TestApi
import com.productexit.app.eventually
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.offers.RequirementAction
import com.productexit.app.ui.ListingRef
import java.io.File
import java.util.Locale
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.jsonObject
import com.productexit.app.core.net.WireJson
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

private const val ID = "20000002-0000-4000-8000-000000000002"
private const val LISTING = "/api/v1/listings/$ID"
private const val NDA = "$LISTING/nda"
private const val SIGN = "$NDA/sign"
private const val PDF = "$NDA/document"
private const val CONSENT = "/api/v1/esign-consent"
private const val COPIES = "/api/v1/me/signed-documents"

/** Ports the iPhone app's `NDATests`. */
class NdaTest {
    @get:Rule val main = MainThread()
    @get:Rule val folder = TemporaryFolder()

    private fun save(name: String, bytes: ByteArray): File = File(folder.newFolder(), name).apply { writeBytes(bytes) }

    private fun agreement(hash: String, kind: String = "builtin") =
        """{"agreement":{"kind":"$kind","text":"The text","documentName":"nda.pdf","sellerName":"Priya N.","documentHash":"$hash"}}"""

    private fun consent(version: String) = """{"version":"$version","text":"The consent"}"""

    private suspend fun TestApi.nda(saved: SavedStateHandle = SavedStateHandle()): NdaViewModel {
        val listings = listingApi(api)
        return onMain { NdaViewModel(ID, listings, { listings.load(ListingRef(ID)) }, ::save, session.state.person(), Draft(saved)) }
    }

    /** Everything loaded, read, typed and ticked. */
    private suspend fun TestApi.ready(): NdaViewModel {
        answer(NDA, agreement("h1"))
        answer(CONSENT, consent("v1"))
        done(SIGN)
        val model = nda()
        eventually { model.state.value.nda != null && model.state.value.consent is Loadable.Loaded }
        onMain { model.setName("  Ann   Buyer "); model.agreeToTerms(true); model.agreeToConsent(true) }
        return model
    }

    private suspend fun NdaViewModel.awaitStatus(status: SendStatus) = eventually("${state.value}") { state.value.status == status }

    @Test
    fun `signing sends the name, the consent and the version shown`() = signedIn {
        val model = ready()
        onMain { model.sign() }
        model.awaitStatus(SendStatus.Sent)
        val body = bodies(SIGN).single()
        assertEquals(
            listOf("Ann Buyer", "true", "v1", "h1"),
            listOf("signedName", "electronicRecordsConsent", "consentVersion", "documentHash").map(body::text),
        )
    }

    @Test
    fun `nothing is sent until everything is given`() = signedIn {
        val model = ready()
        suspend fun signing(change: NdaViewModel.() -> Unit): NdaState {
            onMain { model.change(); model.sign() }
            return model.state.value
        }
        assertEquals("Type your full legal name to sign.", signing { setName(" A ") }.nameProblem)
        assertEquals("Use at most 120 characters.", signing { setName("a".repeat(121)) }.nameProblem)
        assertEquals("Agree to sign electronically before you sign.", signing { setName("Ann Buyer"); agreeToConsent(false) }.notice)
        assertEquals("Tick that you've read the NDA and agree to its terms.", signing { agreeToConsent(true); agreeToTerms(false) }.notice)
        assertTrue(calls(SIGN).isEmpty())
    }

    @Test
    fun `a consent that didn't load stops signing`() = signedIn {
        answer(NDA, agreement("h1"))
        fails(CONSENT, 503)
        val model = nda()
        eventually { model.state.value.nda != null && model.state.value.consent is Loadable.Failed }
        onMain { model.setName("Ann Buyer"); model.agreeToTerms(true); model.agreeToConsent(true); model.sign() }
        assertEquals("The electronic signature consent hasn't loaded, so you can't sign yet.", model.state.value.notice)
        assertFalse(model.state.value.agreesToConsent)
    }

    @Test
    fun `a changed document is read again and agreed to again`() = signedIn {
        val model = ready()
        fails(SIGN, 409, "DOCUMENT_CHANGED")
        answer(NDA, agreement("h2"))
        onMain { model.sign() }
        eventually { model.state.value.nda?.documentHash == "h2" && model.state.value.status == SendStatus.Editing }
        assertTrue(model.state.value.documentChanged)
        assertFalse(model.state.value.agreesToTerms || model.state.value.agreesToConsent)
        done(SIGN)
        onMain { model.agreeToTerms(true); model.agreeToConsent(true) }
        assertFalse(model.state.value.documentChanged)
        onMain { model.sign() }
        model.awaitStatus(SendStatus.Sent)
        assertEquals(listOf("h1", "h2"), bodies(SIGN).map { it.text("documentHash") })
    }

    @Test
    fun `an outdated consent is read again and agreed to again`() = signedIn {
        val model = ready()
        fails(SIGN, 409, "ESIGN_CONSENT_OUTDATED")
        answer(CONSENT, consent("v2"))
        onMain { model.sign() }
        eventually { (model.state.value.consent as Loadable.Loaded).value.version == "v2" && model.state.value.status == SendStatus.Editing }
        assertTrue(model.state.value.notice!!.startsWith("The consent to electronic records and signatures has changed."))
        assertFalse(model.state.value.agreesToConsent)
        assertTrue(model.state.value.agreesToTerms)
    }

    @Test
    fun `refusals show the server's words`() = signedIn {
        val model = ready()
        fails(SIGN, 400, "VALIDATION_FAILED", "Type your full name.")
        onMain { model.sign() }
        eventually { model.state.value.nameProblem == "Type your full name." && model.state.value.status == SendStatus.Editing }
        fails(SIGN, 403, "USER_BLOCKED", "You can't sign this NDA.")
        onMain { model.sign() }
        eventually { model.state.value.notice == "You can't sign this NDA." && model.state.value.status == SendStatus.Editing }
        on(SIGN) { TestApi.json("""{"error":{"code":"BUYER_REQUIREMENTS_NOT_MET","message":"Needs an ID.","missing":["identity"]}}""", 403) }
        onMain { model.sign() }
        eventually { model.state.value.requirements?.actions == listOf(RequirementAction.VerifyIdentity) }
        assertNull(model.state.value.notice)
    }

    @Test
    fun `a double tap signs once`() = signedIn {
        val model = ready()
        val gate = held(SIGN) { MockResponse(code = 204) }
        onMain { model.sign() }
        gate.awaitReached()
        onMain { model.sign() }
        gate.open()
        model.awaitStatus(SendStatus.Sent)
        onMain { model.sign() }
        assertEquals(1, calls(SIGN).size)
    }

    private fun TestApi.listingSays(status: String) =
        answer(LISTING, listingReply("nda-anon") {
            json("viewer", viewer())
            json("nda", """{"kind":"builtin","hidden":["identity"],"unlocked":false,"status":"$status"}""")
        })

    @Test
    fun `a lost signature is looked for on the listing, and never sent again`() = signedIn {
        val model = ready()
        fails(SIGN, 502)
        listingSays("none")
        onMain { model.sign() }
        eventually { model.state.value.notice == "Your signature didn't go through. You can sign again." }
        fails(LISTING, 503)
        onMain { model.sign() }
        model.awaitStatus(SendStatus.Unconfirmed)
        onMain { model.sign() }
        assertEquals(2, calls(SIGN).size)
        listingSays("pending")
        onMain { model.checkAgain() }
        model.awaitStatus(SendStatus.Sent)
        assertEquals(2, calls(SIGN).size)
    }

    // The seller's own PDF

    private val pdf = "%PDF-1.7 one".toByteArray()

    private fun TestApi.pdf(bytes: ByteArray) = on(PDF) { MockResponse.Builder().body(okio.Buffer().write(bytes)).build() }

    @Test
    fun `a PDF can be agreed to only once it was opened`() = signedIn {
        answer(NDA, agreement(sha256(pdf), "custom"))
        answer(CONSENT, consent("v1"))
        done(SIGN)
        pdf(pdf)
        val model = nda()
        eventually { model.state.value.pdf is NdaPdf.Ready && model.state.value.consent is Loadable.Loaded }
        onMain { model.setName("Ann Buyer"); model.agreeToConsent(true); model.agreeToTerms(true); model.sign() }
        assertEquals("Open the NDA and read it before you sign.", model.state.value.notice)
        assertFalse(model.state.value.agreesToTerms)
        onMain { model.pdfOpened(); model.agreeToTerms(true); model.sign() }
        model.awaitStatus(SendStatus.Sent)
        assertEquals(sha256(pdf), bodies(SIGN).single().text("documentHash"))
    }

    @Test
    fun `a PDF that isn't the one named is read again, once`() = signedIn {
        answer(CONSENT, consent("v1"))
        pdf(pdf)
        var reads = 0
        on(NDA) { TestApi.json(agreement(if (++reads == 1) "old" else sha256(pdf), "custom")) }
        val replaced = nda()
        eventually { replaced.state.value.pdf is NdaPdf.Ready }
        assertTrue(replaced.state.value.documentChanged)
        answer(NDA, agreement("never", "custom"))
        val changing = nda()
        eventually { changing.state.value.pdf == NdaPdf.Failed("The seller is changing their NDA. Try again in a moment.") }
        assertFalse(changing.state.value.isShown)
    }

    @Test
    fun `the typed name survives a restart, but not another person`() = signedIn {
        answer(NDA, agreement("h1"))
        answer(CONSENT, consent("v1"))
        val saved = SavedStateHandle()
        val model = nda(saved)
        eventually { model.state.value.nda != null }
        onMain { model.setName("Ann Buyer") }
        val again = nda(saved)
        eventually { again.state.value.name == "Ann Buyer" }
        session.signOut()
        signIn("bob")
        eventually { again.state.value.name.isEmpty() && again.state.value.nda != null }
    }

    // Signed copies

    @Test
    fun `their copies of this listing's NDA open as files`() = signedIn {
        answer(COPIES, fixture("signed-documents"))
        val model = onMain { SignedCopiesViewModel(ID, listingApi(api), ::save, session.state.person()) }
        eventually { model.state.value.copies is Loadable.Loaded }
        val copy = (model.state.value.copies as Loadable.Loaded).value.single()
        assertEquals("Signed Dec 21, 2026 · 32 KB", copy.detail(Locale.US, denver))
        assertEquals("Signed Dec 21, 2026 · Preparing the PDF…", copy.copy(status = "preparing").detail(Locale.US, denver))
        assertTrue(copy.copy(auditRecorded = false).detail(Locale.US, denver).endsWith("no audit record (signed before records were kept)"))
        on("/api/v1/signed-documents/${copy.id}/file") { MockResponse.Builder().body("%PDF").build() }
        onMain { model.open(copy) }
        eventually { model.state.value.ready != null }
        assertEquals("application/pdf", model.state.value.ready?.contentType)

        val others = WireJson.parseToJsonElement(fixture("signed-documents")).jsonObject.getValue("documents") as JsonArray
        assertTrue("the fixture has other documents to leave out", others.size > 1)
    }
}
