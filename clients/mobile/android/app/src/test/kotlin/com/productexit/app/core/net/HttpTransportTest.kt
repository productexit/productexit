package com.productexit.app.core.net

import com.productexit.app.TestApi
import com.productexit.app.TestApi.Companion.THING
import com.productexit.app.TestApi.Companion.json
import java.util.concurrent.Callable
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.asResponseBody
import okio.Buffer
import okio.ForwardingSource
import okio.buffer
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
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

    /** Android ends an app that touches the network on its main thread, and closing an unread answer does. */
    @Test
    fun `an answer to a cancelled request is not closed on the caller's thread`() {
        val main = Executors.newSingleThreadExecutor { Thread(it, "main") }
        val mainThread = main.submit(Callable { Thread.currentThread() }).get()
        val closedOn = LinkedBlockingQueue<Thread>()
        val client = HttpTransport.client().newBuilder().addInterceptor { chain ->
            val body = object : ForwardingSource(Buffer().writeUtf8("\"late\"")) {
                override fun close() {
                    closedOn += Thread.currentThread()
                    super.close()
                }
            }
            Response.Builder().request(chain.request()).protocol(Protocol.HTTP_1_1).code(200).message("OK")
                .body(body.buffer().asResponseBody()).build()
        }.build()
        val transport = HttpTransport(client, "http://localhost/".toHttpUrl(), "test")
        val scope = CoroutineScope(main.asCoroutineDispatcher())
        val answered = CountDownLatch(1)
        val held = CountDownLatch(1)
        client.dispatcher.idleCallback = Runnable { answered.countDown() }
        // The main thread is busy while the answer comes in, and the request is cancelled before it gets round to it.
        main.execute { held.await(5, TimeUnit.SECONDS) }
        val job = scope.launch(start = CoroutineStart.UNDISPATCHED) { transport.exchange(transport.request(THING).build()) }
        answered.await(5, TimeUnit.SECONDS)
        job.cancel()
        held.countDown()
        val thread = closedOn.poll(5, TimeUnit.SECONDS)
        main.shutdown()
        assertNotNull("the answer was never closed", thread)
        assertNotEquals(mainThread, thread)
    }
}
