package com.productexit.app.feature.auth

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.Refusal
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.account.ME
import com.productexit.app.feature.account.accountTest
import com.productexit.app.feature.account.json
import com.productexit.app.feature.account.lost
import com.productexit.app.feature.account.me
import com.productexit.app.feature.account.sent
import com.productexit.app.feature.account.until
import com.productexit.app.feature.auth.AccountNotices.Notice
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.yield
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val VERIFY = "/api/v1/auth/verify-email"
private const val RESEND = "/api/v1/me/verify-email/resend"
private const val PENDING = "/api/v1/me/legal/pending"
private const val ACCEPT = "/api/v1/me/legal/accept"

private const val VERIFIED = "\"emailVerified\":true"

/** The notices with a fake server, where opening a good link confirms the address. */
private class Fixture(val t: TestApi, scope: CoroutineScope) {
    val prompt = SignInPrompt()
    val notices = AccountNotices(t.session, t.api, prompt, scope)
    val confirmation get() = notices.confirmation
    val terms get() = notices.terms.state.value
    val step get() = confirmation.state.value.step
    val tokens get() = t.sent("POST", VERIFY).map { it.toString() }
    val user get() = (t.session.state.value as? SessionState.SignedIn)?.user

    init {
        t.on(PENDING) { TestApi.json("""{"pending":[]}""") }
        answers(TestApi.json("{}"), then = null)
    }

    /** What the link answers, and what the account is from then on. */
    fun answers(reply: MockResponse, then: MockResponse?) = t.on(VERIFY) {
        if (then != null) t.on(ME) { then }
        reply
    }

    suspend fun signIn(id: String = "ann") {
        t.on(ME) { me(id) }
        t.signIn(id)
        notices.sessionChanged()
    }

    suspend fun signOut() {
        t.session.signOut()
        notices.sessionChanged()
    }

    suspend fun open(token: String = "t1") = confirmation.openLink(token)
}

private fun noticeTest(stored: String? = null, test: suspend CoroutineScope.(Fixture) -> Unit) =
    accountTest(stored) { t -> test(Fixture(t, this)) }

private const val T1 = """{"token":"t1"}"""
private val mismatch get() = TestApi.error(403, "VERIFY_ACCOUNT_MISMATCH", "Another account's.")
private val invalid get() = TestApi.error(400, "VERIFY_TOKEN_INVALID", "This link has expired.")

class EmailConfirmationTest {
    @Test
    fun `the link confirms the signed-in account`() = noticeTest { f ->
        f.signIn()
        assertTrue(f.confirmation.isNeeded)
        f.answers(TestApi.json("{}"), me(more = VERIFIED))
        f.open()
        assertEquals(Notice.ConfirmEmail, f.notices.now)
        assertEquals(ConfirmStep.Confirmed("ann@example.com"), f.step)
        assertTrue(f.user!!.emailVerified)
        f.notices.sessionChanged()
        assertEquals(listOf(T1), f.tokens) // used, so forgotten
    }

    @Test
    fun `signed out it asks for a sign-in, once, then confirms`() = noticeTest { f ->
        f.t.session.restore()
        until { f.t.session.state.value is SessionState.SignedOut }
        f.open()
        assertEquals(EmailConfirmation.SIGN_IN_REASON, f.prompt.ask.value?.reason)
        assertTrue(f.tokens.isEmpty())
        assertNull(f.notices.now)
        f.notices.sessionChanged()
        assertEquals(1, f.prompt.ask.value?.number)
        f.answers(TestApi.json("{}"), me(more = VERIFIED))
        f.signIn()
        assertEquals(listOf(T1), f.tokens)
        assertEquals(ConfirmStep.Confirmed("ann@example.com"), f.step)
    }

    /** The link starts the app, before it knows whether they are signed in. */
    @Test
    fun `at launch it waits for the saved sign-in`() = noticeTest(stored = "r0") { f ->
        val gate = Gate()
        f.t.on(TestApi.REFRESH) {
            gate.hold()
            TestApi.sessionReply("ann", "a1", "r1")
        }
        f.t.session.restore()
        f.open()
        assertNull(f.prompt.ask.value)
        assertTrue(f.tokens.isEmpty())
        f.answers(TestApi.json("{}"), me(more = VERIFIED))
        gate.open()
        until { f.user != null }
        f.notices.sessionChanged()
        assertEquals(listOf(T1), f.tokens)
        assertNull(f.prompt.ask.value)
    }

