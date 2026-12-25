package com.productexit.app.feature.account

import com.productexit.app.Seen
import com.productexit.app.TestApi
import com.productexit.app.eventually
import java.io.File
import kotlin.coroutines.ContinuationInterceptor
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import mockwebserver3.MockResponse

/** The top of this repository, for checking against the website's and the server's own files. */
val repository = File("../../../..").canonicalFile

/** Runs a test with a fake server on one real thread, which is also the main one, as in the app. */
@OptIn(ExperimentalCoroutinesApi::class)
fun accountTest(stored: String? = null, test: suspend CoroutineScope.(TestApi) -> Unit) = runBlocking {
    Dispatchers.setMain(coroutineContext[ContinuationInterceptor] as CoroutineDispatcher)
    try {
        TestApi(stored).use { api -> withTimeout(30.seconds) { test(api) } }
    } finally {
        Dispatchers.resetMain()
    }
}

const val ME = "/api/v1/me"

/** `GET /api/v1/me`. [more] is more JSON fields. */
fun me(id: String = "ann", email: String = "$id@example.com", more: String = ""): MockResponse =
    TestApi.json("""{"user":{"id":"$id","email":"$email","displayName":"A","platformRole":"user"${if (more.isEmpty()) "" else ",$more"}}}""")

fun json(text: String): JsonElement = Json.parseToJsonElement(text)
fun Seen.json(): JsonElement = json(body)

/** What was sent to [path] with [method], as JSON. */
fun TestApi.sent(method: String, path: String) = calls(path).filter { it.method == method }.map { it.json() }

/** Signs in, with the account as [me] has it. */
suspend fun TestApi.signInWith(reply: MockResponse, id: String = "ann"): AccountApi {
    signIn(id)
    on(ME) { reply }
    return AccountApi(session, api, id).also { it.user() }
}

/** Nobody could answer: the server is there and fails. */
val lost get() = TestApi.error(502, "BAD", "Bad gateway")

suspend fun until(check: () -> Boolean) = eventually(check = check)
