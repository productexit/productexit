package com.productexit.app.core.session

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.model.User
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

sealed interface SessionState {
    /** Reading the saved sign-in. */
    data object Restoring : SessionState

    /** A sign-in is saved, but the server couldn't be reached to use it. Not the same as signed out. */
    data object Offline : SessionState
    data class SignedOut(val reason: SignOutReason? = null) : SessionState
    data class SignedIn(val user: User) : SessionState
}

enum class SignOutReason {
    Requested,

    /** The server ended the session. */
    Expired,
    Suspended,

    /** The saved sign-in couldn't be read, or a new one couldn't be saved. */
    Storage,
}

sealed interface SignInResult {
    data object SignedIn : SignInResult

    /** Keep the token in memory only. */
    class NeedsSecondFactor(val mfaToken: String) : SignInResult
}

/** An access token and whose it is. Not a data class, so it never prints the token. */
class ActiveSession internal constructor(
    val user: User,
    internal val accessToken: String,
    private val refreshAt: Long?,
) {
    internal fun with(user: User) = ActiveSession(user, accessToken, refreshAt)

    /** The same sign-in, perhaps with a newer copy of the person. */
    internal fun isSame(other: ActiveSession?) = other != null && other.accessToken == accessToken && other.user.id == user.id

    /** The token is about to expire. Unknown counts as fresh: a 401 will tell. */
    internal fun isStale(now: Long) = refreshAt != null && now >= refreshAt
}

/**
 * Owns the sign-in. The access token is only ever in memory; the refresh token
 * is only in [store].
 *
 * The server replaces the refresh token on every use, and replaying an old one
 * signs the person out everywhere. Hence the rules here: calls that use that
 * token run one at a time ([cookieCalls]), refreshes are shared, a new token is
 * on disk before anything else happens, and every sign-in or sign-out starts a
 * new [epoch] so that an answer from an earlier one is ignored.
 *
 * Lock order: [cookieCalls], then [local]. [local] is never held over a network call.
 */
