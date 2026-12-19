package com.productexit.app.core.net

import com.productexit.app.TestApi
import com.productexit.app.TestApi.Companion.THING
import com.productexit.app.TestApi.Companion.json
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class HttpTransportTest {
    private fun failure(reply: MockResponse): ApiException.Http = TestApi().use { t ->
        t.on(THING) { reply }
        runBlocking {
            try {
                t.api.get<String>(THING, access = Access.Public)
                throw AssertionError("expected an error")
            } catch (e: ApiException.Http) {
                e
            }
        }
    }

    @Test
    fun `an API error keeps its code, message and details`() {
        val e = failure(json("""{"error":{"code":"LEGAL","message":"Fill it in.","missing":["A","B"],"reason":"new field"}}""", 409))
        assertEquals(409, e.status)
        assertEquals("LEGAL", e.code)
        assertEquals("Fill it in.", e.message)
        assertEquals(listOf("A", "B"), e.missing)
    }

    @Test
    fun `a rate limit says how long to wait`() {
        val limited = TestApi.error(429, "RATE_LIMITED").newBuilder()
        assertEquals(90L, failure(limited.setHeader("Retry-After", "90").build()).retryAfterSeconds)
        assertEquals(null, failure(limited.setHeader("Retry-After", "soon").build()).retryAfterSeconds)
    }

    @Test
    fun `step-up has its own type`() {
        assertTrue(failure(TestApi.error(403, "MFA_STEP_UP_REQUIRED")) is ApiException.StepUpRequired)
    }

    @Test
    fun `a proxy's error page is still an error`() {
        val e = failure(MockResponse(code = 502, body = "<html>Bad gateway</html>"))
        assertEquals(502, e.status)
        assertEquals(ErrorCode.UNKNOWN, e.code)
    }

    @Test
    fun `a redirect is not followed`() = TestApi().use { t ->
        t.on("/api/v1/elsewhere") { json("\"followed\"") }
        val e = runBlocking {
            t.on(THING) { MockResponse.Builder().code(302).setHeader("Location", "/api/v1/elsewhere").build() }
            runCatching { t.api.get<String>(THING, access = Access.Public) }.exceptionOrNull()
        }
        assertEquals(302, (e as ApiException.Http).status)
        assertTrue(t.calls("/api/v1/elsewhere").isEmpty())
    }

    @Test
    fun `a path can't leave the API host`() = TestApi().use { t ->
        assertEquals(t.server.hostName, t.transport.request("/api/v1/../../@evil.example/x").build().url.host)
        assertThrows(IllegalArgumentException::class.java) { t.transport.request("//evil.example/api/") }
        assertThrows(IllegalArgumentException::class.java) { t.transport.request("https://evil.example/api/") }
        Unit
    }

    @Test
    fun `query values are escaped`() = TestApi().use { t ->
        assertEquals("q=a%26b%3Dc", t.transport.request("/api/v1/x", listOf("q" to "a&b=c")).build().url.encodedQuery)
    }
}
