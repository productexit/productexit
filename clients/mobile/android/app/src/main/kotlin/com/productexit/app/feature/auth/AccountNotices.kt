package com.productexit.app.feature.auth

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.Refusal
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.launch

/**
 * What the account itself needs, over whatever is on screen: agreeing to updated terms, then confirming the email.
 * One for the app. Call everything on [scope]'s thread, the main one.
 */
class AccountNotices(
    private val session: SessionRepository,
    private val api: ApiClient,
    prompt: SignInPrompt,
    private val scope: CoroutineScope,
) {
    enum class Notice { UpdatedTerms, ConfirmEmail }

    val terms = UpdatedTerms(session, api)
    val confirmation = EmailConfirmation(session, api, prompt, scope)

    /** What to show now. */
    val current: Flow<Notice?> = combine(terms.state, confirmation.state) { terms, confirmation -> current(terms, confirmation) }
    val now: Notice? get() = current(terms.state.value, confirmation.state.value)

    private var userId: String? = null

    private fun current(terms: UpdatedTermsState, confirmation: ConfirmEmailState) = when {
        terms.isOpen -> Notice.UpdatedTerms
        confirmation.isOpen -> Notice.ConfirmEmail
        else -> null
    }

    fun start() {
        // Each in its own coroutine: a slow answer about one person mustn't hold back the news that they signed out.
        scope.launch { session.state.collect { scope.launch { sessionChanged() } } }
        scope.launch { api.refusals.collect { scope.launch { refused(it) } } }
    }

    /** They turned it away. Updated terms stay. */
    fun dismiss() {
        if (now == Notice.ConfirmEmail) confirmation.close()
    }

    internal suspend fun sessionChanged() {
        val id = (session.state.value as? SessionState.SignedIn)?.user?.id
        val isSomeoneNew = id != null && id != userId
        if (id != userId) terms.reset()
        userId = id
        val checking = if (isSomeoneNew) scope.launch { terms.load() } else null
        confirmation.sessionChanged()
        checking?.join()
    }

    /** The app came to the front: they may have confirmed on another device, or in the browser. */
    suspend fun becameActive() {
        if (confirmation.isNeeded || confirmation.state.value.isOpen) confirmation.check()
    }

    internal suspend fun refused(refusal: Refusal) {
        if ((session.state.value as? SessionState.SignedIn)?.user?.id != refusal.userId) return
        when (refusal.code) {
            ErrorCode.EMAIL_NOT_VERIFIED -> confirmation.refused()
            ErrorCode.TERMS_REACCEPTANCE_REQUIRED -> terms.refused()
        }
    }
}
