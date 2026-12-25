package com.productexit.app.feature.auth

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.common.userMessage
import java.time.Instant
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.serialization.Serializable

@Serializable
data class PendingDocument(
    val id: String,
    val kind: String,
    val title: String,
    val version: Int,
    @Serializable(with = InstantSerializer::class) val effectiveAt: Instant,
)

data class UpdatedTermsState(
    val isOpen: Boolean = false,
    /** What they agree to. Empty while open only when it couldn't load: [notice] says why. */
    val documents: List<PendingDocument> = emptyList(),
    val notice: String? = null,
    val busy: Boolean = false,
)

/** New Terms or a new Privacy Policy that the person must agree to before they can deal with others. */
class UpdatedTerms(private val session: SessionRepository, private val api: ApiClient) {
    @Serializable private class Pending(val pending: List<PendingDocument>)
    @Serializable private class Accept(val documentIds: List<String>)

    private val _state = MutableStateFlow(UpdatedTermsState())
    val state: StateFlow<UpdatedTermsState> = _state.asStateFlow()

    private val userId get() = (session.state.value as? SessionState.SignedIn)?.user?.id

    /** Finds out what is pending, and shows it when something is. A failure shows only if this is already on screen. */
    suspend fun load() {
        val id = userId ?: return
        _state.update { it.copy(busy = true) }
        try {
            val pending = api.get<Pending>("/api/v1/me/legal/pending").pending
            if (userId == id) _state.value = UpdatedTermsState(isOpen = pending.isNotEmpty(), documents = pending)
        } catch (e: ApiException) {
            if (userId == id) _state.update { it.copy(busy = false, notice = e.userMessage()) }
        }
    }

    /** Agrees to the documents shown, and to no version that came out since. */
    suspend fun accept() {
        val id = userId ?: return
        val shown = _state.value
        if (shown.busy || shown.documents.isEmpty()) return
        _state.update { it.copy(busy = true, notice = null) }
        try {
            api.call("POST", "/api/v1/me/legal/accept", Accept(shown.documents.map { it.id }))
            if (userId != id) return
            reset()
            load() // a newer version may have started meanwhile
        } catch (e: ApiException) {
            if (userId == id) _state.update { it.copy(busy = false, notice = e.userMessage()) }
        }
    }

    /** The server refused a request because something is pending. */
    suspend fun refused() {
        val id = userId ?: return
        if (_state.value.isOpen) return
        load()
        if (userId == id) _state.update { if (it.notice != null) it.copy(isOpen = true) else it }
    }

    fun reset() {
        _state.value = UpdatedTermsState()
    }
}
