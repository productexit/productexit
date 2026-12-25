package com.productexit.app.core.net

import com.productexit.app.core.session.ActiveSession
import com.productexit.app.core.session.SecondFactor
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.StepUpGate
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.serializer
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.MultipartBody
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody

/** Who a request is for. */
enum class Access {
    /** Works signed out; signed in, the answer may hold more. */
    Public,

    /** Needs a session. */
    SignedIn,
}

/** A refusal the whole app reacts to, such as `EMAIL_NOT_VERIFIED`, and whose request it was. */
data class Refusal(val code: String, val userId: String)

/** A file to send in a form. */
class UploadFile(val name: String, val contentType: String, val bytes: ByteArray)

/**
 * Calls the API as the signed-in person: adds the access token, refreshes it once
 * on a 401, asks for a fresh two-factor code when the server wants one, and never
 * resends a request as somebody else.
 */
class ApiClient(
    private val transport: HttpTransport,
    private val session: SessionRepository,
    val stepUp: StepUpGate = StepUpGate(session),
) {
    private val _refusals = MutableSharedFlow<Refusal>(extraBufferCapacity = 16, onBufferOverflow = BufferOverflow.DROP_OLDEST)

    /** Errors of signed-in requests, for what the app shows about the account itself. The caller still gets the error. */
    val refusals: SharedFlow<Refusal> = _refusals.asSharedFlow()

    suspend inline fun <reified T> get(
        path: String,
        query: List<Pair<String, String>> = emptyList(),
        access: Access = Access.SignedIn,
    ): T = send("GET", path, query, body = null, access).decode(serializer<T>())

    suspend inline fun <reified B, reified T> post(path: String, body: B, access: Access = Access.SignedIn): T =
        send("POST", path, emptyList(), encode(body, serializer<B>()), access).decode(serializer<T>())

    suspend inline fun <reified B, reified T> put(path: String, body: B): T =
        send("PUT", path, emptyList(), encode(body, serializer<B>()), Access.SignedIn).decode(serializer<T>())

    suspend inline fun <reified B, reified T> patch(path: String, body: B): T =
        send("PATCH", path, emptyList(), encode(body, serializer<B>()), Access.SignedIn).decode(serializer<T>())

    /** For endpoints whose answer has no content, or whose content doesn't matter. */
    suspend inline fun <reified B> call(method: String, path: String, body: B, access: Access = Access.SignedIn) {
        send(method, path, emptyList(), encode(body, serializer<B>()), access)
    }

    /** The same, with nothing to send. */
    suspend fun call(method: String, path: String, access: Access = Access.SignedIn) {
        send(method, path, emptyList(), body = null, access)
    }

    /** Sends text fields and files as a form. */
    suspend fun upload(path: String, field: String, files: List<UploadFile>, fields: Map<String, String> = emptyMap()): HttpReply {
        val form = MultipartBody.Builder().setType(MultipartBody.FORM)
        fields.forEach { (name, value) -> form.addFormDataPart(name, value) }
        files.forEach { form.addFormDataPart(field, it.name, it.bytes.toRequestBody(it.contentType.toMediaTypeOrNull())) }
        return answer("POST", path, emptyList(), form.build(), Access.SignedIn)
    }

    @PublishedApi
    internal fun <B> encode(body: B, type: KSerializer<B>): String = WireJson.encodeToString(type, body)

    /** The raw reply of a successful call, for files and for what the helpers above don't cover. */
    suspend fun send(
        method: String,
        path: String,
        query: List<Pair<String, String>> = emptyList(),
        body: String? = null,
        access: Access = Access.SignedIn,
    ): HttpReply = answer(method, path, query, body?.toRequestBody(JSON_MEDIA) ?: emptyBodyFor(method), access)

    /** Sends a fresh second factor. Good for ten minutes. */
    suspend fun confirmStepUp(factor: SecondFactor) = call(
        "POST",
        STEP_UP_PATH,
        when (factor) {
            is SecondFactor.Code -> StepUpBody(code = factor.value.filterNot(Char::isWhitespace))
            is SecondFactor.RecoveryCode -> StepUpBody(recoveryCode = factor.value.filterNot(Char::isWhitespace))
        },
    )

    /** Changes the password, with one step-up when the server wants it. This session stays signed in. */
    suspend fun changePassword(current: String, new: String) {
        val user = session.current?.user ?: throw ApiException.SignedOut()
        try {
            session.changePassword(user.id, current, new)
        } catch (refusal: ApiException.StepUpRequired) {
            confirm(user.id, refusal)
            session.changePassword(user.id, current, new)
        }
    }

    private suspend fun answer(
        method: String,
        path: String,
        query: List<Pair<String, String>>,
        body: RequestBody?,
        access: Access,
    ): HttpReply {
        val asked = session.current
        val sender = session.ready(required = access == Access.SignedIn)
        if (asked != null && sender != null && sender.user.id != asked.user.id) throw ApiException.SessionChanged()
        return try {
            attempt(method, path, query, body, sender)
        } catch (refusal: ApiException.StepUpRequired) {
            if (sender == null || path == STEP_UP_PATH) throw refusal
            confirm(sender.user.id, refusal)
            val now = session.ready(required = true)
            if (now?.user?.id != sender.user.id) throw ApiException.SessionChanged()
            attempt(method, path, query, body, now)
        }
    }

    /** Throws unless the server accepted a fresh code from [userId]. */
    private suspend fun confirm(userId: String, refusal: ApiException.StepUpRequired) {
        if (stepUp.confirm(userId)) return
        throw if (session.current?.user?.id == userId) refusal else ApiException.SessionChanged()
    }

    private suspend fun attempt(
        method: String,
        path: String,
        query: List<Pair<String, String>>,
        body: RequestBody?,
        first: ActiveSession?,
    ): HttpReply {
        var sender = first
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
        if (sender != null) {
            if (error.code == ErrorCode.ACCOUNT_SUSPENDED) session.onSuspended(sender)
            _refusals.tryEmit(Refusal(error.code, sender.user.id))
        }
        throw error
    }

    private suspend fun exchange(
        method: String,
        path: String,
        query: List<Pair<String, String>>,
        body: RequestBody?,
        sender: ActiveSession?,
    ): HttpReply {
        val request = transport.request(path, query).method(method, body)
        if (sender != null) request.header("Authorization", "Bearer ${sender.accessToken}")
        return transport.exchange(request.build(), timeout = if (body is MultipartBody) UPLOAD_TIMEOUT else TIMEOUT)
    }

    private fun emptyBodyFor(method: String) =
        if (method in setOf("POST", "PUT", "PATCH")) ByteArray(0).toRequestBody() else null

    private companion object {
        const val STEP_UP_PATH = "/api/v1/me/mfa/step-up"
    }
}

@Serializable
private class StepUpBody(val code: String? = null, val recoveryCode: String? = null)

private val HEX = "0123456789ABCDEF"

/** One path segment of an API address, whatever a link or the server put in it: `../me` can't climb. */
fun segment(value: String): String = buildString {
    for (byte in value.toByteArray()) {
        val c = byte.toInt().toChar()
        if (c in 'a'..'z' || c in 'A'..'Z' || c in '0'..'9' || c == '-' || c == '_') {
            append(c)
        } else {
            append('%').append(HEX[(byte.toInt() shr 4) and 15]).append(HEX[byte.toInt() and 15])
        }
    }
}
