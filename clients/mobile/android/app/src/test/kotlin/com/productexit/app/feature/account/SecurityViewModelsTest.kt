package com.productexit.app.feature.account

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.TestApi
import com.productexit.app.core.session.SecondFactor
import com.productexit.app.core.session.SessionState
import com.productexit.app.core.session.SignOutReason
import java.io.File
import java.time.Instant
import java.time.ZoneId
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DeleteAccountTest {
    private val path = "/api/v1/me/delete"
    private val farewell = MutableStateFlow<String?>(null)

    private suspend fun CoroutineScope.form(t: TestApi) =
        DeleteAccountViewModel(t.signInWith(me()), t.session, farewell, this)

    private suspend fun DeleteAccountViewModel.send(password: String = "pw", word: String = " DELETE ") {
        setPassword(password)
        setConfirmation(word)
        submit()
        until { !state.busy }
    }

    @Test
    fun `schedules it, signs out and says how to stop it`() = accountTest { t ->
        t.on(path) { TestApi.json("""{"scheduledFor":"2027-01-02T10:00:00Z"}""", 202) }
        val form = form(t)
        form.send()
        assertEquals(listOf(json("""{"password":"pw","confirm":"DELETE"}""")), t.sent("POST", path))
        assertEquals(SessionState.SignedOut(SignOutReason.Requested), t.session.state.value)
        assertTrue(farewell.value!!.contains("Sign in before then to keep it."))
        assertEquals("", form.state.password)
    }

    @Test
    fun `the date is a day and a time`() {
        val text = DeleteAccountViewModel.scheduledMessage(Instant.parse("2027-01-02T10:00:00Z"), ZoneId.of("UTC"), Locale.US)
        assertTrue(text, text.startsWith("Your account will be deleted on January 2, 2027 at 10:00"))
    }

    @Test
    fun `the word is the website's`() {
        val page = File(repository, "clients/web/src/pages/account-data-page.tsx").readText()
        assertTrue(page.contains("Type ${DeleteAccountViewModel.WORD} to confirm"))
    }

    @Test
    fun `nothing is sent without the password and the word`() = accountTest { t ->
        val form = form(t)
        form.send("", "delete")
        assertEquals(DeleteField.Password, form.state.firstProblem)
        assertEquals(2, form.state.problems.size)
        assertEquals(0, t.calls(path).size)
    }

    @Test
    fun `two taps send one request`() = accountTest { t ->
        t.on(path) { TestApi.error(409, "ACCOUNT_DELETE_BLOCKED", "Finish your deals.") }
        val form = form(t)
        form.setPassword("pw")
        form.setConfirmation("DELETE")
        form.submit()
        form.submit()
        until { !form.state.busy }
        assertEquals(1, t.calls(path).size)
        assertEquals("Finish your deals.", form.state.blockers)
        assertNull(form.state.notice)
        assertNotNull(t.session.state.value as? SessionState.SignedIn)
    }

    @Test
    fun `a wrong password sits on its field`() = accountTest { t ->
        t.on(path) { TestApi.error(400, "VALIDATION_FAILED", "Password is incorrect.") }
        val form = form(t)
        form.send()
        assertEquals(mapOf(DeleteField.Password to "Password is incorrect."), form.state.problems)
    }

    /** Signing in is what cancels it, so nobody should do that to find out. */
    @Test
    fun `a lost answer warns that signing in cancels it`() = accountTest { t ->
        t.on(path) { lost }
        val form = form(t)
        form.send()
        assertEquals(DeleteAccountViewModel.UNCONFIRMED, form.state.notice)
        assertNull(farewell.value)
        // The session turns out to have ended, so it was: the warning must outlive the screen.
        t.on(path) { TestApi.error(401, "UNAUTHORIZED") }
        t.on(TestApi.REFRESH) { TestApi.error(401, "UNAUTHORIZED") }
        form.send()
        assertTrue(t.session.state.value is SessionState.SignedOut)
        assertEquals(DeleteAccountViewModel.UNCONFIRMED, farewell.value)
    }
}

class PasswordChangeTest {
    private val path = "/api/v1/me/password"

    private suspend fun form(t: TestApi, reply: () -> MockResponse) = PasswordChangeViewModel(t.signInWith(me())).also {
        t.on(TestApi.REFRESH) { TestApi.sessionReply("ann", "ann-2", "ann-r2") }
        t.on(path) { reply() }
        it.setCurrent("old password 1")
        it.setNew("new password 1")
        it.setRepeated("new password 1")
    }

