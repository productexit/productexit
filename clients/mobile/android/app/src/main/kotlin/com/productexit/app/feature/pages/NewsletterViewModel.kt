package com.productexit.app.feature.pages

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.code
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.feature.common.BotCheck
import com.productexit.app.feature.common.BotCheckAction
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

data class NewsletterState(
    val email: String = "",
    /** What is wrong with the address. */
    val problem: String? = null,
    /** Why it wasn't sent. */
    val notice: String? = null,
    val sending: Boolean = false,
    /** The confirmation link is on its way. */
    val sent: Boolean = false,
)

/** Whether the server's refusal is about what was typed. */
internal val ApiException.isAboutInput: Boolean get() = code == "VALIDATION_FAILED" || code == "BAD_REQUEST"

/** Signing up for the weekly digest. Works signed out. Nothing else is sent until the emailed link is opened. */
class NewsletterViewModel(
    private val api: ApiClient,
    session: SessionRepository,
    private val saved: SavedStateHandle,
    botCheckKey: suspend () -> String?,
) : ViewModel() {
    val botCheck = BotCheck(BotCheckAction.Newsletter, botCheckKey)
    private val _state = MutableStateFlow(NewsletterState(email = saved[EMAIL] ?: ""))
    val state: StateFlow<NewsletterState> = _state.asStateFlow()

    /** Goes up when the person who typed this leaves. */
    private var turn = 0

    init {
        forgetWhenPersonLeaves(session, saved) {
            turn++
            saved[EMAIL] = ""
            _state.value = NewsletterState()
        }
    }

    fun edit(email: String) {
        saved[EMAIL] = email
        _state.update { it.copy(email = email, problem = null) }
    }

    fun retryBotCheck() {
        viewModelScope.launch { botCheck.load() }
    }

    fun subscribe() {
        viewModelScope.launch { subscribeNow() }
    }

    @Serializable
    private class Body(val email: String, val source: String, val turnstileToken: String?)

    /** It says the same whether or not the address is already subscribed. */
    suspend fun subscribeNow() {
        if (_state.value.sending) return
        val email = EmailText.cleaned(_state.value.email)
        val problem = EmailText.problem(email) ?: "Enter a valid email address.".takeIf { email.encodeToByteArray().size > MAX_BYTES }
        _state.update { it.copy(problem = problem, notice = null) }
        if (problem != null || !botCheck.allowsSubmit()) return
        val mine = turn
        _state.update { it.copy(sending = true) }
        val after: (NewsletterState) -> NewsletterState = try {
            api.call("POST", "/api/v1/newsletter", Body(email, SOURCE, botCheck.token), Access.Public)
            saved[EMAIL] = "";
            { NewsletterState(sent = true) }
        } catch (e: ApiException) {
            if (e.isAboutInput) { now -> now.copy(problem = e.userMessage()) } else { now -> now.copy(notice = e.userMessage()) }
        } finally {
            botCheck.reset() // A token works once.
        }
        if (mine == turn) _state.update { after(it).copy(sending = false) }
    }

    companion object {
        /** Where the signup came from, for the server's records. */
        const val SOURCE = "android_app"
        const val SENT = "Check your inbox. We sent a link to confirm the address; the digest starts once you open it. If you " +
            "already get the digest, there’s nothing to do."
        private const val MAX_BYTES = 254
        private const val EMAIL = "email"
    }
}
