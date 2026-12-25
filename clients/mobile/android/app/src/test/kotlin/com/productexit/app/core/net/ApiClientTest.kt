package com.productexit.app.core.net

import com.productexit.app.TestApi
import com.productexit.app.TestApi.Companion.THING
import com.productexit.app.TestApi.Companion.error
import com.productexit.app.TestApi.Companion.json
import com.productexit.app.TestApi.Companion.sessionReply
import com.productexit.app.core.session.SecondFactor
import com.productexit.app.core.session.SessionState
import com.productexit.app.core.session.Signup
import com.productexit.app.eventually
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ApiClientTest {
    private val password = "/api/v1/me/password"
    private val stepUp = "/api/v1/me/mfa/step-up"

    private suspend inline fun <reified E : Throwable> fails(block: () -> Unit): E {
        try {
            block()
        } catch (e: Throwable) {
            if (e is E) return e
            throw e
        }
        throw AssertionError("nothing was thrown")
    }

    @Test
    fun `two requests refused for want of a code share one question, then go again`() = runBlocking {
        TestApi().use { t ->
            t.signIn()
            var confirmed = false
            t.on(THING) { if (confirmed) json("{}") else error(403, "MFA_STEP_UP_REQUIRED") }
            t.on(stepUp) { MockResponse(code = 204).also { confirmed = true } }
            coroutineScope {
                // Watches all along, as StepUpHost does.
                val screen = launch { t.api.stepUp.question.collect {} }
                eventually { t.api.stepUp.isWatched }
                val requests = List(2) { async { t.api.call("POST", THING) } }
                eventually { t.api.stepUp.question.value?.waiting == 2 }
                t.api.confirmStepUp(SecondFactor.Code("123 456"))
                t.api.stepUp.question.value!!.close(confirmed = true)
                requests.forEach { it.await() }
                screen.cancel()
            }
            assertEquals("""{"code":"123456"}""", t.calls(stepUp).single().body)
            assertEquals(4, t.calls(THING).size)
        }
    }

    @Test
    fun `with no screen to ask on, the refusal stands`() = runBlocking {
        TestApi().use { t ->
            t.signIn()
            t.on(THING) { error(403, "MFA_STEP_UP_REQUIRED") }
            fails<ApiException.StepUpRequired> { t.api.call("POST", THING) }
            assertEquals(1, t.calls(THING).size)
        }
    }

    @Test
    fun `a password change sends the newest refresh token and keeps the session`() = runBlocking {
        TestApi().use { t ->
            t.signIn()
            t.on(TestApi.REFRESH) { sessionReply("ann", "ann-2", "ann-r2") }
            t.on(password) { MockResponse(code = 204) }
            t.api.changePassword("old", "a new password")
            val sent = t.calls(password).single()
            assertEquals("bts_refresh=ann-r2", sent.cookie)
            assertEquals("Bearer ann-2", sent.auth)
            assertEquals("""{"currentPassword":"old","newPassword":"a new password"}""", sent.body)
            assertTrue(t.session.state.value is SessionState.SignedIn)
            assertEquals("ann-r2", t.store.token)
        }
    }

    @Test
    fun `a password change whose answer is lost says so and signs nobody out`() = runBlocking {
        TestApi().use { t ->
            t.signIn()
            t.on(TestApi.REFRESH) { sessionReply("ann", "ann-2", "ann-r2") }
            t.on(password) { MockResponse(code = 502) }
            fails<ApiException.PasswordChangeUnconfirmed> { t.api.changePassword("old", "a new password") }
            t.on(password) { error(400, "VALIDATION_FAILED", "Too short.") }
            assertEquals("Too short.", fails<ApiException.Http> { t.api.changePassword("old", "x") }.message)
            assertTrue(t.session.state.value is SessionState.SignedIn)
        }
    }

    @Test
    fun `signing up signs in`() = runBlocking {
        TestApi().use { t ->
            t.on("/api/v1/auth/signup") { sessionReply("bea", "bea-1", "bea-r1") }
            t.session.signUp(Signup("Bea", "bea@example.com", "a long password", 3, 6, "US", true, turnstileToken = "tok"))
            assertEquals("bea", t.session.current?.user?.id)
            assertTrue(t.calls("/api/v1/auth/signup").single().body.contains(""""turnstileToken":"tok""""))
        }
    }

    @Test
    fun `a newer copy of the person doesn't lose the sign-in`() = runBlocking {
        TestApi().use { t ->
            t.signIn()
            val user = t.session.current!!.user
            t.session.update(user.copy(displayName = "Ann B"))
            t.session.update(user.copy(id = "somebody", displayName = "Else"))
            assertEquals("Ann B", (t.session.state.value as SessionState.SignedIn).user.displayName)
            t.on(THING) { json("""{"a":1}""") }
            t.api.call("GET", THING)
            assertEquals("Bearer ann-1", t.calls(THING).single().auth)
        }
    }

    @Test
    fun `a file goes as a form`() = runBlocking {
        TestApi().use { t ->
            t.signIn()
            t.on(THING) { json("{}") }
            t.api.upload(THING, "files", listOf(UploadFile("a.pdf", "application/pdf", "PDF".toByteArray())), mapOf("body" to "hi"))
            val body = t.calls(THING).single().body
            assertTrue(body.contains("name=\"files\"; filename=\"a.pdf\"") && body.contains("name=\"body\"") && body.contains("PDF"))
        }
    }

    @Test
    fun `a path segment can't climb`() {
        assertEquals("%2E%2E%2Fme", segment("../me"))
        assertEquals("caf%C3%A9-1_a", segment("café-1_a"))
        assertFalse(segment("a?b#c").any { it in "?#" })
    }
}