    @Test
    fun `another account's link is kept for switching`() = noticeTest { f ->
        f.signIn("bob")
        f.answers(mismatch, null)
        f.open()
        assertEquals(ConfirmStep.WrongAccount("Another account's."), f.step)
        f.notices.sessionChanged()
        assertEquals(1, f.tokens.size) // not tried again as the same person
        f.confirmation.switchAccount()
        f.notices.sessionChanged()
        assertNull(f.user)
        assertNotNull(f.prompt.ask.value)
        f.answers(TestApi.json("{}"), me(more = VERIFIED))
        f.signIn()
        assertEquals(listOf(T1, T1), f.tokens)
        assertEquals(ConfirmStep.Confirmed("ann@example.com"), f.step)
    }

    @Test
    fun `signing out by choice forgets the link`() = noticeTest { f ->
        f.signIn("bob")
        f.answers(mismatch, null)
        f.open()
        f.signOut()
        assertNull(f.notices.now)
        f.signIn("ann")
        assertEquals(1, f.tokens.size)
    }

    @Test
    fun `a session the server ended keeps the link`() = noticeTest { f ->
        f.signIn()
        f.answers(TestApi.error(401, "UNAUTHORIZED"), null)
        f.t.on(TestApi.REFRESH) { TestApi.error(401, "UNAUTHORIZED") }
        f.open()
        f.notices.sessionChanged()
        assertNull(f.user)
        f.answers(TestApi.json("{}"), me(more = VERIFIED))
        f.signIn()
        assertEquals(ConfirmStep.Confirmed("ann@example.com"), f.step)
    }

    @Test
    fun `a bad link is forgotten and offers another`() = noticeTest { f ->
        f.signIn()
        f.answers(invalid, null)
        f.t.on(RESEND) { TestApi.json("{}", 202) }
        f.open()
        assertEquals(ConfirmStep.Expired("This link has expired."), f.step)
        f.confirmation.confirm()
        assertEquals(1, f.tokens.size)
        f.confirmation.resendNow()
        assertTrue(f.confirmation.state.value.hasSent)
        assertEquals(ConfirmStep.Waiting, f.step)
    }

    @Test
    fun `it names no address rather than a wrong one`() = noticeTest { f ->
        f.signIn()
        // They have since got another address, which isn't confirmed.
        f.answers(TestApi.json("{}"), me(email = "new@x.test"))
        f.open()
        assertEquals(ConfirmStep.Confirmed(null), f.step)
        assertTrue(f.confirmation.isNeeded)
    }

    /** The banner goes even when the account couldn't be read just after the link worked. */
    @Test
    fun `it reads the account again until it says confirmed`() = noticeTest { f ->
        f.signIn()
        f.answers(TestApi.json("{}"), lost)
        f.open()
        assertEquals(ConfirmStep.Confirmed(null), f.step)
        f.t.on(ME) { me(more = VERIFIED) }
        f.confirmation.watch { }
        assertEquals(ConfirmStep.Confirmed("ann@example.com"), f.step)
        assertFalse(f.confirmation.isNeeded)
    }

    /** Tapped twice, or the answer to the first try was lost. */
    @Test
    fun `a spent link is fine once the address is confirmed`() = noticeTest { f ->
        f.signIn()
        f.answers(invalid, me(more = VERIFIED))
        f.open()
        assertEquals(ConfirmStep.Confirmed("ann@example.com"), f.step)
    }

    @Test
    fun `a failure keeps the link for another try`() = noticeTest { f ->
        f.signIn()
        f.answers(lost, null)
        f.open()
        assertTrue(f.step is ConfirmStep.Failed)
        f.confirmation.close()
        f.confirmation.open()
        assertTrue(f.step is ConfirmStep.Failed)
        f.answers(TestApi.json("{}"), me(more = VERIFIED))
        f.confirmation.confirm()
        assertEquals(ConfirmStep.Confirmed("ann@example.com"), f.step)
    }

