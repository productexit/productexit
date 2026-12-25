package com.productexit.app.feature.listing

import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.WireJson
import java.util.concurrent.Executors
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import mockwebserver3.MockResponse
import org.junit.rules.ExternalResource

/** A main thread of its own, as on a phone, for view models that talk to a fake server. */
class MainThread : ExternalResource() {
    private val thread = Executors.newSingleThreadExecutor()
    override fun before() = Dispatchers.setMain(thread.asCoroutineDispatcher())
    override fun after() {
        Dispatchers.resetMain()
        thread.shutdownNow()
    }
}

suspend fun <T> onMain(block: () -> T): T = withContext(Dispatchers.Main) { block() }

/** Runs [block] with somebody signed in. */
fun signedIn(block: suspend TestApi.() -> Unit) = TestApi().use { server ->
    runBlocking {
        server.signIn("ann")
        server.block()
    }
}

fun TestApi.answer(path: String, body: String, code: Int = 200) = on(path) { TestApi.json(body, code) }
fun TestApi.fails(path: String, status: Int, code: String = "UNKNOWN", message: String = "No.") = on(path) { TestApi.error(status, code, message) }
fun TestApi.done(path: String) = on(path) { MockResponse(code = 204) }

/** Answers with [reply] only once the gate opens. */
fun TestApi.held(path: String, reply: () -> MockResponse) = Gate().also { gate ->
    on(path) {
        gate.hold()
        reply()
    }
}

fun TestApi.bodies(path: String): List<JsonObject> =
    calls(path).filter { it.method == "POST" }.map { WireJson.parseToJsonElement(it.body).jsonObject }

fun JsonObject.text(key: String): String? = (this[key] as? JsonPrimitive)?.content

/** What a server says to a listing endpoint. */
fun listingApi(api: ApiClient) = ListingApi(api)
