package com.productexit.app.core.session

import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.TestApi.Companion.LOGIN
import com.productexit.app.TestApi.Companion.LOGOUT
import com.productexit.app.TestApi.Companion.MFA
import com.productexit.app.TestApi.Companion.REFRESH
import com.productexit.app.TestApi.Companion.THING
import com.productexit.app.TestApi.Companion.error
import com.productexit.app.TestApi.Companion.json
import com.productexit.app.TestApi.Companion.sessionReply
import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiException
import com.productexit.app.eventually
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.SocketEffect
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

/** The client rules in docs/superpowers/specs/2026-12-10-mobile-apps-design.md, against a fake server. */
class SessionRepositoryTest {

    private fun test(stored: String? = null, block: suspend CoroutineScope.(TestApi) -> Unit) =
        TestApi(stored).use { runBlocking(Dispatchers.Default) { block(it) } }

    private suspend fun TestApi.thing(access: Access = Access.SignedIn) = api.send("GET", THING, emptyList(), null, access).body

    private suspend inline fun <reified E : Throwable> assertThrows(block: suspend () -> Unit): E {
        try {
            block()
        } catch (e: Throwable) {
            if (e is E) return e
            throw e
        }
        throw AssertionError("expected ${E::class.simpleName}")
    }

    private fun TestApi.user() = (session.state.value as? SessionState.SignedIn)?.user?.id

    /** THING answers 401 to every access token but [token]. */
    private fun TestApi.thingWants(token: String) = on(THING) {
        if (it.auth == "Bearer $token") json("\"ok\"") else error(401, "UNAUTHORIZED")
    }

    private fun dropped() = MockResponse.Builder().onResponseStart(SocketEffect.CloseSocket()).build()

    // --- Signing in ---

    @Test
    fun `sign in saves the cookie's token and sends it nowhere but the auth endpoints`() = test { t ->
        t.signIn()
        assertEquals("ann", t.user())
        assertEquals("ann-r1", t.store.token)
        assertEquals("""{"email":"ann@example.com","password":"secret"}""", t.calls(LOGIN).single().body)

        t.thingWants("ann-1")
        t.thing()
        val call = t.calls(THING).single()
        assertNull(call.cookie)
        assertEquals("ProductExit-Android/test", call.agent)

        t.session.signOut()
        eventually { t.calls(LOGOUT).isNotEmpty() }
        assertEquals("bts_refresh=ann-r1", t.calls(LOGOUT).single().cookie)
        assertNull(t.store.token)
    }

    @Test
    fun `the second step sends a code or a recovery code, never both`() = test { t ->
        t.on(LOGIN) { json("""{"mfaRequired":true,"mfaToken":"m1","mfaExpiresAt":"2026-12-10T12:05:00Z"}""") }
        val step = t.session.signIn("ann@example.com", "secret") as SignInResult.NeedsSecondFactor
        assertNull(t.store.token)
        assertNull(t.user())

        t.on(MFA) { error(401, "MFA_INVALID_CODE") }
        assertThrows<ApiException.Http> { t.session.signInWithSecondFactor(step.mfaToken, SecondFactor.Code("000000")) }
        t.on(MFA) { sessionReply("ann", "ann-1", "ann-r1") }
        t.session.signInWithSecondFactor(step.mfaToken, SecondFactor.RecoveryCode("ABCD"))

        assertEquals(
            listOf("""{"mfaToken":"m1","code":"000000"}""", """{"mfaToken":"m1","recoveryCode":"ABCD"}"""),
            t.calls(MFA).map { it.body },
        )
        assertEquals("ann", t.user())
        assertEquals("ann-r1", t.store.token)
    }

    @Test
    fun `a wrong password leaves the current session alone`() = test { t ->
        t.signIn()
        t.on(LOGIN) { error(401, "INVALID_CREDENTIALS") }
        assertThrows<ApiException.Http> { t.session.signIn("bob@example.com", "nope") }
        assertEquals("ann", t.user())
        assertEquals("ann-r1", t.store.token)
    }

    @Test
    fun `signing in over another session ends the old one on the server`() = test { t ->
        t.signIn("ann")
        t.signIn("bob")
        eventually { t.calls(LOGOUT).isNotEmpty() }
        assertEquals("bts_refresh=ann-r1", t.calls(LOGOUT).single().cookie)
        assertEquals("bob", t.user())
        assertEquals("bob-r1", t.store.token)
    }