    @Test
    fun `signing out while confirming never shows it to the next person`() = noticeTest { f ->
        f.signIn()
        val gate = Gate()
        f.t.on(VERIFY) {
            gate.hold()
            mismatch
        }
        val opening = launch { f.open() }
        gate.awaitReached()
        f.signOut()
        gate.open()
        opening.join()
        assertNull(f.notices.now)
        f.signIn("bob")
        assertNull(f.notices.now)
        assertEquals(1, f.tokens.size)
    }

    @Test
    fun `a newer link is used after the one in flight`() = noticeTest { f ->
        f.signIn()
        val gate = Gate()
        f.t.on(VERIFY) {
            if ("old" in it.body) gate.hold()
            invalid
        }
        val opening = launch { f.open("old") }
        gate.awaitReached()
        f.open("new")
        gate.open()
        opening.join()
        assertEquals(listOf("""{"token":"old"}""", """{"token":"new"}"""), f.tokens)
    }

    @Test
    fun `a refusal opens the notice, and nothing is sent again`() = noticeTest { f ->
        f.signIn()
        f.t.on("/api/v1/offers") { TestApi.error(403, "EMAIL_NOT_VERIFIED") }
        val heard = launch { f.t.api.refusals.collect { f.notices.refused(it) } }
        yield()
        assertTrue(runCatching { f.t.api.call("POST", "/api/v1/offers") }.exceptionOrNull() is ApiException.Http)
        until { f.notices.now == Notice.ConfirmEmail }
        heard.cancel()
        assertTrue(f.confirmation.state.value.wasRefused)
        assertEquals(ConfirmStep.Waiting, f.step)
        f.t.on(ME) { me(more = VERIFIED) }
        f.notices.becameActive()
        assertEquals(ConfirmStep.Confirmed("ann@example.com"), f.step)
        assertEquals(1, f.t.calls("/api/v1/offers").size)
        f.notices.dismiss()
        assertNull(f.notices.now)
    }

    @Test
    fun `a late refusal of someone else is ignored`() = noticeTest { f ->
        f.signIn("bob")
        f.notices.refused(Refusal("EMAIL_NOT_VERIFIED", "ann"))
        f.notices.refused(Refusal("TERMS_REACCEPTANCE_REQUIRED", "ann"))
        f.notices.refused(Refusal("FORBIDDEN", "bob"))
        assertNull(f.notices.now)
    }

    @Test
    fun `resend says what the server says`() = noticeTest { f ->
        f.signIn()
        f.t.on(RESEND) { TestApi.error(429, "RATE_LIMITED", "Wait a minute.") }
        f.confirmation.resendNow()
        assertEquals("Wait a minute.", f.confirmation.state.value.sendResult)
        f.t.on(RESEND) { TestApi.json("{}", 202) }
        f.confirmation.resendNow()
        assertTrue(f.confirmation.state.value.hasSent)
        assertNull(f.confirmation.state.value.sendProblem)
        f.signOut()
        assertFalse(f.confirmation.state.value.hasSent || f.confirmation.isNeeded)
    }
}

class UpdatedTermsTest {
    private fun pending(id: String, version: Int) = TestApi.json(
        """{"pending":[{"id":"$id","kind":"terms","title":"Terms of Service","version":$version,"effectiveAt":"2026-12-19T00:00:00Z"}]}""",
    )
    private val none get() = TestApi.json("""{"pending":[]}""")

    @Test
    fun `pending documents show at sign-in until accepted`() = noticeTest { f ->
        f.t.on(PENDING) { pending("d4", 4) }
        f.t.on(ACCEPT) { MockResponse(code = 204) }
        f.signIn()
        assertEquals(Notice.UpdatedTerms, f.notices.now)
        assertEquals(listOf(4), f.terms.documents.map { it.version })
        f.notices.dismiss()
        assertEquals(Notice.UpdatedTerms, f.notices.now)
        f.confirmation.open()
        assertEquals(Notice.UpdatedTerms, f.notices.now) // they come first
        f.t.on(PENDING) { none }
        f.notices.terms.accept()
        assertEquals(Notice.ConfirmEmail, f.notices.now)
        assertEquals(listOf(json("""{"documentIds":["d4"]}""")), f.t.sent("POST", ACCEPT))
    }

