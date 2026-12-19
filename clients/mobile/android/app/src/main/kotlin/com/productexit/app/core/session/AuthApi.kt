package com.productexit.app.core.session

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.HttpReply
import com.productexit.app.core.net.HttpTransport
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.JSON_MEDIA
import com.productexit.app.core.net.WireJson
import com.productexit.app.model.User
import java.time.Duration
import java.time.Instant
import kotlin.time.Duration.Companion.seconds
import kotlinx.serialization.Serializable
import okhttp3.Cookie
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response

/** The second factor: exactly one of the two. */
sealed interface SecondFactor {
    class Code(val value: String) : SecondFactor
    class RecoveryCode(val value: String) : SecondFactor
}

internal sealed interface LoginReply {
    /** [lifetimeMillis] is how long the access token lasts by the server's clock, or null if unknown. */
    class SignedIn(val user: User, val accessToken: String, val lifetimeMillis: Long?) : LoginReply
    class MfaRequired(val mfaToken: String) : LoginReply
}

/**
 * The endpoints that read or write the refresh cookie. Only [SessionRepository]
 * calls them, one at a time. This is the only code that sends the refresh token.
 *
 * Each call hands a new refresh token to `onRefreshToken` as soon as the headers
 * arrive, and does nothing else until that returns.
 */
class AuthApi(private val transport: HttpTransport) {

    internal suspend fun login(email: String, password: String, onRefreshToken: suspend (String) -> Unit): LoginReply =
        signIn("login", WireJson.encodeToString(LoginRequest.serializer(), LoginRequest(email, password)), onRefreshToken)

    internal suspend fun loginMfa(mfaToken: String, factor: SecondFactor, onRefreshToken: suspend (String) -> Unit): LoginReply {
        val body = when (factor) {
            is SecondFactor.Code -> MfaRequest(mfaToken, code = factor.value)
            is SecondFactor.RecoveryCode -> MfaRequest(mfaToken, recoveryCode = factor.value)
        }
        return signIn("login/mfa", WireJson.encodeToString(MfaRequest.serializer(), body), onRefreshToken)
    }

    /** Ten seconds, so that one retry still falls in the server's 30 second reuse window. */
    internal suspend fun refresh(refreshToken: String, onRefreshToken: suspend (String) -> Unit): LoginReply.SignedIn =
        call("refresh", ByteArray(0).toRequestBody(), refreshToken, timeout = 10.seconds, onRefreshToken) as? LoginReply.SignedIn
            ?: throw ApiException.BadResponse()

    internal suspend fun logout(refreshToken: String) {
        val request = transport.request("$AUTH_PATH/logout")
            .header("Cookie", "$REFRESH_COOKIE=$refreshToken")
            .post(ByteArray(0).toRequestBody())
            .build()
        val reply = transport.exchange(request, timeout = 10.seconds)
        if (!reply.isSuccessful) throw reply.toException()
    }

    private suspend fun signIn(path: String, json: String, onRefreshToken: suspend (String) -> Unit): LoginReply =
        call(path, json.toRequestBody(JSON_MEDIA), refreshToken = null, timeout = 30.seconds, onRefreshToken)

    private suspend fun call(
        path: String,
        body: RequestBody,
        refreshToken: String?,
        timeout: kotlin.time.Duration,
        onRefreshToken: suspend (String) -> Unit,
    ): LoginReply {
        val request = transport.request("$AUTH_PATH/$path").post(body)
        if (refreshToken != null) request.header("Cookie", "$REFRESH_COOKIE=$refreshToken")
        var gotToken = false
        var serverTime: Instant? = null
        val reply = transport.exchange(request.build(), timeout) { response ->
            serverTime = response.headers.getInstantOrNull()
            if (response.isSuccessful) {
                refreshTokenFrom(response)?.let {
                    gotToken = true
                    onRefreshToken(it)
                }
            }
        }
        if (!reply.isSuccessful) throw reply.toException()
        return parse(reply, gotToken, serverTime)
    }

    private fun parse(reply: HttpReply, gotToken: Boolean, serverTime: Instant?): LoginReply {
        val body = reply.decode(SessionBody.serializer())
        if (body.mfaRequired) return LoginReply.MfaRequired(body.mfaToken ?: throw ApiException.BadResponse())
        if (!gotToken || body.user == null || body.accessToken == null || body.accessTokenExpiresAt == null) {
            throw ApiException.BadResponse()
        }
        // Measured against the server's own clock, because the phone's may be wrong.
        val lifetime = serverTime?.let { Duration.between(it, body.accessTokenExpiresAt).toMillis() }
        return LoginReply.SignedIn(body.user, body.accessToken, lifetime)
    }

    private fun refreshTokenFrom(response: Response): String? =
        response.headers("Set-Cookie")
            .mapNotNull { Cookie.parse(response.request.url, it) }
            .lastOrNull { it.name == REFRESH_COOKIE }
            ?.value?.takeIf { it.isNotEmpty() }

    private fun okhttp3.Headers.getInstantOrNull(): Instant? = getDate("Date")?.toInstant()

    private companion object {
        const val AUTH_PATH = "/api/v1/auth"
        const val REFRESH_COOKIE = "bts_refresh"
    }
}

@Serializable
private class LoginRequest(val email: String, val password: String)

@Serializable
private class MfaRequest(val mfaToken: String, val code: String? = null, val recoveryCode: String? = null)

@Serializable
private class SessionBody(
    val mfaRequired: Boolean = false,
    val mfaToken: String? = null,
    val user: User? = null,
    val accessToken: String? = null,
    @Serializable(with = InstantSerializer::class) val accessTokenExpiresAt: Instant? = null,
)
