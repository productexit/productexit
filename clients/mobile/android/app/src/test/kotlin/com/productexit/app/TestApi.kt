package com.productexit.app

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.HttpTransport
import com.productexit.app.core.session.AuthApi
import com.productexit.app.core.session.RefreshTokenStore
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import com.productexit.app.core.session.StoredToken
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withTimeout
import mockwebserver3.Dispatcher
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest

/** A request as the fake server saw it. */
class Seen(val method: String, val path: String, val query: String?, val cookie: String?, val auth: String?, val agent: String?, val body: String)

/** A fake API, with a real session and client talking to it over HTTP. */
class TestApi(stored: String? = null) : AutoCloseable {
    val server = MockWebServer()
    val seen = CopyOnWriteArrayList<Seen>()
    val store = FakeStore(stored)
    private val handlers = ConcurrentHashMap<String, (Seen) -> MockResponse>()
    private val authRunning = AtomicInteger()
    val mostAuthAtOnce = AtomicInteger()

    @Volatile
    var now = 0L

    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    val transport: HttpTransport
    val session: SessionRepository
    val api: ApiClient

    init {
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                val path = request.url.encodedPath
                val item = Seen(
                    request.method, path, request.url.encodedQuery, request.headers["Cookie"],
                    request.headers["Authorization"], request.headers["User-Agent"], request.body?.utf8().orEmpty(),
                )
                val isAuth = path.startsWith("/api/v1/auth/")
                if (isAuth) mostAuthAtOnce.accumulateAndGet(authRunning.incrementAndGet(), ::maxOf)
                seen += item
                try {
                    return handlers[path]?.invoke(item) ?: error(404, "NOT_FOUND")
                } finally {
                    if (isAuth) authRunning.decrementAndGet()
                }
            }
        }
        server.start()
        transport = HttpTransport(HttpTransport.client(), server.url("/"), "ProductExit-Android/test")
        session = SessionRepository(AuthApi(transport), store, scope) { now }
        api = ApiClient(transport, session)
        on(LOGOUT) { MockResponse(code = 204) }
    }

    fun on(path: String, handler: (Seen) -> MockResponse) {
        handlers[path] = handler
    }

    fun calls(path: String) = seen.filter { it.path == path }

    /** Signs in as [userId] with access token `<userId>-1` and refresh token `<userId>-r1`. */
    suspend fun signIn(userId: String = "ann") {
        on(LOGIN) { sessionReply(userId, "$userId-1", "$userId-r1") }
        session.signIn("$userId@example.com", "secret")
    }

    suspend fun awaitState(match: (SessionState) -> Boolean): SessionState = withTimeout(10.seconds) { session.state.first(match) }

    override fun close() {
        scope.cancel()
        server.close()
    }

    companion object {
        const val LOGIN = "/api/v1/auth/login"
        const val MFA = "/api/v1/auth/login/mfa"
        const val REFRESH = "/api/v1/auth/refresh"
        const val LOGOUT = "/api/v1/auth/logout"
        const val THING = "/api/v1/thing"

        private const val DATE = "Thu, 10 Dec 2026 12:00:00 GMT"

        /** The access token lasts 15 minutes after [DATE]. */
        fun sessionReply(userId: String, access: String, refresh: String?): MockResponse = json(
            """{"user":{"id":"$userId","email":"$userId@example.com","displayName":"$userId","platformRole":"user"},
                "accessToken":"$access","accessTokenExpiresAt":"2026-12-10T12:15:00.123456789Z"}""",
        ).newBuilder().setHeader("Date", DATE).apply {
            if (refresh != null) addHeader("Set-Cookie", "bts_refresh=$refresh; Path=/api/v1/auth; HttpOnly; Secure; SameSite=Lax")
        }.build()

        fun json(body: String, code: Int = 200): MockResponse =
            MockResponse.Builder().code(code).setHeader("Content-Type", "application/json").body(body).build()

        fun error(status: Int, code: String, message: String = "No."): MockResponse =
            json("""{"error":{"code":"$code","message":"$message"}}""", status)
    }
}

/** Holds a server's answer until the test lets it go. */
class Gate {
    private val reached = CountDownLatch(1)
    private val open = CountDownLatch(1)

    /** Called by the fake server. */
    fun hold() {
        reached.countDown()
        check(open.await(10, TimeUnit.SECONDS)) { "the gate was never opened" }
    }

    suspend fun awaitReached() = eventually("the request never arrived") { reached.count == 0L }
    fun open() = open.countDown()
}

suspend fun eventually(message: String = "never happened", check: () -> Boolean) {
    repeat(500) {
        if (check()) return
        delay(10)
    }
    throw AssertionError(message)
}

class FakeStore(@Volatile var token: String?) : RefreshTokenStore {
    @Volatile var unreadable = false
    @Volatile var failReads = false
    @Volatile var failWrites = false

    /** Runs before a write lands. */
    @Volatile var beforeWrite: suspend () -> Unit = {}

    override suspend fun read(): StoredToken {
        if (failReads) throw ApiException.Storage()
        if (unreadable) return StoredToken.Unreadable
        return token?.let { StoredToken.Present(it) } ?: StoredToken.None
    }

    override suspend fun write(token: String) {
        beforeWrite()
        if (failWrites) throw ApiException.Storage()
        unreadable = false
        this.token = token
    }

    override suspend fun clear() {
        token = null
        unreadable = false
    }
}