    @Test
    fun `a sign in that can't be saved is refused`() = test { t ->
        t.store.failWrites = true
        assertThrows<ApiException.Storage> { t.signIn() }
        assertNull(t.user())
        eventually { t.calls(LOGOUT).isNotEmpty() }
        assertEquals("bts_refresh=ann-r1", t.calls(LOGOUT).single().cookie)
    }

    @Test
    fun `a sign in with no refresh cookie is refused`() = test { t ->
        t.on(LOGIN) { sessionReply("ann", "ann-1", refresh = null) }
        assertThrows<ApiException.BadResponse> { t.session.signIn("a", "b") }
        assertNull(t.user())
    }

    @Test
    fun `signing out during a sign in wins`() = test { t ->
        val gate = Gate()
        t.on(LOGIN) { gate.hold(); sessionReply("ann", "ann-1", "ann-r1") }
        val signIn = async { runCatching { t.session.signIn("a", "b") } }
        gate.awaitReached()
        t.session.signOut()
        gate.open()
        assertTrue(signIn.await().exceptionOrNull() is ApiException.SessionChanged)
        assertEquals(SessionState.SignedOut(SignOutReason.Requested), t.session.state.value)
        assertNull(t.store.token)
    }

    // --- Launch ---

    @Test
    fun `with nothing saved, launch is signed out and calls nobody`() = test { t ->
        t.session.restore()
        assertEquals(SessionState.SignedOut(), t.awaitState { it != SessionState.Restoring })
        assertTrue(t.seen.isEmpty())
    }

    @Test
    fun `launch restores the session and saves the rotated token`() = test("r1") { t ->
        t.on(REFRESH) { sessionReply("ann", "a1", "r2") }
        t.session.restore()
        t.awaitState { it is SessionState.SignedIn }
        assertEquals("bts_refresh=r1", t.calls(REFRESH).single().cookie)
        assertEquals("r2", t.store.token)
    }

    @Test
    fun `launching while the server is down is offline, not signed out, and recovers`() = test("r1") { t ->
        t.on(REFRESH) { error(503, "UNAVAILABLE") }
        t.session.restore()
        t.awaitState { it == SessionState.Offline }
        assertEquals("r1", t.store.token)
        assertEquals(listOf("bts_refresh=r1", "bts_refresh=r1"), t.calls(REFRESH).map { it.cookie })

        t.on(REFRESH) { sessionReply("ann", "a1", "r2") }
        t.session.restore()
        t.awaitState { it is SessionState.SignedIn }
    }

    @Test
    fun `launching with no network is offline`() = test("r1") { t ->
        t.server.close()
        t.session.restore()
        t.awaitState { it == SessionState.Offline }
        assertEquals("r1", t.store.token)
    }

    @Test
    fun `a saved token that can't be decrypted signs out cleanly`() = test("r1") { t ->
        t.store.unreadable = true
        t.session.restore()
        t.awaitState { it == SessionState.SignedOut(SignOutReason.Storage) }
        assertNull(t.store.token)
        assertTrue(t.seen.isEmpty())
        t.signIn()
        assertEquals("ann", t.user())
    }

    @Test
    fun `a token that can't be read for now is kept`() = test("r1") { t ->
        t.store.failReads = true
        t.session.restore()
        t.awaitState { it == SessionState.Offline }
        assertEquals("r1", t.store.token)
    }

    // --- Refreshing ---

    @Test
    fun `a dropped refresh is retried once with the same token`() = test("r1") { t ->
        val tries = AtomicInteger()
        t.on(REFRESH) { if (tries.incrementAndGet() == 1) error(500, "INTERNAL") else sessionReply("ann", "a1", "r2") }
        t.session.restore()
        t.awaitState { it is SessionState.SignedIn }
        assertEquals(listOf("bts_refresh=r1", "bts_refresh=r1"), t.calls(REFRESH).map { it.cookie })
    }

    @Test
    fun `a lost connection is retried too`() = test("r1") { t ->
        val tries = AtomicInteger()
        t.on(REFRESH) { if (tries.incrementAndGet() == 1) dropped() else sessionReply("ann", "a1", "r2") }
        t.session.restore()
        t.awaitState { it is SessionState.SignedIn }
        assertTrue(t.calls(REFRESH).all { it.cookie == "bts_refresh=r1" })
    }

