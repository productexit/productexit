package com.productexit.app.core.net

import com.productexit.app.core.session.ActiveSession
import com.productexit.app.core.session.SessionRepository
import kotlinx.serialization.KSerializer
import kotlinx.serialization.serializer
import okhttp3.RequestBody.Companion.toRequestBody

/** Who a request is for. */
enum class Access {
    /** Works signed out; signed in, the answer may hold more. */
    Public,

    /** Needs a session. */
    SignedIn,
}

/**
 * Calls the API as the signed-in person: adds the access token, refreshes it once
 * on a 401, and never resends a request as somebody else.
 */
class ApiClient(private val transport: HttpTransport, private val session: SessionRepository) {

    suspend inline fun <reified T> get(
        path: String,
        query: List<Pair<String, String>> = emptyList(),
        access: Access = Access.SignedIn,
    ): T = send("GET", path, query, body = null, access).decode(serializer<T>())

    suspend inline fun <reified B, reified T> post(path: String, body: B): T =
        send("POST", path, emptyList(), encode(body, serializer<B>()), Access.SignedIn).decode(serializer<T>())

    @PublishedApi
    internal fun <B> encode(body: B, type: KSerializer<B>): String = WireJson.encodeToString(type, body)

    /** The raw reply of a successful call, for methods and bodies the helpers above don't cover. */
    suspend fun send(
        method: String,
        path: String,
        query: List<Pair<String, String>>,
        body: String?,
        access: Access,
    ): HttpReply {
        val asked = session.current
        var sender = session.ready(required = access == Access.SignedIn)
        if (asked != null && sender != null && sender.user.id != asked.user.id) throw ApiException.SessionChanged()

        var reply = exchange(method, path, query, body, sender)
        if (reply.status == 401 && sender != null) {
            val fresh = session.recover(sender)
            if (fresh != null) {
                sender = fresh
                reply = exchange(method, path, query, body, sender)
            }
        }
        if (reply.isSuccessful) return reply

        val error = reply.toException()
        if (error.code == ErrorCode.ACCOUNT_SUSPENDED && sender != null) session.onSuspended(sender)
        throw error
    }

    private suspend fun exchange(
        method: String,
        path: String,
        query: List<Pair<String, String>>,
        body: String?,
        sender: ActiveSession?,
    ): HttpReply {
        val request = transport.request(path, query)
            .method(method, body?.toRequestBody(JSON_MEDIA) ?: emptyBodyFor(method))
        if (sender != null) request.header("Authorization", "Bearer ${sender.accessToken}")
        return transport.exchange(request.build())
    }

    private fun emptyBodyFor(method: String) =
        if (method in setOf("POST", "PUT", "PATCH")) ByteArray(0).toRequestBody() else null
}