    private suspend fun PasswordChangeViewModel.send() {
        submit()
        until { !state.busy }
    }

    @Test
    fun `changes it and forgets what was typed`() = accountTest { t ->
        val form = form(t) { MockResponse(code = 204) }
        form.send()
        assertTrue(form.state.saved)
        assertFalse(form.state.hasEntries)
        assertEquals(listOf(json("""{"currentPassword":"old password 1","newPassword":"new password 1"}""")), t.sent("POST", path))
        assertTrue(t.session.state.value is SessionState.SignedIn)
        form.setCurrent("x")
        assertFalse(form.state.saved)
    }

    @Test
    fun `each problem sits on its field and nothing is sent`() = accountTest { t ->
        val form = form(t) { MockResponse(code = 204) }
        form.setRepeated("another one 12")
        form.submit()
        assertEquals(PasswordField.Repeated, form.state.firstProblem)
        form.setNew("short")
        form.submit()
        assertEquals(PasswordField.New, form.state.firstProblem)
        form.setNew("old password 1")
        form.setRepeated("old password 1")
        form.submit()
        assertEquals(PasswordField.New, form.state.firstProblem)
        form.setCurrent("")
        form.setNew("a".repeat(257))
        form.submit()
        assertEquals(2, form.state.problems.size)
        assertEquals(0, t.calls(path).size)
    }

    @Test
    fun `refusals say it didn't change`() = accountTest { t ->
        var reply = TestApi.error(400, "VALIDATION_FAILED", "Current password is incorrect.")
        val form = form(t) { reply }
        form.send()
        assertEquals(mapOf(PasswordField.Current to "Current password is incorrect."), form.state.problems)
        assertEquals("new password 1", form.state.new)
        reply = TestApi.error(400, "PASSWORD_BREACHED", "This password has leaked.")
        form.send()
        assertEquals(mapOf(PasswordField.New to "This password has leaked."), form.state.problems)
        reply = TestApi.error(429, "RATE_LIMITED", "Too many tries.")
        form.send()
        assertEquals("Your password hasn't changed. Too many tries.", form.state.notice)
    }

    /** Sent, and no answer: it may be the new one. Trying again explains why the old one is refused. */
    @Test
    fun `a lost answer says it may have changed`() = accountTest { t ->
        var reply = lost
        val form = form(t) { reply }
        form.send()
        assertTrue(form.state.notice!!.contains("may or may not"))
        assertTrue(form.state.hasEntries)
        reply = TestApi.error(400, "VALIDATION_FAILED", "Current password is incorrect.")
        form.send()
        assertTrue(form.state.problems[PasswordField.Current]!!.contains("already in use"))
        form.setNew("other password")
        form.setRepeated("other password")
        form.send()
        assertEquals("Current password is incorrect.", form.state.problems[PasswordField.Current])
    }
}

class EmailChangeTest {
    private val named = """"firstName":"Ada","lastName":"Byron","about":"Maths","expertise":["SQL"]"""

    private suspend fun form(t: TestApi, more: String = "") = t.signInWith(me(more = more)).let {
        EmailChangeViewModel(it, it.user!!, SavedStateHandle())
    }

    private suspend fun EmailChangeViewModel.send() {
        submit()
        until { !state.busy }
    }

    private fun EmailChangeViewModel.fillIn() {
        setEmail(" new@x.test ")
        setPassword(" pw ")
        setFirstName("Ada")
        setLastName("Byron")
    }

    /** The server saves the whole profile at once, so what they wrote on the website must go back to it. */
    @Test
    fun `sends the latest profile with the new address`() = accountTest { t ->
        val form = form(t)
        t.on(ME) { me(more = named) }
        form.load()
        until { !form.state.needsName }
        form.setEmail(" new@x.test ")
        form.setPassword(" pw ")
        form.send()
        assertTrue(form.state.done)
        assertEquals("", form.state.password)
        assertEquals(
            listOf(json("""{$named,"email":"new@x.test","currentPassword":" pw "}""")), t.sent("PATCH", ME),
        )
    }