    @Test
    fun `a new token is saved even when the rest of the answer is lost`() = test("r1") { t ->
        val tries = AtomicInteger()
        t.on(REFRESH) {
            if (tries.incrementAndGet() == 1) {
                sessionReply("ann", "a1", "r2").newBuilder().onResponseBody(SocketEffect.CloseSocket()).build()
            } else {
                sessionReply("ann", "a2", "r3")
            }
        }
        t.session.restore()
        t.awaitState { it is SessionState.SignedIn }
        // The retry must not replay r1, which is spent.
        assertEquals(listOf("bts_refresh=r1", "bts_refresh=r2"), t.calls(REFRESH).map { it.cookie })
        assertEquals("r3", t.store.token)
    }

    @Test
    fun `the new token is on disk before the new session is used`() = test { t ->
        t.signIn()
        t.thingWants("ann-2")
        t.on(REFRESH) { sessionReply("ann", "ann-2", "ann-r2") }
        val writing = CompletableDeferred<Unit>()
        val letWrite = CompletableDeferred<Unit>()
        t.store.beforeWrite = { writing.complete(Unit); letWrite.await() }

        val call = async { t.thing() }
        writing.await()
        delay(200)
        assertEquals("nothing is sent before the save", 1, t.calls(THING).size)
        letWrite.complete(Unit)
        assertEquals("\"ok\"", call.await())
        assertEquals("ann-r2", t.store.token)
    }

    @Test
    fun `a rotated token that can't be saved ends the session instead of replaying the old one`() = test { t ->
        t.signIn()
        t.thingWants("ann-2")
        t.on(REFRESH) { sessionReply("ann", "ann-2", "ann-r2") }
        t.store.failWrites = true
        assertThrows<ApiException.Http> { t.thing() }
        assertEquals(SessionState.SignedOut(SignOutReason.Storage), t.session.state.value)
        assertNull(t.store.token)
        assertEquals(1, t.calls(REFRESH).size)
        eventually { t.calls(LOGOUT).any { it.cookie == "bts_refresh=ann-r2" } }
    }

    @Test
    fun `refresh answers 401 or 403, so the session is over`() {
        for ((status, code, reason) in listOf(
            Triple(401, "UNAUTHORIZED", SignOutReason.Expired),
            Triple(403, "FORBIDDEN", SignOutReason.Expired),
            Triple(403, "ACCOUNT_SUSPENDED", SignOutReason.Suspended),
        )) test("r1") { t ->
            t.on(REFRESH) { error(status, code) }
            t.session.restore()
            t.awaitState { it == SessionState.SignedOut(reason) }
            assertNull(t.store.token)
            assertEquals(1, t.calls(REFRESH).size)
        }
    }

    @Test
    fun `any other answer to refresh keeps the session`() {
        for (status in listOf(400, 404, 429)) test("r1") { t ->
            t.on(REFRESH) { error(status, "NOPE") }
            t.session.restore()
            t.awaitState { it == SessionState.Offline }
            assertEquals("r1", t.store.token)
            assertEquals("not worth a retry", 1, t.calls(REFRESH).size)
        }
    }

    @Test
    fun `many 401s at once share one refresh`() = test { t ->
        t.signIn()
        t.thingWants("ann-2")
        val gate = Gate()
        t.on(REFRESH) { gate.hold(); sessionReply("ann", "ann-2", "ann-r2") }
        val calls = List(12) { async { t.thing() } }
        eventually { t.calls(THING).size == 12 }
        gate.awaitReached()
        delay(100)
        gate.open()
        assertTrue(calls.awaitAll().all { it == "\"ok\"" })
        assertEquals(1, t.calls(REFRESH).size)
    }

    @Test
    fun `a late 401 uses the token somebody else already fetched`() = test { t ->
        t.signIn()
        t.on(REFRESH) { sessionReply("ann", "ann-2", "ann-r2") }
        val gate = Gate()
        val slow = "/api/v1/slow"
        t.on(slow) { if (it.auth == "Bearer ann-1") { gate.hold(); error(401, "UNAUTHORIZED") } else json("\"ok\"") }
        val late = async { t.api.send("GET", slow, emptyList(), null, Access.SignedIn).body }
        gate.awaitReached()
        t.thingWants("ann-2")
        t.thing()
        gate.open()
        assertEquals("\"ok\"", late.await())
        assertEquals(1, t.calls(REFRESH).size)
    }