class SessionRepository(
    private val auth: AuthApi,
    private val store: RefreshTokenStore,
    /** Outlives every screen, so that leaving one can't abandon a refresh halfway. */
    private val scope: CoroutineScope,
    /** Milliseconds that keep counting while the phone sleeps. */
    private val clock: () -> Long,
) {
    private val cookieCalls = Mutex()
    private val local = Mutex()

    // Written under [local].
    private var epoch = 0

    @Volatile
    private var active: ActiveSession? = null

    private val flightLock = Any()
    private var flight: Deferred<Refresh>? = null

    private val _state = MutableStateFlow<SessionState>(SessionState.Restoring)
    val state: StateFlow<SessionState> = _state.asStateFlow()

    /** Who requests are sent as right now. */
    val current: ActiveSession? get() = active

    private sealed interface Refresh {
        data object Done : Refresh
        data object SignedOut : Refresh

        /** Somebody signed in or out meanwhile. */
        data object Superseded : Refresh
        class Unavailable(val error: ApiException, val retry: Boolean) : Refresh
    }

    /** Picks up the saved sign-in, at launch or after being offline. Otherwise does nothing. */
    fun restore() {
        scope.launch {
            local.withLock {
                if (_state.value == SessionState.Offline) _state.value = SessionState.Restoring
            }
            if (_state.value == SessionState.Restoring) refresh()
        }
    }

    /** @param turnstileToken from the bot check, when the server has one. It works once. */
    suspend fun signIn(email: String, password: String, turnstileToken: String? = null): SignInResult =
        signIn { onToken -> auth.login(email, password, turnstileToken, onToken) }

    /**
     * Creates an account and signs in to it. The account may exist all the same after an error that
     * `mayHaveWorked`: trying again then says the email is taken, and signing in works.
     */
    suspend fun signUp(signup: Signup): SignInResult = signIn { onToken -> auth.signUp(signup, onToken) }

    /**
     * Changes the password of [userId]. This session stays signed in; the server ends all the others.
     * Use `ApiClient.changePassword`, which also asks for a two-factor code.
     */
    internal suspend fun changePassword(userId: String, current: String, new: String) {
        if (active?.user?.id != userId) throw ApiException.SessionChanged()
        // Finishes even if the screen goes away: the answer decides whether the session is kept.
        scope.async { cookieCalls.withLock { changePasswordLocked(userId, current, new) } }.await()
    }

    private suspend fun changePasswordLocked(userId: String, current: String, new: String) {
        // Always refresh first. If an earlier refresh's answer was lost, the saved token has been replaced on the
        // server; sent as it is, it would keep no session, and the next refresh would sign the person out.
        when (val refreshed = refreshLocked()) {
            Refresh.Done -> Unit
            Refresh.SignedOut, Refresh.Superseded -> throw ApiException.SessionChanged()
            is Refresh.Unavailable -> throw refreshed.error
        }
        val (sender, token) = local.withLock { active to (store.read() as? StoredToken.Present)?.value }
        if (sender == null || token == null || sender.user.id != userId) throw ApiException.SessionChanged()
        val reply = try {
            auth.changePassword(sender.accessToken, token, current, new)
        } catch (_: ApiException) {
            throw ApiException.PasswordChangeUnconfirmed()
        }
        if (reply.isSuccessful) return
        // Only a 4xx is a refusal. A proxy can answer 502 after the server has acted.
        if (reply.status !in 400..499) throw ApiException.PasswordChangeUnconfirmed()
        val error = reply.toException()
        if (error.code == ErrorCode.ACCOUNT_SUSPENDED) onSuspended(sender)
        throw error
    }

    /** Takes in a newer copy of the signed-in person, such as after they edited their profile. */
    suspend fun update(user: User) = local.withLock {
        val now = active ?: return@withLock
        if (now.user.id != user.id) return@withLock
        active = now.with(user)
        _state.value = SessionState.SignedIn(user)
    }

    suspend fun signInWithSecondFactor(mfaToken: String, factor: SecondFactor): SignInResult =
        signIn { onToken -> auth.loginMfa(mfaToken, factor, onToken) }

    /** Signed out on this phone when it returns. The server is told in the background. */
    suspend fun signOut() = withContext(NonCancellable) {
        local.withLock {
            val token = readForRevoking()
            endLocked(SignOutReason.Requested)
            // Also ends whatever an unfinished refresh turns this token into.
            token?.let(::revokeInBackground)
        }
    }

    /** The server said [sender]'s account is suspended. A late answer about an old token is ignored. */
    suspend fun onSuspended(sender: ActiveSession) = withContext(NonCancellable) {
        local.withLock { if (sender.isSame(active)) endLocked(SignOutReason.Suspended) }
    }

    /**
     * The session to send a request with, refreshed first if it's about to expire:
     * public endpoints answer an expired token as if signed out, with no 401 to
     * react to. Null means send it signed out, which only happens unless [required].
     */
    suspend fun ready(required: Boolean): ActiveSession? {
        val now = active
        if (now != null && !now.isStale(clock())) return now
        if (now == null) {
            if (!required) return null
            if (_state.value is SessionState.SignedOut) throw ApiException.SignedOut()
        }
        val result = refresh()
        if (result is Refresh.Unavailable) {
            if (required) throw result.error
            return active
        }
        return active ?: if (required) throw ApiException.SignedOut() else null
    }

    /**
     * After a 401: a newer session for the same person, or null when there is none
     * and the 401 stands. Throws when the server can't be reached to find out.
     */
    suspend fun recover(sender: ActiveSession): ActiveSession? {
        repeat(2) {
            val now = active ?: return null
            if (!now.isSame(sender)) return now.takeIf { it.user.id == sender.user.id }
            val result = refresh()
            if (result is Refresh.Unavailable) throw result.error
        }
        return null
    }

    // --- Refresh ---

    /** Everyone who asks while one is running gets that one's result. */
    private suspend fun refresh(): Refresh {
        val shared = synchronized(flightLock) {
            flight?.takeIf { it.isActive } ?: scope.async { refreshOnce() }.also { flight = it }
        }
        return shared.await()
    }

    private suspend fun refreshOnce(): Refresh = cookieCalls.withLock { refreshLocked() }

    /** Under [cookieCalls]. */
    private suspend fun refreshLocked(): Refresh {
        val started = local.withLock { epoch }
        var result = attemptRefresh(started)
        if (result is Refresh.Unavailable && result.retry) {
            delay(RETRY_DELAY)
            result = attemptRefresh(started)
        }
        if (result is Refresh.Unavailable) {
            local.withLock { if (epoch == started && active == null) _state.value = SessionState.Offline }
        }
        return result
    }

    private suspend fun attemptRefresh(started: Int): Refresh {
        return try {
            // Read each time: a first attempt may have saved a new token before it failed.
            val token = local.withLock {
                if (epoch != started) return Refresh.Superseded
                when (val stored = store.read()) {
                    is StoredToken.Present -> stored.value
                    StoredToken.None -> {
                        endLocked(if (active == null) null else SignOutReason.Expired)
                        return Refresh.SignedOut
                    }
                    StoredToken.Unreadable -> {
                        endLocked(SignOutReason.Storage)
                        return Refresh.SignedOut
                    }
                }
            }
            val reply = auth.refresh(token) { new ->
                local.withLock { if (epoch == started) saveRotated(new) }
            }
            local.withLock {
                if (epoch != started) return Refresh.Superseded
                activate(reply)
            }
            Refresh.Done
        } catch (e: ApiException.Http) {
            when {
                e.status == 401 || e.status == 403 -> local.withLock {
                    if (epoch != started) return Refresh.Superseded
                    endLocked(if (e.code == ErrorCode.ACCOUNT_SUSPENDED) SignOutReason.Suspended else SignOutReason.Expired)
                    Refresh.SignedOut
                }
                else -> Refresh.Unavailable(e, retry = e.status >= 500)
            }
        } catch (e: ApiException) {
            when {
                // Also how a failed save ends: it has already signed the person out.
                local.withLock { epoch } != started -> Refresh.Superseded
                else -> Refresh.Unavailable(e, retry = e is ApiException.Network)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            Refresh.Unavailable(ApiException.BadResponse(), retry = false)
        }
    }

    /**
     * Saves a rotated token. If that fails, the one on disk is already spent, and
     * using it again would end every session the person has. So end this one cleanly.
     */
    private suspend fun saveRotated(token: String) {
        try {
            store.write(token)
        } catch (e: ApiException.Storage) {
            endLocked(SignOutReason.Storage)
            revokeInBackground(token)
            throw e
        }
    }

    // --- Sign in ---

    private suspend fun signIn(call: suspend (onToken: suspend (String) -> Unit) -> LoginReply): SignInResult =
        cookieCalls.withLock {
            var mine = local.withLock { epoch }
            var saved = false
            var finished = false
            try {
                val reply = call { token ->
                    withContext(NonCancellable) {
                        local.withLock {
                            if (epoch != mine) {
                                // Signed out while signing in: don't come back.
                                revokeInBackground(token)
                                throw ApiException.SessionChanged()
                            }
                            val replaced = readForRevoking()
                            try {
                                store.write(token)
                            } catch (e: ApiException.Storage) {
                                revokeInBackground(token)
                                throw e
                            }
                            mine = ++epoch
                            active = null
                            saved = true
                            if (replaced != null && replaced != token) revokeInBackground(replaced)
                        }
                    }
                }
                when (reply) {
                    is LoginReply.MfaRequired -> SignInResult.NeedsSecondFactor(reply.mfaToken)
                    is LoginReply.SignedIn -> withContext(NonCancellable) {
                        local.withLock {
                            if (epoch != mine) throw ApiException.SessionChanged()
                            activate(reply)
                            finished = true
                        }
                        SignInResult.SignedIn
                    }
                }
            } finally {
                if (saved && !finished) {
                    // Signed in, but the rest of the answer was lost. A refresh will fetch it.
                    withContext(NonCancellable) {
                        local.withLock { if (epoch == mine) _state.value = SessionState.Offline }
                    }
                }
            }
        }

    // --- Under [local] ---

    private fun activate(reply: LoginReply.SignedIn) {
        val refreshAt = reply.lifetimeMillis?.let { clock() + it - minOf(EXPIRY_MARGIN_MS, it / 10) }
        active = ActiveSession(reply.user, reply.accessToken, refreshAt)
        _state.value = SessionState.SignedIn(reply.user)
    }

    private suspend fun endLocked(reason: SignOutReason?) {
        epoch++
        active = null
        store.clear()
        _state.value = SessionState.SignedOut(reason)
    }

    private suspend fun readForRevoking(): String? = try {
        (store.read() as? StoredToken.Present)?.value
    } catch (_: ApiException.Storage) {
        null
    }

    /** Best effort: the token is already gone from this phone. */
    private fun revokeInBackground(token: String) {
        scope.launch {
            cookieCalls.withLock {
                try {
                    auth.logout(token)
                } catch (e: ApiException) {
                    if (e is ApiException.Http && e.status < 500) return@withLock
                    delay(RETRY_DELAY)
                    try {
                        auth.logout(token)
                    } catch (_: ApiException) {
                        // It expires by itself.
                    }
                }
            }
        }
    }

    private companion object {
        val RETRY_DELAY = 500.milliseconds
        const val EXPIRY_MARGIN_MS = 30_000L
    }
}