    /** A new account has only a display name, and the server refuses a profile without both names. */
    @Test
    fun `a new account gives its name too`() = accountTest { t ->
        val form = form(t)
        assertTrue(form.state.needsName)
        form.setEmail("new@x.test")
        form.setPassword("pw")
        form.submit()
        assertEquals(EmailChangeField.FirstName, form.state.firstProblem)
        assertNotNull(form.state.problems[EmailChangeField.LastName])
        assertEquals(0, t.sent("PATCH", ME).size)
        form.setFirstName(" Ada ")
        form.setLastName("Byron")
        form.send()
        assertTrue(form.state.done)
        assertTrue(t.calls(ME).first { it.method == "PATCH" }.body.contains(""""firstName":"Ada","lastName":"Byron""""))
    }

    @Test
    fun `each missing part is a problem and nothing is sent`() = accountTest { t ->
        val form = form(t)
        form.setFirstName("a".repeat(40))
        form.setLastName("b".repeat(40))
        form.setEmail("ANN@example.com ")
        form.submit()
        assertEquals(setOf(EmailChangeField.LastName, EmailChangeField.Email, EmailChangeField.Password), form.state.problems.keys)
        assertEquals(0, t.sent("PATCH", ME).size)
    }

    @Test
    fun `refusals keep what they typed`() = accountTest { t ->
        for ((refusal, field) in listOf(
            TestApi.error(409, "EMAIL_TAKEN", "Taken.") to EmailChangeField.Email,
            TestApi.error(400, "OBJECTIONABLE_CONTENT", "Remove it.") to EmailChangeField.FirstName,
            TestApi.error(400, "VALIDATION_FAILED", "Current password is incorrect.") to null,
            TestApi.error(409, "EMAIL_LOCKED_BY_DEAL", "A deal is in escrow.") to null,
        )) {
            val form = form(t)
            form.fillIn()
            t.on(ME) { if (it.method == "PATCH") refusal else me() }
            form.send()
            assertFalse(form.state.done)
            assertEquals(field, form.state.firstProblem)
            assertEquals(field == null, form.state.notice != null)
            assertEquals(" new@x.test ", form.state.email)
        }
    }

    /** The server changes the address before it answers. */
    @Test
    fun `a lost answer that changed it counts as changed`() = accountTest { t ->
        val form = form(t)
        form.fillIn()
        var changed = false
        t.on(ME) {
            if (it.method == "PATCH") lost.also { changed = true } else me(email = if (changed) "new@x.test" else "ann@example.com")
        }
        form.send()
        assertTrue(form.state.done)
        assertEquals("new@x.test", (t.session.state.value as SessionState.SignedIn).user.email)
    }

    /** Someone else's address must never count as this form's success, nor their profile take these names. */
    @Test
    fun `it is no good once someone else has signed in`() = accountTest { t ->
        val form = form(t)
        form.fillIn()
        t.session.signOut()
        t.signInWith(me("bob", email = "new@x.test"), "bob")
        form.submit()
        assertFalse(form.state.done)
        assertEquals(0, t.sent("PATCH", ME).size)
    }
}

class TwoFactorTest {
    private val root = "/api/v1/me/mfa"
    private var isOn = false

    private suspend fun account(t: TestApi) = t.signInWith(me()).also {
        t.on(root) { TestApi.json("""{"enabled":$isOn,"recoveryCodesLeft":${if (isOn) 10 else 0}}""") }
        t.on("$root/setup") { TestApi.json("""{"secret":"ABCDEFGH","otpauthUrl":"otpauth://totp/x?secret=ABCDEFGH","qrPngBase64":""}""") }
        t.on("$root/confirm") { TestApi.json("""{"recoveryCodes":["AAAA-BBBB","CCCC-DDDD"]}""") }
    }

    private suspend fun setup(t: TestApi) = TwoFactorSetupViewModel(account(t)).also { it.begin() }

    private suspend fun TwoFactorSetupViewModel.begin() {
        setPassword("my password")
        start()
        until { !state.busy }
    }

    private suspend fun TwoFactorSetupViewModel.send(code: String = "123456") {
        setCode(code)
        confirm()
        until { !state.busy }
    }

    @Test
    fun `a key, then a code, then the recovery codes`() = accountTest { t ->
        val setup = setup(t)
        val key = (setup.state.step as TwoFactorStep.Key).key
        assertEquals("ABCD EFGH", key.spacedSecret)
        assertNotNull(key.link)
        assertNull(key.qrCode)
        setup.send("123 456")
        assertEquals(listOf("AAAA-BBBB", "CCCC-DDDD"), (setup.state.step as TwoFactorStep.Codes).codes.recoveryCodes)
        assertEquals("", setup.state.code)
        assertEquals("", setup.state.password)
        assertEquals(listOf(json("""{"password":"my password"}""")), t.sent("POST", "$root/setup"))
        assertEquals(listOf(json("""{"code":"123456"}""")), t.sent("POST", "$root/confirm"))
    }

    @Test
    fun `only an authenticator link opens`() {
        assertNull(TwoFactorKey("A", "https://evil.test").link)
        assertNull(TwoFactorKey("A", "intent://x#Intent;end").link)
    }

    @Test
    fun `a wrong code sits on its field`() = accountTest { t ->
        val setup = setup(t)
        setup.send("12345")
        assertNotNull(setup.state.problem)
        assertEquals(0, t.calls("$root/confirm").size)
        t.on("$root/confirm") { TestApi.error(400, "MFA_INVALID_CODE", "That code didn't match.") }
        setup.send()
        assertEquals("That code didn't match.", setup.state.problem)
        assertEquals("123456", setup.state.code)
        assertTrue(setup.state.step is TwoFactorStep.Key)
    }

    @Test
    fun `a failed start says why and can be tried again`() = accountTest { t ->
        val account = account(t)
        t.on("$root/setup") { TestApi.error(403, "EMAIL_NOT_VERIFIED", "Confirm your email first.") }
        val setup = TwoFactorSetupViewModel(account)
        setup.start()
        assertEquals("Enter your password.", setup.state.notice)
        assertEquals(0, t.calls("$root/setup").size)
        setup.begin()
        assertEquals("Confirm your email first.", setup.state.notice)
        assertEquals(TwoFactorStep.Start, setup.state.step)
    }

    /** Two-factor is on and nobody has seen the codes: they must hear it. */
    @Test
    fun `recovery codes that never arrived are not hidden`() = accountTest { t ->
        val setup = setup(t)
        t.on("$root/confirm") { lost }
        setup.send()
        assertTrue(setup.state.step is TwoFactorStep.Key) // it isn't on
        assertNotNull(setup.state.notice)
        isOn = true
        setup.send()
        assertEquals(TwoFactorStep.CodesLost, setup.state.step)
    }

    @Test
    fun `a lost answer that can't be checked says it may be on`() = accountTest { t ->
        val setup = setup(t)
        t.on("$root/confirm") { lost }
        t.on(root) { lost }
        setup.send()
        assertTrue(setup.state.notice!!.contains("may be on"))
    }

    @Test
    fun `trying again after it is on finds out`() = accountTest { t ->
        val setup = setup(t)
        t.on("$root/confirm") { TestApi.error(409, "MFA_ALREADY_ENABLED") }
        setup.send()
        assertEquals(TwoFactorStep.CodesLost, setup.state.step)
    }

    private suspend fun TwoFactorChangeViewModel.send(typed: String) {
        code = typed
        submit()
        until { !state.busy }
    }

    @Test
    fun `replacing the codes`() = accountTest { t ->
        val path = "$root/recovery-codes"
        t.on(path) { lost }
        val change = TwoFactorChangeViewModel(TwoFactorChange.ReplaceCodes, account(t))
        change.send("123456")
        assertTrue(change.state.notice!!.contains("may have changed"))
        assertFalse(change.state.done)
        t.on(path) { TestApi.json("""{"recoveryCodes":["AAAA-BBBB","CCCC-DDDD"]}""") }
        change.switchKind()
        change.send("AAAA-BBBB")
        assertEquals(2, change.state.codes?.recoveryCodes?.size)
        assertEquals(json("""{"recoveryCode":"AAAA-BBBB"}"""), t.sent("POST", path).last())
    }

    @Test
    fun `turning it off`() = accountTest { t ->
        isOn = true
        val path = "$root/disable"
        t.on(path) { TestApi.error(400, "MFA_INVALID_CODE", "That code didn't match.") }
        val change = TwoFactorChangeViewModel(TwoFactorChange.TurnOff, account(t))
        change.send("12")
        assertEquals(0, t.calls(path).size)
        change.send("123456")
        assertEquals("That code didn't match.", change.state.notice)
        // The answer is lost, and it worked, as the status says.
        t.on(path) { lost.also { isOn = false } }
        change.send("123457")
        assertTrue(change.state.done)
    }

    @Test
    fun `a code that failed is never sent for the next person`() = accountTest { t ->
        val ann = account(t)
        t.session.signOut()
        t.signIn("bob")
        val failure = runCatching { ann.turnOffTwoFactor(SecondFactor.Code("123456")) }
        assertTrue(failure.isFailure)
        assertEquals(0, t.calls("$root/disable").size)
    }
}