    @Test
    fun `a request is retried once, not for ever`() = test { t ->
        t.signIn()
        t.on(THING) { error(401, "UNAUTHORIZED") }
        t.on(REFRESH) { sessionReply("ann", "ann-2", "ann-r2") }
        assertEquals(401, assertThrows<ApiException.Http> { t.thing() }.status)
        assertEquals(2, t.calls(THING).size)
        assertEquals(1, t.calls(REFRESH).size)
        assertEquals("ann", t.user())
    }

    @Test
    fun `a 401 while the server can't refresh is an error, not a sign out`() = test { t ->
        t.signIn()
        t.on(THING) { error(401, "UNAUTHORIZED") }
        t.on(REFRESH) { error(502, "BAD_GATEWAY") }
        assertEquals(502, assertThrows<ApiException.Http> { t.thing() }.status)
        assertEquals("ann", t.user())
        assertEquals("ann-r1", t.store.token)
    }

    @Test
    fun `leaving a screen doesn't abandon the refresh it started`() = test { t ->
        t.signIn()
        t.thingWants("ann-2")
        val gate = Gate()
        t.on(REFRESH) { gate.hold(); sessionReply("ann", "ann-2", "ann-r2") }
        val call = launch { t.thing() }
        gate.awaitReached()
        call.cancel()
        gate.open()
        eventually { t.store.token == "ann-r2" }
    }

    @Test
    fun `an access token about to expire is refreshed first`() = test { t ->
        t.signIn()
        t.on(REFRESH) { sessionReply("ann", "ann-2", "ann-r2") }
        // As a public endpoint does: an expired token gets an answer, not a 401.
        t.on(THING) { json("\"ok\"") }
        t.now = 14 * 60_000
        t.thing(Access.Public)
        assertEquals(0, t.calls(REFRESH).size)
        t.now = 15 * 60_000 - 20_000
        t.thing(Access.Public)
        assertEquals(1, t.calls(REFRESH).size)
        assertEquals("Bearer ann-2", t.calls(THING).last().auth)
    }

    // --- Races ---

    @Test
    fun `signing out beats a refresh in flight`() = test { t ->
        t.signIn()
        t.thingWants("ann-2")
        val gate = Gate()
        t.on(REFRESH) { gate.hold(); sessionReply("ann", "ann-2", "ann-r2") }
        val call = async { runCatching { t.thing() } }
        gate.awaitReached()
        t.session.signOut()
        assertEquals("at once", SessionState.SignedOut(SignOutReason.Requested), t.session.state.value)
        assertNull(t.store.token)
        assertTrue("logout waits its turn", t.calls(LOGOUT).isEmpty())
        gate.open()

        assertTrue(call.await().isFailure)
        eventually { t.calls(LOGOUT).isNotEmpty() }
        // Revoking the old token revokes whatever it was rotated into.
        assertEquals("bts_refresh=ann-r1", t.calls(LOGOUT).single().cookie)
        assertEquals(SessionState.SignedOut(SignOutReason.Requested), t.session.state.value)
        assertNull(t.store.token)
        assertEquals(1, t.calls(THING).size)
    }

    @Test
    fun `signing out beats a refresh that ends in an error`() = test { t ->
        t.signIn()
        t.thingWants("ann-2")
        val gate = Gate()
        t.on(REFRESH) { gate.hold(); error(401, "UNAUTHORIZED") }
        val call = async { runCatching { t.thing() } }
        gate.awaitReached()
        t.session.signOut()
        gate.open()
        call.await()
        assertEquals(SessionState.SignedOut(SignOutReason.Requested), t.session.state.value)
    }

    @Test
    fun `signing in beats a refresh in flight`() {
        for (answer in listOf(sessionReply("ann", "ann-2", "ann-r2"), error(401, "UNAUTHORIZED"))) test { t ->
            t.signIn("ann")
            t.thingWants("ann-2")
            val gate = Gate()
            t.on(REFRESH) { gate.hold(); answer }
            t.on(LOGIN) { sessionReply("bob", "bob-1", "bob-r1") }
            val call = async { runCatching { t.thing() } }
            gate.awaitReached()
            val signIn = async { t.session.signIn("bob@example.com", "secret") }
            delay(100)
            gate.open()
            signIn.await()
            call.await()
            assertEquals("bob", t.user())
            assertEquals("bob-r1", t.store.token)
            assertTrue(t.calls(THING).none { it.auth == "Bearer bob-1" })
        }
    }

