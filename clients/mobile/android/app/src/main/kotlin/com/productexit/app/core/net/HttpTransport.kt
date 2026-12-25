package com.productexit.app.core.net

import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.SerializationException
import kotlinx.serialization.serializer
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.coroutines.executeAsync

internal val JSON_MEDIA = "application/json".toMediaType()
internal val TIMEOUT = 30.seconds

/** Files take longer on a phone's connection. */
internal val UPLOAD_TIMEOUT = 180.seconds

/** A complete answer. Not a data class, so a body holding tokens can't end up in a log line. */
class HttpReply(
    val status: Int,
    val bytes: ByteArray,
    private val retryAfter: String? = null,
    /** Without parameters, such as `application/pdf`. */
    val contentType: String? = null,
) {
    val body: String get() = bytes.decodeToString()
    val isSuccessful get() = status in 200..299

    inline fun <reified T> decode(): T = decode(serializer<T>())

    fun <T> decode(type: DeserializationStrategy<T>): T = try {
        WireJson.decodeFromString(type, body)
    } catch (_: SerializationException) {
        throw ApiException.BadResponse()
    } catch (_: IllegalArgumentException) {
        throw ApiException.BadResponse()
    }

    fun toException(): ApiException.Http {
        val error = try {
            WireJson.decodeFromString(ErrorBody.serializer(), body).error
        } catch (_: IllegalArgumentException) {
            // Not from the API itself: a proxy's error page, for example.
            return ApiException.Http(status, ErrorCode.UNKNOWN, "Something went wrong (error $status). Try again.")
        }
        if (error.code == ErrorCode.MFA_STEP_UP_REQUIRED) return ApiException.StepUpRequired(error.message)
        val wait = retryAfter?.trim()?.toLongOrNull()?.takeIf { it > 0 }
        return ApiException.Http(status, error.code, error.message, error.missing.orEmpty(), wait)
    }
}

/** Sends requests to the one configured API host. It knows nothing about sessions. */
class HttpTransport(
    private val client: OkHttpClient,
    private val baseUrl: HttpUrl,
    private val userAgent: String,
) {
    /** A request to [path] on the API host. A path can never point at another host. */
    fun request(path: String, query: List<Pair<String, String>> = emptyList()): Request.Builder {
        require(path.startsWith("/api/")) { "API paths start with /api/" }
        val url = baseUrl.newBuilder().encodedPath(path)
            .apply { query.forEach { (name, value) -> addQueryParameter(name, value) } }
            .build()
        return Request.Builder().url(url)
            // Sent explicitly: the server counts OkHttp's own user agent as a bot.
            .header("User-Agent", userAgent)
            .header("Accept", "application/json")
    }

    /**
     * [onHeaders] runs before the body is read, so it happens even if the connection drops there.
     *
     * All of it is off the caller's thread. A request cancelled as its answer arrives has that answer closed on the
     * thread it was waiting on, closing can read what is left of it, and Android ends an app that does so on the main one.
     */
    suspend fun exchange(
        request: Request,
        timeout: Duration = TIMEOUT,
        onHeaders: suspend (Response) -> Unit = {},
    ): HttpReply = withContext(Dispatchers.IO) {
        val call = client.newCall(request)
        call.timeout().timeout(timeout.inWholeMilliseconds, TimeUnit.MILLISECONDS)
        try {
            call.executeAsync().use { response ->
                onHeaders(response)
                HttpReply(response.code, response.body.bytes(), response.header("Retry-After"), response.header("Content-Type")?.substringBefore(';')?.trim())
            }
        } catch (e: IOException) {
            throw ApiException.Network(e)
        }
    }

    companion object {
        fun client(): OkHttpClient = OkHttpClient.Builder()
            // The refresh cookie is handled by hand (AuthApi), never by the HTTP stack.
            .cookieJar(CookieJar.NO_COOKIES)
            // A redirect could carry that cookie to another host. The API never redirects.
            .followRedirects(false)
            .followSslRedirects(false)
            .build()
    }
}
