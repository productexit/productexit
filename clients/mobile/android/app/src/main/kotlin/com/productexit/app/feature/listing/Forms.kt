package com.productexit.app.feature.listing

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.isGone
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import com.productexit.app.feature.offers.OfferField
import com.productexit.app.feature.offers.Requirements
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Who is signed in, or null, once the saved sign-in has been read. So a cold start isn't taken for a change of person. */
fun Flow<SessionState>.person(): Flow<String?> =
    filter { it != SessionState.Restoring }.map { (it as? SessionState.SignedIn)?.user?.id }.distinctUntilChanged()

/**
 * What somebody typed into a form. It survives the app being ended in the background, and is gone when somebody else
 * signs in. Nothing secret goes in it.
 */
class Draft(private val saved: SavedStateHandle) {
    operator fun get(field: String): String? = saved[PREFIX + field]
    operator fun set(field: String, text: String) = saved.set(PREFIX + field, text)

    /** The form is [userId]'s now. */
    fun claim(userId: String) {
        if (saved.get<String>(OWNER)?.let { it != userId } == true) clear()
        saved[OWNER] = userId
    }

    fun clear() = saved.keys().filter { it.startsWith(PREFIX) }.forEach { saved.remove<String>(it) }

    private companion object {
        const val PREFIX = "draft."
        const val OWNER = "draftOwner"
    }
}

/** A screen about the person signed in. When that changes, whatever it was doing stops and [reset] starts it again. */
abstract class PersonalViewModel(private val person: Flow<String?>, protected val draft: Draft? = null) : ViewModel() {
    private var following: Job? = null
    private val work = mutableSetOf<Job>()

    /** Call it at the end of `init`. */
    protected fun follow() {
        following = viewModelScope.launch {
            person.collect { userId ->
                work.toList().forEach(Job::cancel)
                if (userId != null) draft?.claim(userId)
                reset(userId)
            }
        }
    }

    /** Shows nothing of the last person, and loads for this one. */
    protected abstract fun reset(userId: String?)

    /** Runs until it is done, the screen closes, or the person changes. */
    protected fun act(block: suspend CoroutineScope.() -> Unit): Job {
        val job = viewModelScope.launch(block = block)
        work += job
        job.invokeOnCompletion { work -= job }
        return job
    }
}

/** Something a [PersonalViewModel] reads from the server and shows. The newest read wins. */
class Loader<T>(private val act: (suspend CoroutineScope.() -> Unit) -> Job, private val read: suspend () -> T) {
    private val _state = MutableStateFlow<Loadable<T>>(Loadable.Loading)
    val state: StateFlow<Loadable<T>> = _state.asStateFlow()
    val value: T? get() = (_state.value as? Loadable.Loaded)?.value
    private var running: Job? = null
    private var latest = 0

    fun reset() {
        running?.cancel()
        latest++
        _state.value = Loadable.Loading
    }

    /** @param pulled the person asked for it, so a spinner shows over what is there */
    fun load(pulled: Boolean = false) {
        running?.cancel()
        if (pulled || _state.value !is Loadable.Loaded) refreshing()
        running = act { readAndShow() }
    }

    /** Shows the spinner over what is there. */
    fun refreshing() = _state.update { if (it is Loadable.Loaded) it.copy(refreshing = true) else Loadable.Loading }

    /** Reads it for somebody who must know that it is fresh. Null when that failed, though the screen keeps what it had. */
    suspend fun readNow(): T? {
        running?.cancel()
        return readAndShow()
    }

    /** What an action answered with. An older read must not replace it. */
    fun set(value: T) {
        running?.cancel()
        latest++
        _state.value = Loadable.Loaded(value)
    }

    private suspend fun readAndShow(): T? {
        val mine = ++latest
        return try {
            read().also { if (mine == latest) _state.value = Loadable.Loaded(it) }
        } catch (e: ApiException) {
            if (mine == latest) {
                _state.update {
                    // Gone while it was open, too: nothing it showed can be done any more.
                    if (it is Loadable.Loaded && !e.isGone) it.copy(refreshing = false, refreshError = e.userMessage())
                    else Loadable.Failed(e.userMessage(), e.isGone)
                }
            }
            null
        }
    }
}

/** Where sending something stands. */
enum class SendStatus {
    Editing,
    Sending,

    /** The answer was lost: the server is being asked whether it arrived. */
    Checking,
    Sent,

    /** Nobody can tell yet whether it arrived. Nothing can be sent until that is known. */
    Unconfirmed,
    ;

    val isWorking get() = this == Sending || this == Checking
}

/** Asked before something that counts is done. */
data class Confirmation(val title: String, val message: String, val button: String)

/** What went wrong with a form: on its fields, as a whole, and what the seller asks of buyers. */
data class FormProblems(val fields: Map<OfferField, String> = emptyMap(), val requirements: Requirements? = null) {
    val notice: String? get() = fields[OfferField.Form]

    operator fun get(field: OfferField): String? = fields[field]
    fun without(field: OfferField) = copy(fields = fields - field)

    companion object {
        fun notice(text: String) = FormProblems(mapOf(OfferField.Form to text))
    }
}

/** What a buyer agrees to beside the box, as the website words it. */
const val ACKNOWLEDGEMENT =
    "I understand the figures are provided by the seller and I'll do my own due diligence. I agree to the Terms."