    @Test
    fun `a request is never resent as somebody else`() = test { t ->
        t.signIn("ann")
        val gate = Gate()
        t.on(THING) { if (it.auth == "Bearer ann-1") { gate.hold(); error(401, "UNAUTHORIZED") } else json("\"bob's\"") }
        val call = async { runCatching { t.thing() } }
        gate.awaitReached()
        t.signIn("bob")
        gate.open()
        assertEquals(401, (call.await().exceptionOrNull() as ApiException.Http).status)
        assertEquals(1, t.calls(THING).size)
        assertEquals(0, t.calls(REFRESH).size)
        assertEquals("bob", t.user())
    }

    @Test
    fun `calls that write the cookie run one at a time`() = test { t ->
        fun slow(reply: () -> MockResponse): (Any) -> MockResponse = { Thread.sleep(60); reply() }
        t.on(LOGIN, slow { sessionReply("ann", "ann-1", "ann-r1") })
        t.on(REFRESH, slow { sessionReply("ann", "ann-2", "ann-r2") })
        t.on(MFA, slow { sessionReply("ann", "ann-3", "ann-r3") })
        t.on(LOGOUT, slow { MockResponse(code = 204) })
        t.on(THING) { error(401, "UNAUTHORIZED") }
        t.session.signIn("a", "b")
        (0 until 12).map { n ->
            async {
                runCatching {
                    when (n % 4) {
                        0 -> t.session.signIn("a", "b")
                        1 -> t.session.signInWithSecondFactor("m", SecondFactor.Code("1"))
                        2 -> t.thing()
                        else -> t.session.signOut()
                    }
                }
            }
        }.awaitAll()
        eventually { t.calls(LOGOUT).isNotEmpty() }
        delay(300)
        assertEquals(1, t.mostAuthAtOnce.get())
    }

    // --- Access ---

    @Test
    fun `signed out, public calls go out with no token and others don't go out`() = test { t ->
        t.session.restore()
        t.awaitState { it is SessionState.SignedOut }
        t.on(THING) { json("\"public\"") }
        assertThrows<ApiException.SignedOut> { t.thing() }
        assertTrue(t.seen.isEmpty())
        assertEquals("\"public\"", t.thing(Access.Public))
        assertNull(t.calls(THING).single().auth)
    }

    @Test
    fun `a signed-out 401 doesn't refresh`() = test { t ->
        t.on(THING) { error(401, "UNAUTHORIZED") }
        assertThrows<ApiException.Http> { t.thing(Access.Public) }
        assertTrue(t.calls(REFRESH).isEmpty())
    }

    @Test
    fun `a call made while offline signs back in first`() = test("r1") { t ->
        t.on(REFRESH) { error(503, "UNAVAILABLE") }
        t.session.restore()
        t.awaitState { it == SessionState.Offline }
        t.on(REFRESH) { sessionReply("ann", "a1", "r2") }
        t.thingWants("a1")
        assertEquals("\"ok\"", t.thing())
    }

    @Test
    fun `a suspended account is signed out`() = test { t ->
        t.signIn()
        t.on(THING) { error(403, "ACCOUNT_SUSPENDED", "Your account has been suspended.") }
        assertThrows<ApiException.Http> { t.thing() }
        assertEquals(SessionState.SignedOut(SignOutReason.Suspended), t.session.state.value)
        assertNull(t.store.token)
    }

    @Test
    fun `a late suspension notice about somebody else is ignored`() = test { t ->
        t.signIn("ann")
        val gate = Gate()
        t.on(THING) { gate.hold(); error(403, "ACCOUNT_SUSPENDED") }
        val call = async { runCatching { t.thing() } }
        gate.awaitReached()
        t.signIn("bob")
        gate.open()
        assertTrue(call.await().isFailure)
        assertEquals("bob", t.user())
        assertEquals("bob-r1", t.store.token)
    }

    @Test
    fun `other 403s keep the session`() = test { t ->
        t.signIn()
        t.on(THING) { error(403, "MFA_STEP_UP_REQUIRED") }
        try {
            t.thing()
            fail("expected an error")
        } catch (_: ApiException.StepUpRequired) {
        }
        assertEquals("ann", t.user())
    }

    @Test
    fun `tokens don't print`() = test { t ->
        t.signIn()
        assertFalse(t.session.current.toString().contains("ann-1"))
        t.on(REFRESH) { json("""{"accessToken":"leaky-token","user":7}""") }
        t.thingWants("x")
        val e = assertThrows<ApiException.BadResponse> { t.thing() }
        assertFalse(e.stackTraceToString().contains("leaky-token"))
    }
}
