package com.productexit.app.feature.auth

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.TestApi
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.account.LegalApi
import com.productexit.app.feature.account.accountTest
import com.productexit.app.feature.account.json
import com.productexit.app.feature.account.lost
import com.productexit.app.feature.account.repository
import com.productexit.app.feature.account.sent
import com.productexit.app.feature.account.until
import com.productexit.app.feature.common.BotCheck
import com.productexit.app.feature.common.BotCheckAction
import com.productexit.app.feature.common.Loadable
import java.io.File
import kotlinx.coroutines.CoroutineScope
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val SIGNUP = "/api/v1/auth/signup"
private const val LEGAL = "/api/v1/legal"

private fun legal(terms: Int?, privacy: Int?): MockResponse {
    val all = listOf(Triple("fees", "Fees", 1 as Int?), Triple("terms", "Terms of Service", terms), Triple("privacy", "Privacy Policy", privacy))
    return TestApi.json(
        all.filter { it.third != null }
            .joinToString(",", """{"documents":[""", "]}") { """{"kind":"${it.first}","title":"${it.second}","version":${it.third}}""" },
    )
}

class SignUpTest {
    private suspend fun form(
        t: TestApi, legal: MockResponse = legal(3, 2), saved: SavedStateHandle = SavedStateHandle(), siteKey: String? = null,
    ): SignUpViewModel {
        t.on(LEGAL) { legal }
        val form = SignUpViewModel(t.session, BotCheck(BotCheckAction.Signup) { siteKey }, saved, LegalApi(t.api)::current)
        form.load()
        form.botCheck.load()
        until { form.state.documents !is Loadable.Loading }
        return form
    }

    private fun SignUpViewModel.fillIn() {
        setDisplayName(" Ada ")
        setEmail(" ada@x.test ")
        setPassword("correct horse battery")
        setCountry(Countries.named("US")!!)
        setEligible(true)
        setAgreed(true)
    }

    private suspend fun SignUpViewModel.send() {
        submit()
        until { !state.busy }
    }

    private fun signUpTest(test: suspend CoroutineScope.(TestApi, SignUpViewModel) -> Unit) = accountTest { t ->
        val form = form(t)
        form.fillIn()
        test(t, form)
    }

    private val created get() = TestApi.sessionReply("ada", "a1", "r1")
    private val TestApi.isSignedIn get() = session.state.value is SessionState.SignedIn

    @Test
    fun `creates the account with only documented fields`() = signUpTest { t, form ->
        t.on(SIGNUP) { created }
        form.submit()
        form.submit()
        until { !form.state.busy }
        assertTrue(t.isSignedIn)
        assertEquals(
            listOf(
                json(
                    """{"displayName":"Ada","email":"ada@x.test","password":"correct horse battery","country":"US",
                    "eligibilityAttested":true,"acceptedTermsVersion":3,"acceptedPrivacyVersion":2}""",
                ),
            ),
            t.sent("POST", SIGNUP),
        )
        assertEquals("", form.state.password)
    }

    @Test
    fun `each missing part is a problem on its own field`() = signUpTest { t, form ->
        val breaks = listOf<Pair<SignUpField, SignUpViewModel.() -> Unit>>(
            SignUpField.DisplayName to { setDisplayName("  ") },
            SignUpField.DisplayName to { setDisplayName("a".repeat(81)) },
            SignUpField.Email to { setEmail("") },
            SignUpField.Password to { setPassword("elevenchars") },
            SignUpField.Password to { setPassword("a".repeat(257)) },
            SignUpField.Eligibility to { setEligible(false) },
            SignUpField.Agreement to { setAgreed(false) },
        )
        for ((field, change) in breaks) {
            form.fillIn()
            form.change()
            form.submit()
            assertEquals(setOf(field), form.state.problems.keys)
        }
        assertEquals(0, t.calls(SIGNUP).size)
    }

    @Test
    fun `shows every problem only after submitting, and drops each as it is fixed`() = accountTest { t ->
        val form = form(t)
        assertNull(form.state.country) // theirs to choose
        assertTrue(form.state.problems.isEmpty())
        form.submit()
        assertEquals(SignUpField.entries.toSet(), form.state.problems.keys)
        form.setDisplayName("Ada")
        form.setCountry(Countries.named("FR")!!)
        assertEquals(SignUpField.Email, form.state.firstProblem)
        assertFalse(SignUpField.Country in form.state.problems)
    }

    @Test
    fun `characters are counted the way the server does`() {
        assertNull(passwordProblem("👩‍👩‍👧".repeat(3))) // 3 on screen, 15 to the server
        assertNotNull(passwordProblem("👍".repeat(11)))
    }

