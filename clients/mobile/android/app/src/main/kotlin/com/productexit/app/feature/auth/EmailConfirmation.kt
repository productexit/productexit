package com.productexit.app.feature.auth

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.code
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import com.productexit.app.core.session.SignOutReason
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.User
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

sealed interface ConfirmStep {
    /** For them to open the link. */
    data object Waiting : ConfirmStep
    data object Confirming : ConfirmStep

    /** Which address, when that is known. */
    data class Confirmed(val email: String?) : ConfirmStep

    /** The link is no good. The text is the server's, as in the next. */
    data class Expired(val message: String) : ConfirmStep

    /** The link is for another account, and still works there. */
    data class WrongAccount(val message: String) : ConfirmStep

    /** The link couldn't be tried. `confirm()` tries again. */
    data class Failed(val message: String) : ConfirmStep
}

data class ConfirmEmailState(
    val isOpen: Boolean = false,
    val step: ConfirmStep = ConfirmStep.Waiting,
    /** It opened because the server refused something they tried to do. */
    val wasRefused: Boolean = false,
    val sending: Boolean = false,
    val hasSent: Boolean = false,
    /** Why another email wasn't sent. */
    val sendProblem: String? = null,
) {
    /** What came of asking for another email, until they ask again. */
    val sendResult: String? get() = sendProblem ?: if (hasSent) "Sent. Check your inbox." else null
}

/**
 * Confirming an email address: the link from the email, sending another, and noticing that it was done elsewhere.
 * It lives as long as the app. Call everything on one thread, the main one: [scope]'s.
 */