    @Test
    fun `a failed check at sign-in is silent, and a refusal isn't`() = noticeTest { f ->
        f.t.on(PENDING) { lost }
        f.signIn()
        assertNull(f.notices.now)
        f.notices.refused(Refusal("TERMS_REACCEPTANCE_REQUIRED", "ann"))
        assertEquals(Notice.UpdatedTerms, f.notices.now)
        assertNotNull(f.terms.notice)
        f.t.on(PENDING) { pending("d4", 4) }
        f.notices.terms.load()
        assertEquals(1, f.terms.documents.size)
        assertNull(f.terms.notice)
    }

    /** A still newer version started while they read: they haven't seen it, so they must be asked. */
    @Test
    fun `a failed acceptance can be retried, and a newer version is asked for separately`() = noticeTest { f ->
        f.t.on(PENDING) { pending("d4", 4) }
        f.t.on(ACCEPT) { lost }
        f.signIn()
        f.notices.terms.accept()
        assertTrue(f.terms.isOpen && f.terms.notice != null && !f.terms.busy)
        f.t.on(ACCEPT) { MockResponse(code = 204) }
        f.t.on(PENDING) { pending("d5", 5) }
        f.notices.terms.accept()
        assertEquals(listOf(5), f.terms.documents.map { it.version })
        assertEquals(json("""{"documentIds":["d4"]}"""), f.t.sent("POST", ACCEPT).last())
    }

    @Test
    fun `a late answer is not shown to someone else`() = noticeTest { f ->
        val gate = Gate()
        f.t.on(PENDING) {
            gate.hold()
            pending("d4", 4)
        }
        val signingIn = launch { f.signIn() }
        gate.awaitReached()
        f.signOut()
        gate.open()
        signingIn.join()
        assertNull(f.notices.now)
        assertTrue(f.terms.documents.isEmpty())
    }
}

class SignInFlowTest {
    private fun flow(start: SignInPage = SignInPage.SignIn, saved: SavedStateHandle = SavedStateHandle()) = SignInFlowViewModel(start, saved)

    /** The navigator runs, or drops, what waits for the sign-in on the one answer. */
    @Test
    fun `leaving is said once`() {
        val flow = flow()
        assertTrue(flow.leave())
        assertFalse(flow.leave())
    }

    @Test
    fun `back goes to the page it started on, then leaves`() {
        val flow = flow()
        flow.show(SignInPage.SignUp)
        flow.choosingCountry = true
        assertTrue(flow.back())
        assertEquals(SignInPage.SignUp, flow.page)
        assertTrue(flow.back())
        assertEquals(SignInPage.SignIn, flow.page)
        assertFalse(flow.back())
    }

    @Test
    fun `the page outlives the process`() {
        val saved = SavedStateHandle()
        flow(saved = saved).show(SignInPage.SignUp)
        assertEquals(SignInPage.SignUp, flow(saved = saved).page)
    }

    @Test
    fun `an emailed link turns to the sign-in form once nothing is running`() {
        val prompt = SignInPrompt()
        val flow = flow(SignInPage.SignUp)
        prompt.isShowing = true
        prompt.ask("why")
        val ask = prompt.ask.value!!
        assertFalse(prompt.takeOpening(ask)) // these pages show it themselves
        assertFalse(flow.take(ask, busy = true)) // a signup is on its way
        assertEquals(SignInPage.SignUp, flow.page)
        assertTrue(flow.take(ask, busy = false))
        assertEquals(SignInPage.SignIn to "why", flow.page to flow.reason)
        flow.show(SignInPage.SignUp)
        assertFalse(flow.take(ask, busy = false)) // once
        prompt.ask("why")
        assertTrue(flow.take(prompt.ask.value, busy = false)) // another link
    }

    @Test
    fun `the pages open once for each ask`() {
        val prompt = SignInPrompt()
        prompt.ask("why")
        val ask = prompt.ask.value!!
        assertTrue(prompt.takeOpening(ask))
        assertFalse(prompt.takeOpening(ask))
        prompt.clear()
        assertNull(prompt.ask.value)
    }
}