    @Test
    fun `new terms ask for agreement again and keep what was typed`() = signUpTest { t, form ->
        t.on(SIGNUP) { TestApi.error(400, "TERMS_NOT_ACCEPTED") }
        t.on(LEGAL) { legal(4, 2) }
        form.send()
        assertFalse(form.state.agreed)
        assertEquals(setOf(SignUpField.Agreement), form.state.problems.keys)
        assertTrue(form.state.problems[SignUpField.Agreement]!!.contains("Read the new version"))
        assertEquals("correct horse battery", form.state.password)
        form.setAgreed(true)
        t.on(SIGNUP) { created }
        form.send()
        assertTrue(t.calls(SIGNUP).last().body.contains(""""acceptedTermsVersion":4"""))
    }

    @Test
    fun `new terms that can't load never leave the old ones to agree to`() = signUpTest { t, form ->
        t.on(SIGNUP) { TestApi.error(400, "TERMS_NOT_ACCEPTED") }
        t.on(LEGAL) { TestApi.error(500, "INTERNAL", "Oops.") }
        form.send()
        assertFalse(form.state.agreed || form.state.documents is Loadable.Loaded)
        assertTrue(form.state.problems[SignUpField.Agreement]!!.contains("couldn't load"))
        form.setAgreed(true)
        form.submit()
        assertEquals(1, t.calls(SIGNUP).size)
        t.on(LEGAL) { legal(4, 2) }
        form.reload()
        until { !form.state.reloading }
        assertNull(form.state.problems[SignUpField.Agreement])
    }

    @Test
    fun `without terms in force signup is closed`() = accountTest { t ->
        for ((terms, privacy) in listOf(null to 2, 3 to null, null to null)) {
            val form = form(t, legal(terms, privacy))
            form.fillIn()
            assertTrue(form.state.isClosed)
            form.submit()
            form.reload()
            until { !form.state.reloading }
            assertNotNull(form.state.reloadNotice)
            t.on(LEGAL) { legal(1, 1) }
            form.reload()
            until { !form.state.reloading }
            assertFalse(form.state.isClosed)
            assertNull(form.state.reloadNotice)
        }
        assertEquals(0, t.calls(SIGNUP).size)
    }

    @Test
    fun `refusals sit where they belong`() = signUpTest { t, form ->
        t.on(SIGNUP) { TestApi.error(409, "CONFLICT", "Taken.") }
        form.send()
        assertEquals(mapOf(SignUpField.Email to "Taken."), form.state.problems)
        assertTrue(form.state.suggestsSignIn)
        form.setEmail("ada2@x.test")
        assertTrue(form.state.problems.isEmpty() && !form.state.suggestsSignIn)
        t.on(SIGNUP) { TestApi.error(400, "PASSWORD_BREACHED", "Choose another.") }
        form.send()
        assertEquals(mapOf(SignUpField.Password to "Choose another."), form.state.problems)
        t.on(SIGNUP) { TestApi.error(400, "OBJECTIONABLE_CONTENT", "Remove it.") }
        form.send()
        assertEquals(mapOf(SignUpField.DisplayName to "Remove it."), form.state.problems)
        t.on(SIGNUP) { TestApi.error(429, "RATE_LIMITED", "Too many requests.") }
        form.send()
        assertEquals("Too many requests.", form.state.notice)
        assertFalse(form.state.suggestsSignIn)
    }

    @Test
    fun `after a lost answer a taken email says to sign in`() = signUpTest { t, form ->
        t.on(SIGNUP) { lost }
        form.send()
        assertTrue(form.state.notice!!.contains("may have been created"))
        assertTrue(form.state.suggestsSignIn && form.state.agreed)
        t.on(SIGNUP) { TestApi.error(409, "CONFLICT", "Taken.") }
        form.send()
        assertTrue(form.state.problems[SignUpField.Email]!!.contains("sign in with the password you chose"))
        form.setEmail("taken@x.test") // somebody else's, and never sent
        form.send()
        assertEquals("Taken.", form.state.problems[SignUpField.Email])
    }

    @Test
    fun `a bot check the server couldn't do creates nothing`() = signUpTest { t, form ->
        for ((status, code) in listOf(502 to "BAD_GATEWAY", 503 to "UNAVAILABLE")) {
            t.on(SIGNUP) { TestApi.error(status, code, "The bot check could not be completed.") }
            form.send()
            assertEquals("The bot check could not be completed.", form.state.notice)
            assertFalse(form.state.suggestsSignIn)
        }
        t.on(SIGNUP) { MockResponse(code = 502, body = "<html>") } // a gateway's own page is unclear
        form.send()
        assertTrue(form.state.suggestsSignIn)
    }