class EmailConfirmation(
    private val session: SessionRepository,
    private val api: ApiClient,
    private val prompt: SignInPrompt,
    private val scope: CoroutineScope,
) {
    @Serializable private class Body(val token: String)
    @Serializable private class Me(val user: User)

    private val _state = MutableStateFlow(ConfirmEmailState())
    val state: StateFlow<ConfirmEmailState> = _state.asStateFlow()

    /** Someone is signed in and their address isn't confirmed. */
    val isNeeded: Boolean get() = user?.emailVerified == false

    private val user: User? get() = (session.state.value as? SessionState.SignedIn)?.user
    private val step get() = _state.value.step

    /** From the link. A secret: only ever here, and forgotten once it is used or no good, or they choose to sign out. */
    private var token: String? = null

    /** Who the token was tried as, so that it goes once by itself for each person. */
    private var triedAs: String? = null
    private var isConfirming = false

    /** A link was opened, and they haven't been asked to sign in for it yet. */
    private var mustAskToSignIn = false
    private var isSwitchingAccount = false
    private var userId: String? = null

    // --- The notice ---

    /** They asked for it. */
    fun open() {
        noteWhoIsSignedIn()
        if (user == null || _state.value.isOpen) return
        // A link that couldn't be tried can be tried from here.
        val keeps = (step is ConfirmStep.Failed && token != null) || isConfirming
        _state.update { it.copy(isOpen = true, wasRefused = false, step = if (keeps) it.step else ConfirmStep.Waiting) }
    }

    fun close() {
        _state.update { it.copy(isOpen = false) }
        // The link worked, and the account couldn't be read since: the banner must not stay.
        if (step is ConfirmStep.Confirmed && isNeeded) scope.launch { check() }
    }

    /** The server refused something because the address isn't confirmed. */
    suspend fun refused() {
        if (_state.value.isOpen) return
        open()
        _state.update { it.copy(wasRefused = it.isOpen) }
        check()
    }

    /**
     * Reads the account every few seconds until the address is confirmed, for someone who does that on another device.
     * After a link has worked too, until the account says so. Run it while the notice shows.
     */
    suspend fun watch(sleep: suspend (Duration) -> Unit = { delay(it) }) {
        while (step !is ConfirmStep.Confirmed || isNeeded) {
            sleep(10.seconds)
            check()
        }
    }

    /** Reads the account again. */
    suspend fun check() {
        val latest = latestUser() ?: return
        if (!latest.emailVerified || !_state.value.isOpen) return
        when (val now = step) {
            ConfirmStep.Waiting, is ConfirmStep.Expired -> show(ConfirmStep.Confirmed(latest.email))
            is ConfirmStep.Confirmed -> if (now.email == null) show(ConfirmStep.Confirmed(latest.email))
            ConfirmStep.Confirming, is ConfirmStep.WrongAccount, is ConfirmStep.Failed -> Unit
        }
    }

    /** The server's answer itself, not the session's copy. Null when this fails, or when someone else has signed in. */
    private suspend fun latestUser(): User? {
        val id = user?.id ?: return null
        val latest = try {
            api.get<Me>("/api/v1/me").user
        } catch (_: ApiException) {
            return null
        }
        if (user?.id != id || latest.id != id) return null
        session.update(latest)
        return latest.takeIf { user?.id == id }
    }

    // --- Another email ---

    fun resend() {
        scope.launch { resendNow() }
    }

    /** The server allows one a minute and five a day, and says so in `sendProblem`. */
    internal suspend fun resendNow() {
        val id = user?.id ?: return
        if (_state.value.sending) return
        _state.update { it.copy(sending = true, hasSent = false, sendProblem = null) }
        try {
            api.call("POST", "/api/v1/me/verify-email/resend")
            if (user?.id != id) return
            _state.update { it.copy(sending = false) }
            emailSent()
            check() // it sends nothing when the address is already confirmed
        } catch (e: ApiException) {
            if (user?.id == id) _state.update { it.copy(sending = false, sendProblem = e.userMessage()) }
        }
    }

    /** A new link is on its way, such as to the address they just changed to. */
    fun emailSent() = _state.update {
        it.copy(hasSent = true, sendProblem = null, step = if (it.step is ConfirmStep.Expired) ConfirmStep.Waiting else it.step)
    }

    // --- The link ---

    suspend fun openLink(token: String) {
        noteWhoIsSignedIn()
        this.token = token
        triedAs = null
        mustAskToSignIn = true
        proceed()
    }

    /** Signs out to use the link as the person it was sent to. */
    suspend fun switchAccount() {
        isSwitchingAccount = true
        session.signOut()
        noteWhoIsSignedIn()
        prompt.ask(SIGN_IN_REASON)
    }

    /** Call when the session's state changes. */
    suspend fun sessionChanged() {
        noteWhoIsSignedIn()
        proceed()
    }

    /** Tries the link as whoever is signed in. */
    suspend fun confirm() {
        val id = user?.id ?: return
        val sent = token ?: return
        if (isConfirming) return
        isConfirming = true
        triedAs = id
        _state.update { it.copy(isOpen = true, step = ConfirmStep.Confirming) }
        val failure = try {
            api.call("POST", "/api/v1/auth/verify-email", Body(sent))
            null
        } catch (e: ApiException) {
            e
        } finally {
            isConfirming = false
        }
        noteWhoIsSignedIn()

        val isSpent = failure == null || failure.code == "VERIFY_TOKEN_INVALID"
        if (isSpent && token == sent) token = null
        // Somebody else is signed in, or they opened a newer link: this answer isn't theirs.
        if (user?.id != id || (token != null && token != sent)) return proceed()

        if (failure == null) {
            val latest = latestUser() ?: latestUser() // once more, or the banner would stay
            // Meanwhile somebody else may have signed in, or another link been opened.
            if (user?.id != id || step != ConfirmStep.Confirming || isConfirming) return
            // Any other address isn't the one that was confirmed.
            show(ConfirmStep.Confirmed(latest?.takeIf { it.emailVerified }?.email))
        } else if (isSpent) {
            show(ConfirmStep.Expired(failure.userMessage()))
            check() // a link tapped twice is no good the second time, and the address is confirmed
        } else if (failure.code == "VERIFY_ACCOUNT_MISMATCH") {
            show(ConfirmStep.WrongAccount(failure.userMessage()))
        } else {
            show(ConfirmStep.Failed(failure.userMessage()))
        }
    }

    /** Does what the link needs next, once. */
    private suspend fun proceed() {
        if (token == null) return
        when (val now = session.state.value) {
            is SessionState.SignedIn -> {
                mustAskToSignIn = false
                if (triedAs != now.user.id) confirm()
            }
            is SessionState.SignedOut, SessionState.Offline -> if (mustAskToSignIn) {
                mustAskToSignIn = false
                prompt.ask(SIGN_IN_REASON)
            }
            SessionState.Restoring -> Unit // it will change again
        }
    }

    /** Starts afresh when the person signed in has changed. Safe to call at any time. */
    private fun noteWhoIsSignedIn() {
        val now = user?.id
        if (now == userId) return
        val reason = (session.state.value as? SessionState.SignedOut)?.reason
        val endedByServer = reason != null && reason != SignOutReason.Requested
        if (userId != null && !endedByServer && !isSwitchingAccount) token = null
        userId = now
        if (now != null) isSwitchingAccount = false
        triedAs = null
        _state.value = ConfirmEmailState()
    }

    private fun show(step: ConfirmStep) = _state.update { it.copy(step = step) }

    companion object {
        const val SIGN_IN_REASON = "Sign in to the account that received the email to confirm its address."
    }
}
