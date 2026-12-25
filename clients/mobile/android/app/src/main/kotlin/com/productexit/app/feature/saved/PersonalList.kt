package com.productexit.app.feature.saved

import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * A list that belongs to the signed-in person. It empties the moment somebody else is signed in, and an
 * answer that was on its way for the last person is dropped.
 *
 * Everything runs on [scope]'s one thread; only [state] may be read from others.
 *
 * @param me who is signed in now.
 * @param onLoaded the server's list has just replaced the old one.
 */
class PersonalList<T>(
    private val scope: CoroutineScope,
    private val me: () -> String?,
    private val fetch: suspend () -> List<T>,
    private val onLoaded: () -> Unit = {},
) {
    private val _state = MutableStateFlow<Loadable<List<T>>>(Loadable.Loading)
    val state: StateFlow<Loadable<List<T>>> = _state.asStateFlow()

    /** Whose list this is. */
    var owner: String? = null
        private set
    private var stale = true
    private var changes = 0
    private var loading: Job? = null

    val value: List<T>? get() = (_state.value as? Loadable.Loaded)?.value

    /** Forgets everything when someone else is signed in. Safe to call at any time. Returns whether it did. */
    fun personChanged(): Boolean {
        val now = me()
        if (now == owner) return false
        owner = now
        loading?.cancel()
        loading = null
        stale = true
        _state.value = Loadable.Loading
        return true
    }

    fun load(refreshing: Boolean = false) {
        personChanged()
        if (owner == null) return
        loading?.cancel()
        when (val now = _state.value) {
            is Loadable.Loaded -> _state.value = now.copy(refreshing = refreshing)
            is Loadable.Failed -> _state.value = Loadable.Loading
            Loadable.Loading -> Unit
        }
        loading = scope.launch {
            try {
                var list: List<T>
                do {
                    // Something changed while the server was answering: that answer may not have it.
                    val before = changes
                    list = fetch()
                } while (before != changes)
                if (me() != owner) return@launch
                stale = false
                _state.value = Loadable.Loaded(list)
                onLoaded()
            } catch (e: ApiException) {
                if (me() != owner) return@launch
                val now = _state.value
                _state.value =
                    if (now is Loadable.Loaded) now.copy(refreshing = false, refreshError = e.userMessage()) else Loadable.Failed(e.userMessage())
            }
        }
    }

    /** Loads unless what is shown is as the server has it. */
    fun loadIfStale() {
        personChanged()
        if (loading?.isActive != true && (stale || value == null)) load()
    }

    /** Shows a change at once. The next visit still asks the server. */
    fun edit(change: (List<T>) -> List<T>) {
        changed()
        val now = _state.value
        if (now is Loadable.Loaded) _state.value = now.copy(value = change(now.value))
    }

    /** The server's list isn't the one shown any more. */
    fun changed() {
        changes++
        stale = true
    }
}