    @Test
    fun `nothing is sent until the bot check is passed`() = accountTest { t ->
        val form = form(t, siteKey = "0xKEY")
        form.fillIn()
        form.submit()
        assertNotNull(form.botCheck.state.value.problem)
        assertEquals(0, t.calls(SIGNUP).size)
        form.botCheck.passed("token")
        t.on(SIGNUP) { created }
        form.send()
        assertTrue(t.calls(SIGNUP).single().body.contains(""""turnstileToken":"token""""))
        assertNull(form.botCheck.token)
    }

    @Test
    fun `what isn't secret outlives the process`() = accountTest { t ->
        val saved = SavedStateHandle()
        form(t, saved = saved).fillIn()
        val again = form(t, saved = saved).state
        assertEquals(" Ada ", again.displayName)
        assertEquals("US", again.country?.code)
        assertTrue(again.eligible)
        assertEquals("", again.password)
        assertFalse(again.agreed)
        assertTrue(saved.keys().none { "horse" in saved.get<Any>(it).toString() })
    }
}

class EmailAddressTest {
    @Test
    fun `slips are caught`() {
        for (bad in listOf(
            "", "ada", "ada@", "ada b@x.test", "ada,b@x.test", ".ada@x.test", "ada.@x.test", "ada..b@x.test", "ada@x..test", "ada@x.test.",
            "ada@x,test", "ada@b@x.test",
        )) assertNotNull(bad, EmailAddress.problem(EmailAddress.cleaned(bad)))
    }

    /** What Go's mail.ParseAddress takes, which is the server's check. */
    @Test
    fun `an address the server takes is sent as it is`() {
        for (good in listOf(
            "a@b", "o'brien+x@x.test", "é@exämple.test", "a/b=c@x_y.test", "\"a..b\"@x.test", "\"a b\"@x.test", "a@[127.0.0.1]",
            "Ada <a@x.test>", "a@x.test (work)",
        )) {
            assertEquals(good, EmailAddress.cleaned(good))
            assertNull(good, EmailAddress.problem(good))
        }
        assertEquals("ada@x.test", EmailAddress.cleaned(" ada @ x.test "))
    }
}

class PasswordResetTest {
    private val path = "/api/v1/auth/password-reset"

    private suspend fun PasswordResetViewModel.ask(email: String) {
        send(email)
        until { !state.value.busy }
    }

    @Test
    fun `sends the address, and says so only when it was`() = accountTest { t ->
        val form = PasswordResetViewModel(t.api)
        form.ask("ada")
        assertNotNull(form.state.value.problem)
        assertEquals(0, t.calls(path).size)
        t.on(path) { TestApi.error(429, "RATE_LIMITED", "Too many requests.") }
        form.ask("ada@x.test")
        assertEquals("Too many requests.", form.state.value.notice)
        assertNull(form.state.value.sentTo)
        t.on(path) { TestApi.json("""{"status":"accepted"}""", 202) }
        form.ask(" ada@x.test ")
        assertEquals("ada@x.test", form.state.value.sentTo)
        assertNull(form.state.value.notice)
        assertEquals(json("""{"email":"ada@x.test"}"""), t.sent("POST", path).last())
        form.startAgain()
        assertNull(form.state.value.sentTo)
    }
}

class CountriesTest {
    @Test
    fun `match the web's countries`() {
        val source = File(repository, "clients/web/src/features/auth/countries.ts").readText()
        val web = Regex("""\{ code: '([A-Z]{2})', name: (?:'([^']*)'|"([^"]*)") \}""").findAll(source)
            .map { Country(it.groupValues[1], it.groupValues[2] + it.groupValues[3]) }.toList()
        assertEquals(250, web.size)
        assertEquals(web, Countries.all)
    }

    @Test
    fun `suggests the phone's region above the whole list`() {
        val france = Countries.sections(" ", "FR")
        assertEquals(listOf("Suggested", "All countries"), france.map { it.title })
        assertEquals(listOf("FR"), france[0].countries.map { it.code })
        assertEquals(1, Countries.sections("", "001").size) // "World", which a phone can be set to
        assertEquals(listOf("DE"), Countries.sections("germ", "FR").single().countries.map { it.code })
        assertTrue(Countries.sections("zzz", "FR").isEmpty())
    }

    @Test
    fun search() {
        for ((text, count, first) in listOf(
            Triple("", 250, "AF"), Triple("  ", 250, "AF"), Triple("cote d'iv", 1, "CI"), Triple("côte d’iv", 1, "CI"),
            Triple("ALAND", 1, "AX"), Triple("usa", 1, "US"), Triple("uk", 2, "GB"), Triple("states united", 2, "US"),
            Triple("democratic rep", 1, "CD"), Triple("zzz", 0, null),
        )) {
            val found = Countries.matching(text)
            assertEquals(text, count, found.size)
            assertEquals(text, first, found.firstOrNull()?.code)
        }
    }
}
